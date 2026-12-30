package api

import (
	"1ctl/internal/config"
	"1ctl/internal/context"
	"1ctl/internal/utils"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// buildUploadClient is a dedicated client for build context uploads.
// Uses a longer timeout than the shared API client because build archives
// can be large and the upload may take time on slow connections.
var buildUploadClient = &http.Client{
	Timeout: 5 * time.Minute,
}

// BuildResponse is returned by POST /v1/cli/builds.
type BuildResponse struct {
	BuildID string `json:"build_id"`
	Status  string `json:"status"`
}

// BuildStatusResponse is returned by GET /v1/cli/builds/{id}/status.
type BuildStatusResponse struct {
	BuildID      string `json:"build_id"`
	Status       string `json:"status"`        // queued | building | completed | failed
	ImageRef     string `json:"image_ref"`     // populated when Status == "completed"
	ImageArch    string `json:"image_arch"`    // "amd64", "arm64", or "" if detection failed
	Logs         string `json:"logs"`          // accumulated build stdout
	ErrorMessage string `json:"error_message"` // populated when Status == "failed"
	Attempt      int    `json:"attempt"`       // goes up when the build starts again; 0 from an older API
}

// BuildSummary is one row of GET /v1/cli/builds. It has no log or error text;
// GetBuildStatus returns those for one build.
type BuildSummary struct {
	BuildID   string    `json:"build_id"`
	Project   string    `json:"project"`
	Status    string    `json:"status"`
	ImageRef  string    `json:"image_ref,omitempty"`
	ImageArch string    `json:"image_arch,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const (
	BuildBackendDefault = ""
	BuildBackendDepot   = "depot"
)

// BuildRequest describes one cloud build.
type BuildRequest struct {
	ContextPath string // gzipped tar made by docker.PackageContext
	Project     string
	Dockerfile  string // slash-separated path inside the context
	Builder     string // BuildBackendDefault or BuildBackendDepot
	Args        map[string]string
	// Secrets maps a secret id to its value. Never print it or put a value in
	// an error.
	Secrets map[string]string
}

// SubmitBuild uploads the gzipped build context to the backend and returns the
// build ID. The backend selects a cloud builder, builds the image, and pushes it
// to the internal registry.
func SubmitBuild(build BuildRequest) (string, error) {
	token := context.GetToken()
	if token == "" {
		return "", utils.NewError("not authenticated. Please run '1ctl auth login' to authenticate", nil)
	}

	f, err := os.Open(build.ContextPath) // #nosec G304 -- caller-supplied temp file from PackageContext
	if err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to open context archive: %s", err.Error()), nil)
	}
	defer func() { _ = f.Close() }() //nolint:errcheck

	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)

	part, err := w.CreateFormFile("context", filepath.Base(build.ContextPath))
	if err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to create form file: %s", err.Error()), nil)
	}
	if _, err := io.Copy(part, f); err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to write context to form: %s", err.Error()), nil)
	}

	for _, pair := range []struct{ key, val string }{
		{"project", build.Project},
		{"dockerfile", build.Dockerfile},
	} {
		if err := w.WriteField(pair.key, pair.val); err != nil {
			return "", utils.NewError(fmt.Sprintf("failed to write %s field: %s", pair.key, err.Error()), nil)
		}
	}
	if build.Builder != "" {
		if err := w.WriteField("builder", build.Builder); err != nil {
			return "", utils.NewError(fmt.Sprintf("failed to write builder field: %s", err.Error()), nil)
		}
	}
	if err := writeSortedPairs(w, "build_arg", build.Args); err != nil {
		return "", err
	}
	if err := writeSortedPairs(w, "build_secret", build.Secrets); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to close multipart writer: %s", err.Error()), nil)
	}

	cfg := config.GetConfig()
	apiURL := cfg.ApiURL + "/builds"

	// Enforce HTTPS for non-localhost API URLs to prevent token leakage
	if !utils.IsLocalhostURL(apiURL) && !strings.HasPrefix(apiURL, "https://") {
		return "", utils.NewError(fmt.Sprintf("refusing to send auth token over insecure connection (%s). Use HTTPS or http://localhost for local development", cfg.ApiURL), nil)
	}

	req, err := http.NewRequest("POST", apiURL, body)
	if err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to create request: %s", err.Error()), nil)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("x-satusky-api-key", token)
	if email := context.GetEmail(); email != "" {
		req.Header.Set("x-satusky-user-email", email)
	}

	resp, err := buildUploadClient.Do(req)
	if err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to submit build: %s", err.Error()), nil)
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to read build response: %s", err.Error()), nil)
	}
	// A cloud build is queued, not performed, so the server answers 202 Accepted
	// with the build ID to poll. Accept the whole 2xx range rather than a list of
	// codes: the meaningful question is whether the submission was accepted, and
	// enumerating codes made a correct async response read as a failure while the
	// build ran on regardless.
	if resp.StatusCode == http.StatusRequestEntityTooLarge {
		return "", buildContextTooLargeError(build.ContextPath)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		var apiErr APIError
		if jsonErr := json.Unmarshal(respBody, &apiErr); jsonErr == nil && apiErr.Message != "" {
			return "", utils.NewError(fmt.Sprintf("build submission failed: %s", apiErr.Message), nil)
		}
		return "", utils.NewError(fmt.Sprintf("build submission failed (HTTP %d): %s", resp.StatusCode, string(respBody)), nil)
	}

	var apiResp struct {
		Error bool          `json:"error"`
		Data  BuildResponse `json:"data"`
	}
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return "", utils.NewError(fmt.Sprintf("failed to parse build response: %s", err.Error()), nil)
	}
	if apiResp.Error {
		return "", utils.NewError("build submission rejected by server", nil)
	}
	// Without this an accepted-but-empty response returns a blank ID and the
	// caller polls /builds//status forever instead of reporting the problem.
	if strings.TrimSpace(apiResp.Data.BuildID) == "" {
		return "", utils.NewError("build was accepted but the server returned no build ID", nil)
	}
	return apiResp.Data.BuildID, nil
}

// writeSortedPairs writes one "name=value" form field per entry, in name order.
func writeSortedPairs(w *multipart.Writer, field string, pairs map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(pairs)) {
		if err := w.WriteField(field, name+"="+pairs[name]); err != nil {
			return utils.NewError(fmt.Sprintf("failed to write %s field: %s", field, err.Error()), nil)
		}
	}
	return nil
}

// GetBuildStatus returns the current build status and any accumulated logs.
func GetBuildStatus(buildID string) (*BuildStatusResponse, error) {
	var resp struct {
		Error bool                `json:"error"`
		Data  BuildStatusResponse `json:"data"`
	}
	if err := makeRequest("GET", fmt.Sprintf("/builds/%s/status", buildID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp.Data, nil
}

// ListBuilds returns the newest builds the caller started in the active
// organization, newest first. An empty project lists every app.
func ListBuilds(project string, limit int) ([]BuildSummary, error) {
	query := url.Values{"limit": {strconv.Itoa(limit)}}
	if project != "" {
		query.Set("project", project)
	}
	var resp struct {
		Error bool           `json:"error"`
		Data  []BuildSummary `json:"data"`
	}
	if err := makeRequest("GET", "/builds?"+query.Encode(), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Data, nil
}

// BuildResult holds the outcome of a completed cloud build.
type BuildResult struct {
	ImageRef  string
	ImageArch string // "amd64", "arm64", or "" if detection failed
}

// WaitForBuildResult polls the cloud-build job until completion, streaming
// new log lines to progressWriter, and returns the BuildResult (image ref +
// detected image architecture).
//
// A build waits its turn and can start again on the server. Neither counts
// against the time one run may take; buildMaxWait bounds the whole wait.
func WaitForBuildResult(buildID string, progressWriter io.Writer) (*BuildResult, error) {
	deadline := newBuildDeadline(time.Now())
	ticker := time.NewTicker(buildPollInterval)
	defer ticker.Stop()

	var printed string

	for time.Now().Before(deadline.at) {
		<-ticker.C

		status, err := GetBuildStatus(buildID)
		if err != nil {
			continue
		}

		if deadline.observe(time.Now(), status.Status, status.Attempt) {
			if _, err := fmt.Fprintln(progressWriter, "  The build was interrupted and is starting again."); err != nil {
				return nil, utils.NewError(fmt.Sprintf("failed to write build log: %s", err.Error()), nil)
			}
		}

		if status.Logs != printed {
			// A new run replaces the log, so print it from its start.
			newLogs := strings.TrimPrefix(status.Logs, printed)
			scanner := bufio.NewScanner(strings.NewReader(newLogs))
			for scanner.Scan() {
				if _, err := fmt.Fprintf(progressWriter, "  %s\n", scanner.Text()); err != nil {
					return nil, utils.NewError(fmt.Sprintf("failed to write build log: %s", err.Error()), nil)
				}
			}
			printed = status.Logs
		}

		switch status.Status {
		case "completed":
			return &BuildResult{ImageRef: status.ImageRef, ImageArch: status.ImageArch}, nil
		case "failed":
			msg := status.ErrorMessage
			if msg == "" {
				msg = "unknown error"
			}
			return nil, utils.NewError(fmt.Sprintf("cloud build failed: %s", msg), nil)
		}
	}

	return nil, utils.NewError(fmt.Sprintf("cloud build did not finish after %v; follow it with \"1ctl builds logs --follow %s\"",
		time.Since(deadline.started).Round(time.Minute), buildID), nil)
}

const (
	buildPollInterval = 3 * time.Second
	// buildRunLimit is how long one run of a build may take.
	buildRunLimit = 15 * time.Minute
	// buildMaxWait bounds the wait with queueing and restarts included.
	buildMaxWait = 45 * time.Minute
)

// buildDeadline is the moment to stop waiting for a build.
type buildDeadline struct {
	started time.Time
	at      time.Time
	attempt int
}

func newBuildDeadline(now time.Time) *buildDeadline {
	return &buildDeadline{started: now, at: now.Add(buildRunLimit)}
}

// observe gives the build a full run from now while it is queued or when it
// started again. It reports whether the build started again.
func (d *buildDeadline) observe(now time.Time, status string, attempt int) bool {
	restarted := d.attempt > 0 && attempt > d.attempt
	if status == "queued" || attempt > d.attempt {
		d.at = now.Add(buildRunLimit)
		if limit := d.started.Add(buildMaxWait); d.at.After(limit) {
			d.at = limit
		}
	}
	d.attempt = max(d.attempt, attempt)
	return restarted
}

// buildContextTooLargeError explains an HTTP 413 from the build upload. The
// server's own body is a bare "Request Entity Too Large", which says nothing
// about what to change.
func buildContextTooLargeError(contextTarPath string) error {
	size := "unknown size"
	if info, err := os.Stat(contextTarPath); err == nil {
		size = fmt.Sprintf("%.1f MB compressed", float64(info.Size())/(1024*1024))
	}
	// The caller re-wraps this message, so the advice lives in the message
	// itself rather than in a separate remediation field.
	return utils.NewError(fmt.Sprintf(
		"build context is too large to upload (%s). Exclude dependencies and build output "+
			"in .dockerignore (for example node_modules, .git, .next, dist); the build installs "+
			"dependencies itself, so they do not need to be uploaded", size), nil)
}
