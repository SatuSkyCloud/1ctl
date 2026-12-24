package api

import (
	"1ctl/internal/config"
	"1ctl/internal/utils"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// DeploymentIntent is the durable desired-state contract accepted by
// POST /v1/cli/deployments/intent. It intentionally carries secret key names,
// never secret values.
type DeploymentIntent struct {
	Deployment  Deployment                   `json:"deployment"`
	Environment []KeyValuePair               `json:"environment,omitempty"`
	Config      DeploymentDesiredStateConfig `json:"config,omitempty" tstype:",required"`
	Volumes     []DeploymentIntentVolume     `json:"volumes,omitempty"`
	Service     *DeploymentIntentService     `json:"service,omitempty"`
	PublicRoute *DeploymentIntentPublicRoute `json:"public_route,omitempty"`
	// VolumeGroup is "auto", "off" or a group id; empty means "auto".
	VolumeGroup string `json:"volume_group,omitempty"`
}

type DeploymentScaleRequest struct {
	Replicas int32 `json:"replicas"`
}

type DeploymentScaleResult struct {
	DeploymentID string `json:"deployment_id"`
	Replicas     int32  `json:"replicas"`
}

type DeploymentScaleAccepted struct {
	Error             bool                  `json:"error"`
	Message           string                `json:"message"`
	Data              DeploymentScaleResult `json:"data"`
	DesiredGeneration int64                 `json:"desired_generation"`
}

// ScaleDeployment persists a replica-only desired-state mutation. Retrying a
// transient failure reuses requestID so the backend can replay one generation.
func ScaleDeployment(deploymentID string, replicas int32, requestID string) (*DeploymentScaleAccepted, error) {
	if strings.TrimSpace(requestID) == "" {
		return nil, utils.NewError("X-Request-ID is required", nil)
	}

	response := &DeploymentScaleAccepted{}
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	endpoint := strings.TrimSuffix(config.GetConfig().ApiURL, "/") + "/deployments/" + url.PathEscape(deploymentID) + "/scale"
	if err := makeRequestURLWithHeadersRetry(http.MethodPost, endpoint, DeploymentScaleRequest{Replicas: replicas}, response, headers); err != nil {
		return nil, fmt.Errorf("scale deployment: %w", err)
	}
	return response, nil
}

type DeploymentDesiredStateConfig struct {
	StartupProbe    *DeploymentProbe           `json:"startup_probe,omitempty"`
	ReadinessProbe  *DeploymentProbe           `json:"readiness_probe,omitempty"`
	LivenessProbe   *DeploymentProbe           `json:"liveness_probe,omitempty"`
	RequiredSecrets []DeploymentRequiredSecret `json:"required_secrets,omitempty"`
}

type DeploymentRequiredSecret struct {
	Key string `json:"key"`
}

type DeploymentProbe struct {
	HTTPGet   *DeploymentHTTPGetProbe   `json:"http_get,omitempty"`
	TCPSocket *DeploymentTCPSocketProbe `json:"tcp_socket,omitempty"`
	Exec      *DeploymentExecProbe      `json:"exec,omitempty"`

	InitialDelaySeconds *int32 `json:"initial_delay_seconds,omitempty"`
	TimeoutSeconds      *int32 `json:"timeout_seconds,omitempty"`
	PeriodSeconds       *int32 `json:"period_seconds,omitempty"`
	SuccessThreshold    *int32 `json:"success_threshold,omitempty"`
	FailureThreshold    *int32 `json:"failure_threshold,omitempty"`
}

type DeploymentHTTPGetProbe struct {
	Path string `json:"path"`
	Port int32  `json:"port"`
}

type DeploymentTCPSocketProbe struct {
	Port int32 `json:"port"`
}

type DeploymentExecProbe struct {
	Command []string `json:"command"`
}

type DeploymentIntentVolume struct {
	VolumeName   string `json:"volume_name"`
	ClaimName    string `json:"claim_name"`
	StorageClass string `json:"storage_class"`
	StorageSize  string `json:"storage_size"`
	MountPath    string `json:"mount_path"`
}

type DeploymentIntentService struct {
	Name string `json:"name"`
	Port int32  `json:"port"`
}

type DeploymentIntentPublicRoute struct {
	Kind string `json:"kind"`
}

// DeploymentIntentAccepted is the backend's asynchronous acceptance record.
// A pending state means the desired state was persisted, not that the workload
// has already become healthy.
type DeploymentIntentAccepted struct {
	OperationID            string   `json:"operation_id"`
	DeploymentID           string   `json:"deployment_id"`
	Namespace              string   `json:"namespace"`
	AppLabel               string   `json:"app_label"`
	Generation             int64    `json:"generation"`
	ConfigRevision         int64    `json:"config_revision"`
	ConfigSHA256           string   `json:"config_sha256"`
	State                  string   `json:"state"`
	StatusURL              string   `json:"status_url"`
	MissingRequiredSecrets []string `json:"missing_required_secrets,omitempty"`
	// RemovedEnvironmentKeys names the plain settings the app had and this
	// deploy no longer sets. Older backends omit it.
	RemovedEnvironmentKeys []string `json:"removed_environment_keys,omitempty"`
	// RunAsUserSource is where the container's uid comes from: declared,
	// image, platform_default or unknown. Older backends omit it.
	RunAsUserSource string `json:"run_as_user_source,omitempty"`
	// EffectiveRunAsUser is the uid the platform sets, when it sets one.
	EffectiveRunAsUser *int64 `json:"effective_run_as_user,omitempty"`
	// VolumeGroup is the group that owns the app's volumes. Older backends omit
	// it, and so does an app without a volume.
	VolumeGroup *int64 `json:"volume_group,omitempty"`
	// VolumeGroupChanged is true when this deploy changes the group of the files
	// on a volume the app already had.
	VolumeGroupChanged bool `json:"volume_group_changed,omitempty"`
}

// RunAsUserSourcePlatformDefault means the image has no numeric non-root USER,
// so the platform runs it as uid 1000 (#148).
const RunAsUserSourcePlatformDefault = "platform_default"

// CreateDeploymentIntent sends one logical, idempotent desired-state mutation.
// Transient failures are retried with the same request ID; 202 is a successful
// asynchronous acceptance and is returned without being mistaken for readiness.
func CreateDeploymentIntent(intent DeploymentIntent, requestID string) (*DeploymentIntentAccepted, error) {
	if strings.TrimSpace(requestID) == "" {
		return nil, utils.NewError("X-Request-ID is required", nil)
	}

	response := &DeploymentIntentAccepted{}
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	endpoint := strings.TrimSuffix(config.GetConfig().ApiURL, "/") + "/deployments/intent"
	if err := makeRequestURLWithHeadersRetry(http.MethodPost, endpoint, intent, response, headers); err != nil {
		return nil, fmt.Errorf("create deployment intent: %w", err)
	}
	return response, nil
}
