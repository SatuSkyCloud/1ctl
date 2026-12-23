package api

import (
	"1ctl/internal/config"
	"1ctl/internal/context"
	"1ctl/internal/utils"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"strings"

	"github.com/google/uuid"
)

// httpClient is a shared HTTP client with a reasonable timeout.
// 30 seconds is sufficient for most API calls while preventing indefinite hangs.
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
}

// Common response structure that matches backend
type apiResponse struct {
	Error   bool        `json:"error"`
	Message string      `json:"message"`
	Count   int         `json:"count,omitempty"`
	Data    interface{} `json:"data"`
}

// DeleteDeployment starts the backend-authoritative asynchronous deletion.
// The DELETE is deliberately issued exactly once; retries could duplicate a
// destructive operation or change its purge policy.
func DeleteDeployment(deploymentID string, purge ...bool) (*DeploymentDeletionOperation, error) {
	purgeRetained := len(purge) > 0 && purge[0]
	path := fmt.Sprintf("/deployments/%s", url.PathEscape(deploymentID))
	if purgeRetained {
		path += "?purge_retained=true"
	}

	var resp struct {
		Error bool                        `json:"error"`
		Data  DeploymentDeletionOperation `json:"data"`
	}
	if _, err := makeMainAPIRequestWithStatus(http.MethodDelete, path, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetDeploymentDeletionStatus retrieves one async deletion operation state.
func GetDeploymentDeletionStatus(operation *DeploymentDeletionOperation) (*DeploymentDeletionOperation, error) {
	if operation == nil || operation.StatusURL == "" {
		return nil, utils.NewError("deployment deletion status URL is required", nil)
	}
	path := operation.StatusURL
	requestURL := resolveMainAPIURL(path)
	var resp struct {
		Error bool                        `json:"error"`
		Data  DeploymentDeletionOperation `json:"data"`
	}
	if _, err := makeRequestURLWithHeadersOnce(http.MethodGet, requestURL, nil, &resp, nil); err != nil {
		return nil, err
	}
	merged := mergeDeploymentDeletionOperation(operation, &resp.Data)
	if merged.StatusURL == "" {
		merged.StatusURL = path
	}
	return merged, nil
}

func mergeDeploymentDeletionOperation(previous, next *DeploymentDeletionOperation) *DeploymentDeletionOperation {
	merged := *previous
	if merged.OperationID == "" {
		merged.OperationID = next.OperationID
	}
	if merged.DeploymentID == "" {
		merged.DeploymentID = next.DeploymentID
	}
	if merged.Namespace == "" {
		merged.Namespace = next.Namespace
	}
	if merged.AppLabel == "" {
		merged.AppLabel = next.AppLabel
	}
	if merged.Operation == "" {
		merged.Operation = next.Operation
	}
	if next.Status != "" {
		merged.Status = next.Status
	}
	if next.State != "" {
		merged.State = next.State
	}
	if next.Terminal {
		merged.Terminal = true
	}
	if merged.AcceptedAt.IsZero() {
		merged.AcceptedAt = next.AcceptedAt
	}
	if merged.StatusURL == "" {
		merged.StatusURL = next.StatusURL
	}
	if merged.PollAfterMs == 0 {
		merged.PollAfterMs = next.PollAfterMs
	}
	if len(merged.CleanupScope) == 0 {
		merged.CleanupScope = next.CleanupScope
	}
	if next.RetainedResources != nil {
		merged.RetainedResources = next.RetainedResources
	}
	if next.RemediationCode != "" {
		merged.RemediationCode = next.RemediationCode
	}
	if next.RemediationDetail != "" {
		merged.RemediationDetail = next.RemediationDetail
	}
	if next.Lifecycle.State != "" {
		// A lifecycle projection returned by the detail endpoint is
		// authoritative. Replace it wholesale so false booleans and cleared
		// error fields do not retain values from the accepted operation.
		merged.Lifecycle = next.Lifecycle
	}
	return &merged
}

// WaitForDeploymentDeletion polls until the operation reaches a terminal
// lifecycle state or the bounded timeout expires. The backend status URL is
// authoritative: an HTTP error, including 404, leaves the accepted operation
// pending and is returned to the caller.
func WaitForDeploymentDeletion(operation *DeploymentDeletionOperation, timeout time.Duration) (*DeploymentDeletionOperation, error) {
	deadline := time.Now().Add(timeout)
	current := operation
	for {
		if current.IsTerminal() {
			if !current.IsSuccessful() {
				return current, &DeploymentDeletionFailureError{Operation: current}
			}
			return current, nil
		}
		if err := waitForDeletionPoll(deadline, current.PollAfterMs, 0); err != nil {
			return current, err
		}

		next, err := GetDeploymentDeletionStatus(current)
		if err != nil {
			if statusErr, ok := err.(*HTTPStatusError); ok {
				switch statusErr.StatusCode {
				case http.StatusServiceUnavailable:
					if waitErr := waitForDeletionPoll(deadline, current.PollAfterMs, statusErr.RetryAfter); waitErr != nil {
						return current, waitErr
					}
					continue
				}
			}
			return current, err
		}
		current = next
	}
}

func waitForDeletionPoll(deadline time.Time, pollAfterMs int, retryAfter time.Duration) error {
	delay := retryAfter
	if delay <= 0 {
		delay = time.Duration(pollAfterMs) * time.Millisecond
	}
	if delay <= 0 {
		delay = time.Second
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return utils.NewError("timeout waiting for deployment deletion", nil)
	}
	if delay > remaining {
		delay = remaining
	}
	time.Sleep(delay)
	if time.Now().After(deadline) {
		return utils.NewError("timeout waiting for deployment deletion", nil)
	}
	return nil
}

// RestartDeployment triggers a rolling restart of a deployment
func RestartDeployment(deploymentID, requestID string) error {
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	return makeMainAPIRequestWithHeadersRetry(http.MethodPost, fmt.Sprintf("/deployments/%s/restart", deploymentID), nil, nil, headers)
}

// ListDeployments lists all deployments for the current namespace.
// Thin wrapper around ListDeploymentsByNamespace using the active context.
func ListDeployments() ([]Deployment, error) {
	namespace, err := context.GetCurrentNamespaceOrError()
	if err != nil {
		return nil, err
	}
	return ListDeploymentsByNamespace(namespace)
}

// ListDeploymentVersions returns the release history for a deployment.
func ListDeploymentVersions(deploymentID string) ([]DeploymentVersion, error) {
	var resp struct {
		Error   bool                `json:"error"`
		Message string              `json:"message"`
		Data    []DeploymentVersion `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/deployments/%s/versions", deploymentID), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// RollbackDeployment initiates a rollback to the specified version number.
func RollbackDeployment(deploymentID string, versionNumber int, requestID string) error {
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	return makeMainAPIRequestWithHeadersRetry(http.MethodPost, fmt.Sprintf("/deployments/%s/rollback/%d", deploymentID, versionNumber), nil, nil, headers)
}

// ListDeploymentsByNamespace lists deployments in a specific namespace
func ListDeploymentsByNamespace(namespace string) ([]Deployment, error) {
	var response struct {
		Error   bool         `json:"error"`
		Message string       `json:"message"`
		Count   int          `json:"count"`
		Data    []Deployment `json:"data"`
	}
	err := makeRequest("GET", fmt.Sprintf("/deployments/namespace/%s", namespace), nil, &response)
	return response.Data, err
}

// GetDeploymentByAppLabel looks up a deployment by its app label within a namespace.
// This is the primary way the CLI resolves deployment IDs from satusky.toml.
func GetDeploymentByAppLabel(namespace, appLabel string) (*Deployment, error) {
	var resp struct {
		Error bool       `json:"error"`
		Data  Deployment `json:"data"`
	}
	if err := makeRequestWithRetry(http.MethodGet, fmt.Sprintf("/deployments/namespace/%s/app/%s", namespace, appLabel), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetDeployment gets details for a specific deployment.
// Uses the typed-inline-struct pattern: the response is unmarshalled once
// directly into the Deployment struct, avoiding the legacy apiResponse +
// json.Marshal + json.Unmarshal double-encoding round trip.
func GetDeployment(deploymentID string) (*Deployment, error) {
	var resp struct {
		Error bool       `json:"error"`
		Data  Deployment `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/deployments/id/%s", deploymentID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// Service methods

func ListServices() ([]Service, error) {
	namespace := context.GetCurrentNamespace()
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/services/namespace/%s", namespace), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var services []Service
	if err := json.Unmarshal(data, &services); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal services: %s", err.Error()), nil)
	}
	return services, nil
}

func DeleteService(serviceID string) error {
	var resp apiResponse
	return makeRequest("POST", fmt.Sprintf("/services/delete/%s", serviceID), nil, &resp)
}

// Secret methods
func CreateSecret(secret Secret) (*Secret, error) {
	var resp apiResponse
	var secretResp Secret
	resp.Data = &secretResp

	// Only fall back to context namespace if caller didn't set one. Overriding
	// a non-empty value silently routes resources to the wrong namespace when
	// the deploy was scoped via --organization.
	if secret.Namespace == "" {
		secret.Namespace = context.GetCurrentNamespace()
	}

	err := makeRequest("POST", "/secrets/upsert", secret, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	if err := json.Unmarshal(data, &secretResp); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal secret response: %s", err.Error()), nil)
	}
	return &secretResp, nil
}

func ListSecrets() ([]Secret, error) {
	namespace := context.GetCurrentNamespace()
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/secrets/namespace/%s", namespace), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var secrets []Secret
	if err := json.Unmarshal(data, &secrets); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal secrets: %s", err.Error()), nil)
	}
	return secrets, nil
}

func DeleteSecret(secretID string) error {
	var resp apiResponse
	return makeRequest("POST", fmt.Sprintf("/secrets/delete/%s", secretID), nil, &resp)
}

// GetSecretsByDeploymentID returns secrets for a given deployment ID.
func GetSecretsByDeploymentID(deploymentID string) ([]Secret, error) {
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/secrets/deploymentId/%s", deploymentID), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var secrets []Secret
	if err := json.Unmarshal(data, &secrets); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal secrets: %s", err.Error()), nil)
	}
	return secrets, nil
}

// UnsetSecretKey removes a single key from a secret.
func UnsetSecretKey(secretID, key string) error {
	body := map[string]string{"key": key}
	var resp struct{}
	return makeRequest("POST", fmt.Sprintf("/secrets/unset/%s", secretID), body, &resp)
}

// Ingress methods

// ListIngresses lists all ingresses for current namespace
func ListIngresses() ([]Ingress, error) {
	namespace := context.GetCurrentNamespace()
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/ingresses/namespace/%s", namespace), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var ingresses []Ingress
	if err := json.Unmarshal(data, &ingresses); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal ingresses: %s", err.Error()), nil)
	}
	return ingresses, nil
}

func DeleteIngress(ingressID string) error {
	var resp apiResponse
	return makeRequest("POST", fmt.Sprintf("/ingresses/delete/%s", ingressID), nil, &resp)
}

// Environment methods
func UpsertEnvironment(env Environment) (*Environment, error) {
	var resp apiResponse
	var envResp Environment
	resp.Data = &envResp

	// Only fall back to context namespace if caller didn't set one. Overriding
	// a non-empty value silently routes resources to the wrong namespace when
	// the deploy was scoped via --organization.
	if env.Namespace == "" {
		env.Namespace = context.GetCurrentNamespace()
	}

	err := makeRequest("POST", "/environments/upsert", env, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	if err := json.Unmarshal(data, &envResp); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal environment response: %s", err.Error()), nil)
	}
	return &envResp, nil
}

// ListEnvironments lists all environments for current namespace
func ListEnvironments() ([]Environment, error) {
	namespace := context.GetCurrentNamespace()
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/environments/namespace/%s", namespace), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var environments []Environment
	if err := json.Unmarshal(data, &environments); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal environments: %s", err.Error()), nil)
	}
	return environments, nil
}

func DeleteEnvironment(environmentID string) error {
	var resp apiResponse
	return makeRequest("POST", fmt.Sprintf("/environments/delete/%s", environmentID), nil, &resp)
}

// GetEnvironmentsByDeploymentID returns environments for a given deployment ID.
func GetEnvironmentsByDeploymentID(deploymentID string) ([]Environment, error) {
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/environments/deploymentId/%s", deploymentID), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var environments []Environment
	if err := json.Unmarshal(data, &environments); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal environments: %s", err.Error()), nil)
	}
	return environments, nil
}

// UnsetEnvironmentKey removes a single key from an environment's ConfigMap.
func UnsetEnvironmentKey(environmentID, key string) error {
	body := map[string]string{"key": key}
	var resp struct{}
	return makeRequest("POST", fmt.Sprintf("/environments/unset/%s", environmentID), body, &resp)
}

// LoginCLI logs in the CLI with the API token
func LoginCLI(token string) (*TokenValidate, error) {
	cfg := config.GetConfig()

	body := map[string]string{"token": token}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal request body: %s", err.Error()), nil)
	}

	url := fmt.Sprintf("%s/auth/login", cfg.ApiURL)
	request, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to create request: %s", err.Error()), nil)
	}

	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("x-satusky-api-key", token)

	resp, err := httpClient.Do(request)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to send request: %s", err.Error()), nil)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck

	if resp.StatusCode != 200 {
		bodyBytes, _ := io.ReadAll(resp.Body) //nolint:errcheck
		// Structured error so callers can branch on 401 and show remediation
		// instead of dumping the raw JSON body.
		statusErr := newHTTPStatusError(resp.StatusCode, bodyBytes, parseRetryAfter(resp.Header.Get("Retry-After")))
		statusErr.Message = fmt.Sprintf("login failed with status %d: %s", resp.StatusCode, statusErr.Message)
		return nil, statusErr
	}

	var result TokenValidate
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to decode response: %s", err.Error()), nil)
	}

	if !result.Valid {
		return nil, utils.NewError("invalid token", nil)
	}

	return &result, nil
}

// CreateVolume creates a new volume for a deployment
func CreateVolume(volume Volume) error {
	return makeRequest("POST", "/volumes/create", volume, nil)
}

// GetAllVolumes returns all volumes across all namespaces.
func GetAllVolumes() ([]Volume, error) {
	var resp struct {
		Error bool     `json:"error"`
		Data  []Volume `json:"data"`
	}
	if err := makeRequest("GET", "/volumes/all", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetVolumeLifecycleStatus reports DB, PVC, and mount state for a volume.
func GetVolumeLifecycleStatus(volumeID string) (*VolumeLifecycleStatus, error) {
	var resp struct {
		Error bool                  `json:"error"`
		Data  VolumeLifecycleStatus `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/volumes/id/%s/status", volumeID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetDeploymentVolumeLifecycleStatuses reports all volume lifecycle state for a deployment.
func GetDeploymentVolumeLifecycleStatuses(deploymentID string) ([]VolumeLifecycleStatus, error) {
	var resp struct {
		Error bool                    `json:"error"`
		Data  []VolumeLifecycleStatus `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/volumes/deploymentId/%s/status", deploymentID), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// DetachVolume removes the deployment mount reference without deleting the PVC.
func DetachVolume(volumeID string) (*VolumeLifecycleStatus, error) {
	var resp struct {
		Error bool                  `json:"error"`
		Data  VolumeLifecycleStatus `json:"data"`
	}
	if err := makeRequest("POST", fmt.Sprintf("/volumes/%s/detach", volumeID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// DeleteVolumePVC detaches and destroys the live PVC, then removes the DB record.
func DeleteVolumePVC(volumeID string) (*VolumeLifecycleStatus, error) {
	var resp struct {
		Error bool                  `json:"error"`
		Data  VolumeLifecycleStatus `json:"data"`
	}
	if err := makeRequest("DELETE", fmt.Sprintf("/volumes/%s/pvc", volumeID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetDeploymentStatus gets the current status of a deployment.
// Uses the typed-inline-struct pattern (see GetDeployment for rationale).
func GetDeploymentStatus(deploymentID string) (*DeploymentStatus, error) {
	return getDeploymentStatus(deploymentID, 0)
}

func getDeploymentStatus(deploymentID string, generation int64) (*DeploymentStatus, error) {
	var resp struct {
		Error bool             `json:"error"`
		Data  DeploymentStatus `json:"data"`
	}
	path := fmt.Sprintf("/deployments/status/%s", deploymentID)
	if generation > 0 {
		path += "?generation=" + strconv.FormatInt(generation, 10)
	}
	if err := makeRequest("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// GetLiveDeploymentStatus retrieves the main API's authoritative live
// readiness conditions. It deliberately does not fall back to legacy status:
// older responses remain display-compatible but cannot prove readiness.
func GetLiveDeploymentStatus(deploymentID string) (*DeploymentStatus, error) {
	var status DeploymentStatus
	if _, err := makeMainAPIRequestWithStatus(http.MethodGet, fmt.Sprintf("/v1/deployments/%s/status/live", url.PathEscape(deploymentID)), nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// ValidateDeploymentWaitMode validates the compatibility threshold exposed by
// deploy and app status --watch. The empty value means the safe default.
func ValidateDeploymentWaitMode(mode string) (DeploymentWaitMode, error) {
	switch DeploymentWaitMode(strings.TrimSpace(mode)) {
	case "", DeploymentWaitModeApplication:
		return DeploymentWaitModeApplication, nil
	case DeploymentWaitModeWorkload:
		return DeploymentWaitModeWorkload, nil
	default:
		return "", utils.NewError("wait-mode must be one of: application, workload", nil)
	}
}

// DeploymentWaitOptions controls the readiness threshold and is intentionally
// small so callers can opt into a successful public health probe without
// treating DNS or route progress as application verification.
type DeploymentWaitOptions struct {
	Mode       DeploymentWaitMode
	Generation int64
	// Image is the image this command submitted with Generation. When set, the
	// wait fails as superseded once a newer generation runs another image, so a
	// later release can never make this one look successful (#163).
	Image             string
	PollInterval      time.Duration
	VerifyApplication func() bool
	// VerifyUnconfiguredApplication proves an app that has no readiness probe
	// (application readiness "unconfigured") by its public URL answering. It
	// is consulted only in application mode, only when VerifyApplication is
	// not set, and only once the reconciled workload is available. Without it
	// an app with no probe can never reach verified readiness (1ctl#146).
	VerifyUnconfiguredApplication func() bool
}

// unconfiguredWaitReason is reported while an app without a readiness probe
// waits for its public URL to answer.
const unconfiguredWaitReason = "workload is running; app has no readiness probe, waiting for its public URL to answer"

func deploymentWaitTimeout(lastReason string) error {
	if lastReason == unconfiguredWaitReason {
		return utils.NewError("timeout: the workload is running but its public URL did not answer; the app has no readiness probe, so add one or pass --health-path with a path that returns 2xx", nil)
	}
	if lastReason != "" {
		return utils.NewError("timeout waiting for verified deployment readiness (last state: "+lastReason+")", nil)
	}
	return utils.NewError("timeout waiting for verified deployment readiness", nil)
}

// applyApplicationVerification runs the client-side public checks that can
// stand in for, or are required on top of, the server's readiness verdict.
func applyApplicationVerification(evaluation deploymentReadinessEvaluation, options DeploymentWaitOptions) (deploymentReadinessEvaluation, bool) {
	statusErr, unverified := evaluation.TerminalError.(*HTTPStatusError)
	unconfigured := unverified && statusErr.Code == "READINESS_UNVERIFIED"
	if options.VerifyApplication != nil {
		if !evaluation.Ready && !unconfigured {
			return evaluation, false
		}
		if options.VerifyApplication() {
			return evaluation, true
		}
		// A supplied health endpoint is an explicit requirement. A ready
		// pod must not skip it, nor may a pending DNS record fail it once
		// and abort before the route has had a chance to converge.
		return deploymentReadinessEvaluation{Reason: "waiting for verified public health endpoint"}, false
	}
	if unconfigured && options.VerifyUnconfiguredApplication != nil {
		if options.VerifyUnconfiguredApplication() {
			return evaluation, true
		}
		return deploymentReadinessEvaluation{Reason: unconfiguredWaitReason}, false
	}
	return evaluation, false
}

// WaitForDeployment waits for verified application readiness by default.
func WaitForDeployment(deploymentID string, timeout time.Duration) (*DeploymentStatus, error) {
	return WaitForDeploymentWithOptions(deploymentID, timeout, DeploymentWaitOptions{})
}

// WaitForDeploymentGeneration waits for verified application readiness at or
// beyond the accepted desired generation.
func WaitForDeploymentGeneration(deploymentID string, generation int64, timeout time.Duration) (*DeploymentStatus, error) {
	return WaitForDeploymentWithOptions(deploymentID, timeout, DeploymentWaitOptions{Generation: generation})
}

// WaitForDeploymentWithOptions polls live readiness conditions. A legacy or
// 404 live endpoint is intentionally unverified, never a successful Running.
func WaitForDeploymentWithOptions(deploymentID string, timeout time.Duration, options DeploymentWaitOptions) (*DeploymentStatus, error) {
	generationAnnounced := false
	transientAnnounced := false
	mode := options.Mode
	if mode == "" {
		mode = DeploymentWaitModeApplication
	}
	if _, err := ValidateDeploymentWaitMode(string(mode)); err != nil {
		return nil, err
	}
	pollInterval := options.PollInterval
	if pollInterval <= 0 {
		pollInterval = 5 * time.Second
	}
	deadline := time.Now().Add(timeout)
	const terminalFailureThreshold = 3
	terminalFailureCode := ""
	terminalFailureCount := 0
	lastReason, announcedReason := "", ""

	for {
		if time.Now().After(deadline) {
			return nil, deploymentWaitTimeout(lastReason)
		}

		status, err := GetLiveDeploymentStatus(deploymentID)
		if err != nil {
			// The deployment is already accepted and reconciling server-side, so a
			// transport blip — an API restart, a dropped connection — is not a
			// deployment failure. Aborting here reports a working rollout as
			// failed and leaves the user with no way to resume the wait.
			if isTransientWaitError(err) {
				if !transientAnnounced {
					utils.PrintWarning("Lost contact with the API; retrying until the deployment is ready.")
					transientAnnounced = true
				}
				time.Sleep(pollInterval)
				continue
			}
			if statusErr, ok := err.(*HTTPStatusError); !ok || statusErr.StatusCode != http.StatusNotFound {
				return nil, err
			}
			status = &DeploymentStatus{}
		}

		if supersededErr := CheckDeploymentSuperseded(deploymentID, options.Generation, options.Image); supersededErr != nil {
			if isTransientWaitError(supersededErr) {
				time.Sleep(pollInterval)
				continue
			}
			return nil, supersededErr
		}

		if options.Generation > 0 {
			generationStatus, generationErr := getDeploymentStatus(deploymentID, options.Generation)
			if generationErr != nil {
				if isTransientWaitError(generationErr) {
					time.Sleep(pollInterval)
					continue
				}
				return nil, generationErr
			}
			if strings.EqualFold(generationStatus.Status, "failed") {
				return status, newReadinessStatusError("READINESS_FAILED", "deployment generation reconciliation is failing")
			}
			if !strings.EqualFold(generationStatus.Status, "running") {
				// Announced once. This loop polls for minutes, and repeating an
				// identical line per tick hides the outcome the user is waiting for.
				if !generationAnnounced && !utils.IsJSONOutput() {
					utils.PrintInfo("Waiting for generation %d to reconcile...", options.Generation)
					generationAnnounced = true
				}
				time.Sleep(pollInterval)
				continue
			}
		}

		evaluation := status.readinessEvaluation(mode)
		if mode == DeploymentWaitModeApplication {
			var verified bool
			if evaluation, verified = applyApplicationVerification(evaluation, options); verified {
				evaluation = deploymentReadinessEvaluation{Ready: true}
			}
		}
		if evaluation.Ready {
			// Repeated after the evidence was gathered: a newer release may be
			// what answered.
			if supersededErr := CheckDeploymentSuperseded(deploymentID, options.Generation, options.Image); supersededErr != nil {
				if isTransientWaitError(supersededErr) {
					time.Sleep(pollInterval)
					continue
				}
				return nil, supersededErr
			}
			status.Progress = 100
			return status, nil
		}
		if evaluation.TerminalError != nil {
			statusErr, isReadinessStatus := evaluation.TerminalError.(*HTTPStatusError)
			if !isReadinessStatus || statusErr.Code == "READINESS_UNVERIFIED" {
				return status, evaluation.TerminalError
			}
			if statusErr.Code == terminalFailureCode {
				terminalFailureCount++
			} else {
				terminalFailureCode = statusErr.Code
				terminalFailureCount = 1
			}
			if terminalFailureCount >= terminalFailureThreshold {
				return status, evaluation.TerminalError
			}
		} else {
			terminalFailureCode = ""
			terminalFailureCount = 0
		}
		if evaluation.Reason != "" {
			lastReason = evaluation.Reason
			// Announced when it changes. Repeating an identical line every
			// poll for minutes buries the outcome the user is waiting for.
			if evaluation.Reason != announcedReason && !utils.IsJSONOutput() {
				utils.PrintInfo("Deployment readiness: %s", evaluation.Reason)
				announcedReason = evaluation.Reason
			}
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, deploymentWaitTimeout(lastReason)
		}
		if pollInterval > remaining {
			pollInterval = remaining
		}
		time.Sleep(pollInterval)
	}
}

// DeploymentSupersededCode identifies a deploy that another release replaced
// before it was verified.
const DeploymentSupersededCode = "DEPLOYMENT_SUPERSEDED"

// CheckDeploymentSuperseded returns an error when a generation newer than the
// submitted one runs another image. The generation alone is not evidence: a
// restart, a scale, an environment change or a platform move also raises it
// while the submitted image keeps running.
func CheckDeploymentSuperseded(deploymentID string, generation int64, image string) error {
	if generation <= 0 || image == "" {
		return nil
	}
	current, err := GetDeployment(deploymentID)
	if err != nil {
		return err
	}
	if current.DesiredGeneration <= generation || current.Image == "" || current.Image == image {
		return nil
	}
	return &HTTPStatusError{
		Code: DeploymentSupersededCode,
		Message: fmt.Sprintf("superseded: generation %d was replaced by generation %d, which runs another image, before it was verified",
			generation, current.DesiredGeneration),
		Details: map[string]interface{}{
			"requested_generation": generation, "current_generation": current.DesiredGeneration,
			"requested_image": image, "current_image": current.Image,
		},
		Remediation: []string{"check which release should be live with '1ctl app status'", "deploy again if this image should replace the current one"},
	}
}

// makeRequest is a helper function to make HTTP requests
func makeRequest(method, path string, body interface{}, response interface{}) error {
	config := config.GetConfig()
	url := fmt.Sprintf("%s%s", config.ApiURL, path)
	return makeRequestURL(method, url, body, response)
}

func makeRequestWithRetry(method, path string, body interface{}, response interface{}) error {
	config := config.GetConfig()
	url := fmt.Sprintf("%s%s", config.ApiURL, path)
	return makeRequestURLWithHeadersRetry(method, url, body, response, nil)
}

func makeRequestWithStatus(method, path string, body interface{}, response interface{}) (int, error) {
	config := config.GetConfig()
	url := fmt.Sprintf("%s%s", config.ApiURL, path)
	return makeRequestURLWithHeadersOnce(method, url, body, response, nil)
}

func makeMainAPIRequest(method, path string, body interface{}, response interface{}) error {
	return makeMainAPIRequestWithHeaders(method, path, body, response, nil)
}

func makeMainAPIRequestWithStatus(method, path string, body interface{}, response interface{}) (int, error) {
	return makeRequestURLWithHeadersOnce(method, resolveMainAPIURL(path), body, response, nil)
}

func makeMainAPIRequestWithHeaders(method, path string, body interface{}, response interface{}, headers http.Header) error {
	cfg := config.GetConfig()
	baseURL := strings.TrimSuffix(cfg.ApiURL, "/")
	baseURL = strings.TrimSuffix(baseURL, "/cli")
	baseURL = strings.TrimSuffix(baseURL, "/")
	url := fmt.Sprintf("%s%s", baseURL, path)
	return makeRequestURLWithHeaders(method, url, body, response, headers)
}

func makeMainAPIRequestWithHeadersRetry(method, path string, body interface{}, response interface{}, headers http.Header) error {
	cfg := config.GetConfig()
	baseURL := strings.TrimSuffix(cfg.ApiURL, "/")
	baseURL = strings.TrimSuffix(baseURL, "/cli")
	baseURL = strings.TrimSuffix(baseURL, "/")
	url := fmt.Sprintf("%s%s", baseURL, path)
	return makeRequestURLWithHeadersRetry(method, url, body, response, headers)
}

func resolveMainAPIURL(path string) string {
	if parsed, err := url.Parse(path); err == nil && parsed.IsAbs() {
		return path
	}
	cfg := config.GetConfig()
	if strings.HasPrefix(path, "/v1/") {
		origin := strings.TrimSuffix(cfg.ApiURL, "/")
		origin = strings.TrimSuffix(origin, "/cli")
		origin = strings.TrimSuffix(origin, "/v1")
		return origin + path
	}
	baseURL := strings.TrimSuffix(cfg.ApiURL, "/")
	baseURL = strings.TrimSuffix(baseURL, "/cli")
	baseURL = strings.TrimSuffix(baseURL, "/")
	if strings.HasPrefix(path, "/") {
		return baseURL + path
	}
	return baseURL + "/" + path
}

func makeRequestURL(method, url string, body interface{}, response interface{}) error {
	return makeRequestURLWithHeaders(method, url, body, response, nil)
}

func makeRequestURLWithHeaders(method, url string, body interface{}, response interface{}, headers http.Header) error {
	_, err := makeRequestURLWithHeadersOnce(method, url, body, response, headers)
	return err
}

func makeRequestURLWithHeadersRetry(method, url string, body interface{}, response interface{}, headers http.Header) error {
	const maxAttempts = 3
	var err error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		status, requestErr := makeRequestURLWithHeadersOnce(method, url, body, response, headers)
		if requestErr == nil {
			return nil
		}
		err = requestErr
		if status != 0 && (status < http.StatusInternalServerError || status >= 600) {
			return err
		}
		if attempt < maxAttempts-1 {
			time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
		}
	}
	return err
}

func makeRequestURLWithHeadersOnce(method, url string, body interface{}, response interface{}, headers http.Header) (int, error) {
	return makeRequestURLWithHeadersOnceUsingClient(httpClient, method, url, body, response, headers, false)
}

func makeRequestURLWithHeadersOnceUsingClient(client *http.Client, method, url string, body interface{}, response interface{}, headers http.Header, disableReplay bool) (int, error) {
	// Enforce HTTPS for non-localhost API URLs to prevent token leakage over plaintext
	if !utils.IsLocalhostURL(url) && !strings.HasPrefix(url, "https://") {
		return 0, utils.NewError(fmt.Sprintf("refusing to send auth token over insecure connection (%s). Use HTTPS or http://localhost for local development", url), nil)
	}

	var bodyReader io.Reader
	if body != nil {
		jsonData, err := json.Marshal(body)
		if err != nil {
			return 0, utils.NewError(fmt.Sprintf("failed to marshal request body: %s", err.Error()), nil)
		}
		bodyReader = bytes.NewReader(jsonData)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return 0, utils.NewError(fmt.Sprintf("failed to create request: %s", err.Error()), nil)
	}
	if disableReplay {
		// Marketplace create has no idempotency key. Prevent net/http from
		// replaying its body after a connection failure or redirect.
		req.GetBody = nil
	}

	token := context.GetToken()
	if token == "" {
		return 0, utils.NewError("not authenticated. Please run '1ctl auth login' to authenticate", nil)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-satusky-api-key", token)
	if email := context.GetEmail(); email != "" {
		req.Header.Set("x-satusky-user-email", email)
	}
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, utils.NewError(fmt.Sprintf("failed to make request: %s", err.Error()), nil)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, utils.NewError(fmt.Sprintf("failed to read response body: %s", err.Error()), nil)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		// Check for resource exhausted error (422 Unprocessable Entity)
		resourceErr, parseErr := utils.ParseResourceExhaustedFromBytes(respBody, resp.StatusCode)
		if parseErr == nil && resourceErr != nil {
			return resp.StatusCode, utils.NewResourceExhaustedCLIError(resourceErr)
		}

		return resp.StatusCode, newHTTPStatusError(resp.StatusCode, respBody, parseRetryAfter(resp.Header.Get("Retry-After")))
	}

	if response != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, response); err != nil {
			return resp.StatusCode, utils.NewError(fmt.Sprintf("failed to parse response: %s", err.Error()), nil)
		}
	}

	return resp.StatusCode, nil
}

func newHTTPStatusError(statusCode int, body []byte, retryAfter time.Duration) *HTTPStatusError {
	statusErr := &HTTPStatusError{
		StatusCode: statusCode,
		Message:    fmt.Sprintf("request failed with status %d", statusCode),
		RetryAfter: retryAfter,
	}

	var apiError APIError
	if err := json.Unmarshal(body, &apiError); err != nil || strings.TrimSpace(apiError.Message) == "" {
		return statusErr
	}

	statusErr.Message = apiError.Message
	statusErr.Code = apiError.Code
	statusErr.Details = apiError.Details
	statusErr.Retryable = apiError.Retryable
	statusErr.Remediation = apiError.Remediation
	statusErr.RequestID = apiError.RequestID
	return statusErr
}

func parseRetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds < 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

// GetOrganizationByID gets organization details by ID
func GetOrganizationByID(orgID uuid.UUID) (*Organization, error) {
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/organizations/id/%s", orgID), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var org Organization
	if err := json.Unmarshal(data, &org); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal organization: %s", err.Error()), nil)
	}
	return &org, nil
}

// GetUserProfile gets the current user's profile with organization information
func GetUserProfile() (*UserProfile, error) {
	var resp apiResponse
	err := makeRequest("GET", "/users/profile", nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var profile UserProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal user profile: %s", err.Error()), nil)
	}
	return &profile, nil
}

// Ingress methods
func GetIngressByDomainName(domainName string) (*Ingress, error) {
	var resp apiResponse
	// PathEscape so domains with characters that would otherwise be reserved
	// (e.g. ?, #, /) don't break the request URL. The backend validates the
	// decoded value separately.
	err := makeRequest("GET", fmt.Sprintf("/ingresses/domainName/%s", url.PathEscape(domainName)), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var ingress Ingress
	if err := json.Unmarshal(data, &ingress); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal ingress: %s", err.Error()), nil)
	}
	return &ingress, nil
}

func ListDomainAliases(ingressID string) ([]IngressAlias, error) {
	var resp struct {
		Error bool           `json:"error"`
		Data  []IngressAlias `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/ingresses/%s/aliases", ingressID), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func AttachDomain(ingressID string, req AttachDomainRequest) (*IngressAlias, error) {
	var resp struct {
		Error bool         `json:"error"`
		Data  IngressAlias `json:"data"`
	}
	if err := makeRequest("POST", fmt.Sprintf("/ingresses/%s/domains", ingressID), req, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

func DetachDomain(ingressID string, req DetachDomainRequest) error {
	var resp apiResponse
	return makeRequest("POST", fmt.Sprintf("/ingresses/%s/domains/detach", ingressID), req, &resp)
}

// GetIngressByDeploymentID gets existing ingress by deployment ID
func GetIngressByDeploymentID(deploymentID string) (*Ingress, error) {
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/ingresses/deploymentId/%s", deploymentID), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var ingress Ingress
	if err := json.Unmarshal(data, &ingress); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal ingress: %s", err.Error()), nil)
	}
	return &ingress, nil
}

// GetDomainStatus returns consolidated backend, route, DNS, TLS, and optional HTTP status.
func GetDomainStatus(ingressID, domain string, probe bool) (*DomainStatusResponse, error) {
	return GetDomainStatusWithTimeout(ingressID, domain, probe, 0)
}

// GetDomainStatusWithTimeout bounds a polling request by the caller's remaining
// wait budget without changing the shared client's timeout for other commands.
func GetDomainStatusWithTimeout(ingressID, domain string, probe bool, timeout time.Duration) (*DomainStatusResponse, error) {
	query := url.Values{}
	if domain != "" {
		query.Set("domain", domain)
	}
	if probe {
		query.Set("probe", "true")
	}
	path := fmt.Sprintf("/ingresses/%s/domain-status", ingressID)
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}

	var resp struct {
		Error bool                 `json:"error"`
		Data  DomainStatusResponse `json:"data"`
	}
	client := *httpClient
	if timeout > 0 && (client.Timeout == 0 || timeout < client.Timeout) {
		client.Timeout = timeout
	}
	apiURL := fmt.Sprintf("%s%s", config.GetConfig().ApiURL, path)
	if _, err := makeRequestURLWithHeadersOnceUsingClient(&client, "GET", apiURL, nil, &resp, nil, false); err != nil {
		return nil, err
	}
	if resp.Error {
		return nil, utils.NewError("backend could not determine domain status", nil)
	}
	return &resp.Data, nil
}

// Machine methods

// MachineTagLabelPrefix is the namespaced label key prefix used to record
// user-defined machine tags. A machine tagged "production" has the K8s node
// label `satusky.com/production` set on it.
const MachineTagLabelPrefix = "satusky.com/"

// GetMachineLabels returns the satusky.com/* labels for a machine. Used by
// the deploy `--machine-tag` resolver to filter owned machines client-side
// without a new backend endpoint.
func GetMachineLabels(machineID string) (map[string]string, error) {
	var resp struct {
		Error bool `json:"error"`
		Data  struct {
			Custom map[string]string `json:"custom"`
		} `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/machines/%s/labels", url.PathEscape(machineID)), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data.Custom, nil
}

type updateLabelsRequest struct {
	Labels map[string]string `json:"labels"`
}

// UpdateMachineLabels sets or removes satusky.com/* labels on a machine.
// To remove a label, set its value to empty string.
func UpdateMachineLabels(machineID string, labels map[string]string) error {
	var resp apiResponse
	req := updateLabelsRequest{Labels: labels}
	return makeRequest("PATCH", fmt.Sprintf("/machines/%s/labels", machineID), req, &resp)
}

// QueryMachinesByLabel finds machines that have ALL the specified labels.
func QueryMachinesByLabel(labels map[string]string) ([]Machine, error) {
	var resp struct {
		Error bool      `json:"error"`
		Data  []Machine `json:"data"`
	}
	if err := makeRequest("POST", "/machines/label-query", labels, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// GetAvailableLabelKeys returns all satusky.com/* label keys currently in use.
func GetAvailableLabelKeys() ([]string, error) {
	var resp struct {
		Error bool     `json:"error"`
		Data  []string `json:"data"`
	}
	if err := makeRequest("GET", "/machines/label-keys", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func CreateMachine(machine Machine) (int64, error) {
	var resp struct {
		Error bool  `json:"error"`
		Data  int64 `json:"data"`
	}
	if err := makeRequest("POST", "/machines/create", machine, &resp); err != nil {
		return 0, err
	}
	return resp.Data, nil
}

func UpdateMachine(machineID string, machine Machine) error {
	var resp apiResponse
	return makeRequest("POST", fmt.Sprintf("/machines/update/%s", machineID), machine, &resp)
}

// DeleteMachine decommissions a machine by UUID. Uses the main API route
// (DELETE /machines/:machineId) rather than the CLI route
// (POST /machines/delete/:id) because the CLI route expects a numeric
// database ID, but the CLI operates with UUID machine IDs.
func DeleteMachine(machineID string) error {
	var resp apiResponse
	return makeMainAPIRequest("DELETE", fmt.Sprintf("/machines/%s", url.PathEscape(machineID)), nil, &resp)
}

func GetMachineHardware(machineID string) (map[string]interface{}, error) {
	var resp struct {
		Error bool                   `json:"error"`
		Data  map[string]interface{} `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/machines/%s/hardware", url.PathEscape(machineID)), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func RefreshMachineHardware(machineID string) (map[string]interface{}, error) {
	var resp struct {
		Error bool                   `json:"error"`
		Data  map[string]interface{} `json:"data"`
	}
	if err := makeRequest("POST", fmt.Sprintf("/machines/%s/hardware/refresh", url.PathEscape(machineID)), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func GetMachineTalosStatus(machineID string) (map[string]interface{}, error) {
	var resp struct {
		Error bool                   `json:"error"`
		Data  map[string]interface{} `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/machines/%s/talos/status", url.PathEscape(machineID)), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func GetMachineDetails(machineID string) (map[string]interface{}, error) {
	var resp struct {
		Error bool                   `json:"error"`
		Data  map[string]interface{} `json:"data"`
	}
	if err := makeMainAPIRequest("GET", fmt.Sprintf("/machines/%s/details", url.PathEscape(machineID)), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

func FetchMachineLogs(machineID string, req MachineLogFetchRequest) (*MachineLogsResponse, error) {
	var resp struct {
		Error bool                `json:"error"`
		Data  MachineLogsResponse `json:"data"`
	}
	if err := makeMainAPIRequest("POST", fmt.Sprintf("/machines/%s/logs/fetch", url.PathEscape(machineID)), req, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

func GetMachineEvents(machineID string, tail int) (*MachineEventsResponse, error) {
	var resp struct {
		Error bool                  `json:"error"`
		Data  MachineEventsResponse `json:"data"`
	}
	path := fmt.Sprintf("/machines/%s/events", url.PathEscape(machineID))
	if tail > 0 {
		path = fmt.Sprintf("%s?tail=%d", path, tail)
	}
	if err := makeMainAPIRequest("GET", path, nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// parseTagSpec splits a tag like "production" or "tier=compute" into key and optional value.
// If the tag contains "=", both key AND value must match.
// Otherwise, only key existence is checked.
func parseTagSpec(tag string) (key, value string, hasValue bool) {
	parts := strings.SplitN(tag, "=", 2)
	if len(parts) == 2 {
		return parts[0], parts[1], true
	}
	return tag, "", false
}

// MachineHasTag reports whether the label set matches a tag spec.
// If tag contains "=" (e.g. "tier=compute"), both key AND value must match.
// Otherwise, only key existence is checked (e.g. "production").
func MachineHasTag(labels map[string]string, tag string) bool {
	if tag == "" || labels == nil {
		return false
	}
	key, value, hasValue := parseTagSpec(tag)
	actual, ok := labels[MachineTagLabelPrefix+key]
	if !ok {
		return false
	}
	if hasValue {
		return actual == value
	}
	return true
}

// MachineHasAllTags reports whether the given label set contains ALL of the specified tags.
func MachineHasAllTags(labels map[string]string, tags []string) bool {
	if labels == nil || len(tags) == 0 {
		return false
	}
	for _, tag := range tags {
		if !MachineHasTag(labels, tag) {
			return false
		}
	}
	return true
}

// MachineHasAnyTag reports whether the given label set contains ANY of the specified tags.
func MachineHasAnyTag(labels map[string]string, tags []string) bool {
	if labels == nil || len(tags) == 0 {
		return false
	}
	for _, tag := range tags {
		if MachineHasTag(labels, tag) {
			return true
		}
	}
	return false
}

func GetMachinesByOwnerID(ownerID uuid.UUID) ([]Machine, error) {
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/machines/ownerId/%s", ownerID), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var machines []Machine
	if err := json.Unmarshal(data, &machines); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal machines: %s", err.Error()), nil)
	}
	return machines, nil
}

func GetMachineByName(machineName string) (*Machine, error) {
	var resp apiResponse
	err := makeRequest("GET", fmt.Sprintf("/machines/name/%s", machineName), nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var machine Machine
	if err := json.Unmarshal(data, &machine); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal machine: %s", err.Error()), nil)
	}
	return &machine, nil
}

func GetAvailableMachines() ([]Machine, error) {
	var resp apiResponse
	err := makeRequest("GET", "/machines/monetized", nil, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var machines []Machine
	if err := json.Unmarshal(data, &machines); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal machines: %s", err.Error()), nil)
	}
	return machines, nil
}

// SendMachineCommand sends a command to a Mac agent machine
func SendMachineCommand(machineID string, req SendCommandRequest) (*SendCommandResponse, error) {
	var resp apiResponse
	err := makeRequest("POST", fmt.Sprintf("/machines/%s/command", machineID), req, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	var cmdResp SendCommandResponse
	if err := json.Unmarshal(data, &cmdResp); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal command response: %s", err.Error()), nil)
	}
	return &cmdResp, nil
}

// UpsertDeployment creates or updates a deployment and returns the deployment ID
func UpsertDeployment(req Deployment, response *string, requestID string) error {
	var resp apiResponse
	resp.Data = response

	path := fmt.Sprintf("/deployments/upsert/%s/%s", req.Namespace, req.AppLabel)
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	return makeMainAPIRequestWithHeaders(http.MethodPut, path, req, &resp, headers)
}

// UpsertService creates or updates a service and returns the service ID
func UpsertService(service Service, response *string) error {
	var resp apiResponse
	resp.Data = response

	path := fmt.Sprintf("/services/upsert/%s/%s", service.Namespace, service.ServiceName)
	return makeRequest("POST", path, service, &resp)
}

// UpsertIngress creates or updates an ingress and returns the ingress
func UpsertIngress(ingress Ingress) (*Ingress, error) {
	var resp apiResponse
	var ingressIDStr string
	resp.Data = &ingressIDStr

	path := fmt.Sprintf("/ingresses/upsert/%s/%s", ingress.Namespace, ingress.AppLabel)
	err := makeRequest("POST", path, ingress, &resp)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response data: %s", err.Error()), nil)
	}

	// The backend returns just the ingress ID as a string
	if err := json.Unmarshal(data, &ingressIDStr); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal ingress ID: %s", err.Error()), nil)
	}

	// Parse the ingress ID
	ingressID, err := uuid.Parse(ingressIDStr)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to parse ingress ID: %s", err.Error()), nil)
	}

	// Return the ingress object with the ID set
	ingress.IngressID = ingressID
	return &ingress, nil
}

// ============================================================
// Machine Usage API
// ============================================================

// GetUserMachineUsages lists machine usage records for a user
func GetUserMachineUsages(userID string) ([]MachineUsageRecord, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/machine-usage/user/%s", userID), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var usages []MachineUsageRecord
	if err := json.Unmarshal(data, &usages); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal machine usages: %s", err.Error()), nil)
	}
	return usages, nil
}

// GetMachineUsageByID retrieves a single machine usage record by ID
func GetMachineUsageByID(usageID string) (*MachineUsageRecord, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/machine-usage/%s", usageID), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var usage MachineUsageRecord
	if err := json.Unmarshal(data, &usage); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal machine usage: %s", err.Error()), nil)
	}
	return &usage, nil
}

// GetUsageCost calculates cost for a machine usage record
func GetUsageCost(usageID string) (*UsageCostResponse, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/machine-usage/%s/cost", usageID), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var cost UsageCostResponse
	if err := json.Unmarshal(data, &cost); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal usage cost: %s", err.Error()), nil)
	}
	return &cost, nil
}

// ============================================================
// Pricing Config API
// ============================================================

// ListPricingConfigs lists all pricing configurations
func ListPricingConfigs() ([]PricingConfig, error) {
	var resp apiResponse
	if err := makeRequest("GET", "/pricing/configs", nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var configs []PricingConfig
	if err := json.Unmarshal(data, &configs); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal pricing configs: %s", err.Error()), nil)
	}
	return configs, nil
}

// GetPricingConfig retrieves a single pricing config by ID
func GetPricingConfig(configID string) (*PricingConfig, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/pricing/configs/%s", configID), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var config PricingConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal pricing config: %s", err.Error()), nil)
	}
	return &config, nil
}

// GetPricingByRegionAndType looks up pricing for a specific region, machine type, and SLA tier
func GetPricingByRegionAndType(region, machineType, slaTier string) (*PricingConfig, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/pricing/lookup/%s/%s/%s", region, machineType, slaTier), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var config PricingConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal pricing config: %s", err.Error()), nil)
	}
	return &config, nil
}

// CalculateMachineCost calculates cost for a machine over a time range
func CalculateMachineCost(machineRefID, machineID string, req CostCalculationRequest) (*CostCalculationResponse, error) {
	var resp apiResponse
	if err := makeRequest("POST", fmt.Sprintf("/pricing/calculate/%s/%s", machineRefID, machineID), req, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var result CostCalculationResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal cost calculation: %s", err.Error()), nil)
	}
	return &result, nil
}

// ============================================================
// Billing Settings API
// ============================================================

// GetAutoTopupSettings retrieves auto-topup settings for an organization
func GetAutoTopupSettings(orgID string) (*AutoTopupSettings, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/billing/organizations/%s/auto-topup", orgID), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var settings AutoTopupSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal auto-topup settings: %s", err.Error()), nil)
	}
	return &settings, nil
}

// UpdateAutoTopupSettings updates auto-topup settings for an organization
func UpdateAutoTopupSettings(orgID string, req AutoTopupSettingsRequest) (*AutoTopupSettings, error) {
	var resp apiResponse
	if err := makeRequest("PUT", fmt.Sprintf("/billing/organizations/%s/auto-topup", orgID), req, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var settings AutoTopupSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal auto-topup settings: %s", err.Error()), nil)
	}
	return &settings, nil
}

// GetNotificationPreferences retrieves billing notification preferences for an organization
func GetNotificationPreferences(orgID string) (*NotificationPreferences, error) {
	var resp apiResponse
	if err := makeRequest("GET", fmt.Sprintf("/billing/organizations/%s/notifications", orgID), nil, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var prefs NotificationPreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal notification preferences: %s", err.Error()), nil)
	}
	return &prefs, nil
}

// UpdateNotificationPreferences updates billing notification preferences for an organization
func UpdateNotificationPreferences(orgID string, req NotificationPreferencesRequest) (*NotificationPreferences, error) {
	var resp apiResponse
	if err := makeRequest("PUT", fmt.Sprintf("/billing/organizations/%s/notifications", orgID), req, &resp); err != nil {
		return nil, err
	}
	data, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to marshal response: %s", err.Error()), nil)
	}
	var prefs NotificationPreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to unmarshal notification preferences: %s", err.Error()), nil)
	}
	return &prefs, nil
}

// isTransientWaitError reports whether a readiness poll failed for a reason
// that says nothing about the deployment: a connection refused or reset while
// the API restarts, a timeout, an EOF mid-response. A typed HTTP status is
// never transient — the server answered, and its answer is the outcome.
func isTransientWaitError(err error) bool {
	if err == nil {
		return false
	}
	if _, ok := err.(*HTTPStatusError); ok {
		return false
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"connection refused", "connection reset", "no such host", "eof",
		"i/o timeout", "timeout awaiting", "broken pipe", "server closed",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}
