package logs

import (
	"testing"
	"time"

	"1ctl/internal/api"
)

func TestStoredLogLineNamesItsSource(t *testing.T) {
	at := time.Date(2026, 12, 25, 23, 30, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		log  api.DeploymentLog
		want string
	}{
		"release and copy": {api.DeploymentLog{ReleaseTag: "abc234", ReplicaTag: "def567"}, "[2026-12-25 23:30:00] [abc234/def567] ready"},
		"copy only":        {api.DeploymentLog{ReplicaTag: "def567"}, "[2026-12-25 23:30:00] [def567] ready"},
		"older platform":   {api.DeploymentLog{}, "[2026-12-25 23:30:00] ready"},
		"pod name":         {api.DeploymentLog{PodName: "shop-0"}, "[2026-12-25 23:30:00] [shop-0] ready"},
	} {
		t.Run(name, func(t *testing.T) {
			test.log.Timestamp, test.log.Message = at, "ready"
			if got := storedLogLine(test.log); got != test.want {
				t.Fatalf("line = %q, want %q", got, test.want)
			}
			report := newStoredLogsReport("id", []api.DeploymentLog{test.log}, nil)
			if got := report.Logs[0]; got.ReleaseTag != test.log.ReleaseTag || got.ReplicaTag != test.log.ReplicaTag {
				t.Fatalf("report lost the source: %+v", got)
			}
		})
	}
}
