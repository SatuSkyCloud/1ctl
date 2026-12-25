package logs

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"1ctl/internal/api"
	satuskyctx "1ctl/internal/context"
	"1ctl/internal/deploy"
	"1ctl/internal/utils"

	gorillaws "github.com/gorilla/websocket"
)

// --- Handlers -----------------------------------------------------------

func handleLogs(ctx context.Context, in logsInput) error {
	if err := validateLogCount("tail", in.Tail); err != nil {
		return err
	}
	deploymentID, err := deploy.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}

	tail := in.Tail

	logs, meta, err := api.GetStoredLogs(deploymentID, tail)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to get logs: %s", err.Error()), nil)
	}

	// The platform may return the replicas' lines interleaved out of order.
	// Stable, so lines that share a timestamp keep the order they arrived in.
	sort.SliceStable(logs, func(i, j int) bool { return logs[i].Timestamp.Before(logs[j].Timestamp) })

	if utils.TryPrintJSON(newStoredLogsReport(deploymentID, logs, meta)) {
		return nil
	}

	if meta != nil {
		switch {
		case meta.Degraded:
			utils.PrintWarning("Loki unavailable; using stored deployment logs")
			if meta.FallbackReason != "" {
				utils.PrintInfo("Fallback reason: %s", meta.FallbackReason)
			}
		case meta.Source == "loki":
			utils.PrintInfo("Showing logs from Loki")
		}
	}

	if len(logs) == 0 {
		utils.PrintInfo("No logs found for deployment %s", deploymentID)
		return nil
	}

	utils.PrintHeader("Pod Logs")
	for _, log := range logs {
		fmt.Println(storedLogLine(log))
	}
	utils.PrintDivider()
	fmt.Printf("Showing last %d lines\n", len(logs))
	return nil
}

// storedLogsReport is the -o json form of stored logs. Records are sorted by
// timestamp, oldest first, and Logs is always an array.
type storedLogsReport struct {
	DeploymentID   string            `json:"deployment_id"`
	Source         string            `json:"source"`
	Degraded       bool              `json:"degraded"`
	FallbackReason string            `json:"fallback_reason,omitempty"`
	FallbackSource string            `json:"fallback_source,omitempty"`
	Count          int               `json:"count"`
	Logs           []storedLogRecord `json:"logs"`
}

type storedLogRecord struct {
	Timestamp time.Time `json:"timestamp"`
	PodName   string    `json:"pod_name,omitempty"`
	Container string    `json:"container,omitempty"`
	Level     string    `json:"level,omitempty"`
	Message   string    `json:"message"`

	ReleaseTag string `json:"release_tag,omitempty"`
	ReplicaTag string `json:"replica_tag,omitempty"`
}

// storedLogLine prints "[time] [source] message". The platform does not always
// establish the source; it is left out then instead of printing a placeholder.
func storedLogLine(log api.DeploymentLog) string {
	line := "[" + log.Timestamp.Format("2006-01-02 15:04:05") + "] "
	source := log.PodName
	if log.ReplicaTag != "" {
		source = log.ReplicaTag
		if log.ReleaseTag != "" {
			source = log.ReleaseTag + "/" + log.ReplicaTag
		}
	}
	if source != "" {
		line += "[" + source + "] "
	}
	return line + log.Message
}

func newStoredLogsReport(deploymentID string, logs []api.DeploymentLog, meta *api.DeploymentLogsMeta) storedLogsReport {
	report := storedLogsReport{DeploymentID: deploymentID, Count: len(logs), Logs: make([]storedLogRecord, 0, len(logs))}
	if meta != nil {
		report.Source, report.Degraded = meta.Source, meta.Degraded
		report.FallbackReason, report.FallbackSource = meta.FallbackReason, meta.FallbackSource
	}
	for _, log := range logs {
		report.Logs = append(report.Logs, storedLogRecord{
			Timestamp: log.Timestamp, PodName: log.PodName, Container: log.Container, Level: log.Level, Message: log.Message,
			ReleaseTag: log.ReleaseTag, ReplicaTag: log.ReplicaTag,
		})
	}
	return report
}

func handleLogsStream(ctx context.Context, in logsStreamInput) error {
	if err := validateLogCount("batch-size", in.BatchSize); err != nil {
		return err
	}
	namespace := in.Namespace
	appLabel := in.App
	batchSize := in.BatchSize
	resolvedDeploymentID := ""

	// Resolve deployment-id from --config if not provided directly
	if in.DeploymentID == "" && in.Namespace == "" {
		id, err := deploy.ResolveDeploymentID("", in.App, in.Config)
		if err == nil && id != "" {
			in.DeploymentID = id
		}
	}

	// Resolve via deployment ID if explicit flags not given
	if in.DeploymentID != "" {
		deployment, err := api.GetDeployment(in.DeploymentID)
		if err != nil {
			return utils.NewError(fmt.Sprintf("failed to get deployment: %s", err.Error()), nil)
		}
		namespace = deployment.Namespace
		appLabel = deployment.AppLabel
		resolvedDeploymentID = in.DeploymentID
	}

	if namespace == "" || appLabel == "" {
		return utils.NewError("provide --deployment-id, or both --namespace and --app", nil)
	}

	wsURL, err := api.StreamPodLogsWSURL(namespace, appLabel)
	if err != nil {
		return err
	}

	if batchSize > 0 {
		wsURL = fmt.Sprintf("%s?batchSize=%d", wsURL, batchSize)
	}

	headers := http.Header{}
	headers.Set("x-satusky-api-key", satuskyctx.GetToken())

	conn, _, err := gorillaws.DefaultDialer.Dial(wsURL, headers)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to connect to log stream: %s", err.Error()), nil)
	}
	defer conn.Close() //nolint:errcheck // cleanup on exit, error unactionable

	if resolvedDeploymentID != "" {
		utils.PrintInfo("Resolved deployment %s to %s/%s", resolvedDeploymentID, namespace, appLabel)
	} else {
		utils.PrintInfo("Using explicit log target %s/%s", namespace, appLabel)
	}
	if batchSize > 0 {
		utils.PrintInfo("Showing historical replay from stored logs, then following live logs")
	} else {
		utils.PrintInfo("Following live Kubernetes logs only")
	}
	utils.PrintInfo("Streaming logs for %s/%s - press Ctrl+C to stop", namespace, appLabel)

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			// Normal close on Ctrl+C or server disconnect
			return nil
		}
		fmt.Println(string(msg))
	}
}

func validateLogCount(name string, value int) error {
	if value < 1 || value > 2000 {
		return utils.NewError(fmt.Sprintf("%s must be between 1 and 2000", name), nil)
	}
	return nil
}
