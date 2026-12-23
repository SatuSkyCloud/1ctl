package logs

import (
	stdcontext "context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cliContext "1ctl/internal/context"
	"1ctl/internal/utils"

	"github.com/google/uuid"
)

// runStoredLogs serves body as the stored logs and returns stdout.
func runStoredLogs(t *testing.T, format, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	originalStore := cliContext.Default()
	configDir := filepath.Join(t.TempDir(), ".satusky")
	if err := os.MkdirAll(filepath.Join(configDir, "profiles"), 0750); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"profiles/test.json": "{}", "context.json": `{"active_profile":"test"}`} {
		if err := os.WriteFile(filepath.Join(configDir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cliContext.SetDefault(cliContext.NewTestStore(configDir))
	t.Cleanup(func() { cliContext.SetDefault(originalStore) })
	if err := cliContext.SetToken("test-token"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SATUSKY_API_URL", server.URL+"/v1/cli")
	utils.SetOutputFormat(format)
	t.Cleanup(func() { utils.SetOutputFormat("table") })

	original := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	runErr := handleLogs(stdcontext.Background(), logsInput{DeploymentID: uuid.NewString(), Tail: 10})
	_ = write.Close()
	os.Stdout = original
	if runErr != nil {
		t.Fatal(runErr)
	}
	output, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

const outOfOrderLogs = `{"error":false,"source":"stored","degraded":true,"fallback_reason":"unavailable","data":[
 {"timestamp":"2026-12-22T01:00:02Z","message":"second"},
 {"timestamp":"2026-12-22T01:00:01.5Z","message":"first\nTraceback:\n  line 2","pod_name":"web-1"}]}`

// #156: -o json printed the text report.
func TestStoredLogsJSON(t *testing.T) {
	output := runStoredLogs(t, "json", outOfOrderLogs)
	var report storedLogsReport
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, output)
	}
	if report.Source != "stored" || !report.Degraded || report.FallbackReason != "unavailable" || report.Count != 2 {
		t.Fatalf("source or fallback state missing: %+v", report)
	}
	if report.Logs[0].Message != "first\nTraceback:\n  line 2" || report.Logs[0].PodName != "web-1" || report.Logs[1].Message != "second" {
		t.Fatalf("records not sorted or changed: %+v", report.Logs)
	}
	if strings.Count(output, "pod_name") != 1 {
		t.Fatalf("pod_name must be left out when it was not supplied: %s", output)
	}
}

func TestStoredLogsJSONEmpty(t *testing.T) {
	output := runStoredLogs(t, "json", `{"error":false,"source":"stored","data":null}`)
	if !json.Valid([]byte(output)) || !strings.Contains(output, `"logs": []`) {
		t.Fatalf("want an empty array, got %s", output)
	}
}

func TestStoredLogsTableStaysText(t *testing.T) {
	output := runStoredLogs(t, "table", outOfOrderLogs)
	for _, want := range []string{"Pod Logs", "[web-1] first", "Showing last 2 lines"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q in %s", want, output)
		}
	}
	if strings.Contains(output, "unknown") || strings.Index(output, "first") > strings.Index(output, "second") {
		t.Fatalf("placeholder pod name or wrong order: %s", output)
	}
}
