package builds

import (
	"fmt"
	"io"
	"os"
	"strings"

	"1ctl/internal/api"
	"1ctl/internal/utils"

	"github.com/google/uuid"
)

const (
	statusCompleted = "completed"
	statusFailed    = "failed"
)

// buildReport is the JSON form of "builds status". The log is left out because
// it can be long; "builds logs" returns it.
type buildReport struct {
	BuildID      string `json:"build_id"`
	Status       string `json:"status"`
	ImageRef     string `json:"image_ref,omitempty"`
	ImageArch    string `json:"image_arch,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

func newBuildReport(status *api.BuildStatusResponse) buildReport {
	return buildReport{
		BuildID:      status.BuildID,
		Status:       status.Status,
		ImageRef:     status.ImageRef,
		ImageArch:    status.ImageArch,
		ErrorMessage: status.ErrorMessage,
	}
}

func getBuild(buildID string) (*api.BuildStatusResponse, error) {
	buildID = strings.TrimSpace(buildID)
	if _, err := uuid.Parse(buildID); err != nil {
		return nil, utils.NewError(fmt.Sprintf("%q is not a build ID; '1ctl deploy' prints the ID when the build is queued", buildID), nil)
	}
	status, err := api.GetBuildStatus(buildID)
	if err != nil {
		return nil, fmt.Errorf("failed to read build %s (only the user and organization that started it can see it): %w", buildID, err)
	}
	return status, nil
}

func handleBuildList(app string, limit int) error {
	if limit < 1 || limit > maxListLimit {
		return utils.NewError(fmt.Sprintf("--limit must be from 1 to %d", maxListLimit), nil)
	}
	builds, err := api.ListBuilds(strings.TrimSpace(app), limit)
	if err != nil {
		return fmt.Errorf("failed to list builds: %w", err)
	}
	if utils.PrintListOrJSON(builds, "No builds found") {
		return nil
	}
	rows := make([][]string, 0, len(builds))
	for _, build := range builds {
		rows = append(rows, []string{build.BuildID, build.Project, build.Status, build.CreatedAt.Local().Format("2006-01-02 15:04:05")})
	}
	utils.PrintTable([]string{"BUILD ID", "APP", "STATUS", "QUEUED AT"}, rows)
	return nil
}

func handleBuildStatus(buildID string) error {
	status, err := getBuild(buildID)
	if err != nil {
		return err
	}
	if utils.TryPrintJSON(newBuildReport(status)) {
		return nil
	}
	utils.PrintHeader("Build %s", status.BuildID)
	utils.PrintStatusLine("Status", status.Status)
	if status.ImageRef != "" {
		utils.PrintStatusLine("Image", status.ImageRef)
	}
	if status.ImageArch != "" {
		utils.PrintStatusLine("Architecture", status.ImageArch)
	}
	if status.ErrorMessage != "" {
		utils.PrintStatusLine("Error", failureReason(status.ErrorMessage))
	}
	if status.Status != statusCompleted {
		utils.PrintInfo("Log: 1ctl builds logs %s%s", status.BuildID, followHint(status.Status))
	}
	return nil
}

// failureReason shortens an error that carries the whole builder output to its
// first and last lines: what failed and why. The full text is in the log and in
// the JSON output.
func failureReason(message string) string {
	lines := make([]string, 0)
	for line := range strings.Lines(message) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) <= 2 {
		return strings.Join(lines, ": ")
	}
	return lines[0] + ": " + lines[len(lines)-1]
}

func followHint(status string) string {
	if status == statusFailed {
		return ""
	}
	return " --follow"
}

func handleBuildLogs(buildID string, follow bool) error {
	// Read once first: a wrong ID must fail at once instead of being retried
	// by the wait loop, which tolerates temporary errors.
	status, err := getBuild(buildID)
	if err != nil {
		return err
	}
	if follow && status.Status != statusCompleted && status.Status != statusFailed {
		return followBuild(status.BuildID)
	}
	if utils.IsJSONOutput() {
		utils.TryPrintJSON(struct {
			buildReport
			Logs string `json:"logs"`
		}{newBuildReport(status), status.Logs})
	} else if err := printBuildLog(os.Stdout, status); err != nil {
		return err
	}
	if follow && status.Status == statusFailed {
		return utils.NewError(fmt.Sprintf("cloud build failed: %s", failureReason(status.ErrorMessage)), nil)
	}
	return nil
}

func printBuildLog(out io.Writer, status *api.BuildStatusResponse) error {
	if strings.TrimSpace(status.Logs) == "" {
		utils.PrintInfo("No log lines yet (build is %s)", status.Status)
		return nil
	}
	_, err := fmt.Fprintln(out, strings.TrimRight(status.Logs, "\n"))
	return err
}

func followBuild(buildID string) error {
	out := io.Writer(os.Stdout)
	if utils.IsJSONOutput() {
		out = os.Stderr // stdout carries only the final JSON document
	}
	result, err := api.WaitForBuildResult(buildID, out)
	if err != nil {
		return err
	}
	if utils.TryPrintJSON(buildReport{BuildID: buildID, Status: statusCompleted, ImageRef: result.ImageRef, ImageArch: result.ImageArch}) {
		return nil
	}
	utils.PrintSuccess("Cloud build complete: %s", result.ImageRef)
	return nil
}
