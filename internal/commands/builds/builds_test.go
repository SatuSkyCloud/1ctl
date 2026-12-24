package builds

import (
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
)

const testBuildID = "0b9a3f0e-4a55-4a0f-9f0c-6f6a3f5b7c11"

// serve answers build status requests with the given bodies in order,
// repeating the last one, and returns the number of requests made.
func serve(t *testing.T, format string, code int, bodies ...string) *int {
	t.Helper()
	return servePath(t, format, code, "/v1/cli/builds/"+testBuildID+"/status", bodies...)
}

// servePath is serve for any request URI, including its query.
func servePath(t *testing.T, format string, code int, want string, bodies ...string) *int {
	t.Helper()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != want {
			t.Errorf("request = %s %s, want GET %s", r.Method, r.URL.RequestURI(), want)
		}
		body := bodies[min(calls, len(bodies)-1)]
		calls++
		w.WriteHeader(code)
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
	return &calls
}

func capture(t *testing.T, run func() error) (string, error) {
	t.Helper()
	original := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	runErr := run()
	_ = write.Close()
	os.Stdout = original
	output, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	return string(output), runErr
}

func build(status, logs, failure string) string {
	data, _ := json.Marshal(map[string]any{"error": false, "data": map[string]string{
		"build_id": testBuildID, "status": status, "logs": logs, "error_message": failure,
	}})
	return string(data)
}

func TestStatusShowsARunningBuildAsJSON(t *testing.T) {
	serve(t, "json", http.StatusOK, build("building", "step 1\n", ""))
	output, err := capture(t, func() error { return handleBuildStatus(testBuildID) })
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]string
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, output)
	}
	if report["status"] != "building" || report["build_id"] != testBuildID {
		t.Fatalf("report = %v", report)
	}
	if _, found := report["logs"]; found {
		t.Fatal("status must not carry the log")
	}
}

func TestStatusShowsTheReasonOfAFailedBuild(t *testing.T) {
	serve(t, "table", http.StatusOK, build("failed", "", "npm ci failed"))
	output, err := capture(t, func() error { return handleBuildStatus(testBuildID) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "npm ci failed") || strings.Contains(output, "--follow") {
		t.Fatalf("output = %s", output)
	}
}

func TestLogsFollowPrintsEachLineOnceAndReportsFailure(t *testing.T) {
	serve(t, "table", http.StatusOK,
		build("building", "step 1\n", ""),
		build("building", "step 1\n", ""),
		build("failed", "step 1\nstep 2\n", "exit code 1"))
	output, err := capture(t, func() error { return handleBuildLogs(testBuildID, true) })
	if err == nil || !strings.Contains(err.Error(), "exit code 1") {
		t.Fatalf("err = %v, want the build failure", err)
	}
	if strings.Count(output, "step 1") != 1 || strings.Count(output, "step 2") != 1 {
		t.Fatalf("each line must be printed once, got %q", output)
	}
}

func TestLogsOfAFailedBuild(t *testing.T) {
	serve(t, "table", http.StatusOK, build("failed", "step 1\n", "exit code 1"))
	if output, err := capture(t, func() error { return handleBuildLogs(testBuildID, false) }); err != nil || !strings.Contains(output, "step 1") {
		t.Fatalf("reading a log is not a failure: err = %v, output = %q", err, output)
	}
	if _, err := capture(t, func() error { return handleBuildLogs(testBuildID, true) }); err == nil {
		t.Fatal("--follow must exit non-zero for a failed build")
	}
}

func TestUnknownBuildFailsAtOnce(t *testing.T) {
	calls := serve(t, "table", http.StatusNotFound, `{"error":true,"message":"build not found"}`)
	if _, err := capture(t, func() error { return handleBuildLogs(testBuildID, true) }); err == nil {
		t.Fatal("an unknown build must fail")
	}
	if *calls != 1 {
		t.Fatalf("requests = %d, want 1", *calls)
	}
}

func TestInvalidIDIsRefusedWithoutARequest(t *testing.T) {
	calls := serve(t, "table", http.StatusOK, build("building", "", ""))
	if err := handleBuildStatus("my-app"); err == nil || !strings.Contains(err.Error(), "not a build ID") {
		t.Fatalf("err = %v", err)
	}
	if *calls != 0 {
		t.Fatalf("requests = %d, want 0", *calls)
	}
}

func TestFailureReasonLeavesOutTheBuilderOutput(t *testing.T) {
	for message, want := range map[string]string{
		"":              "",
		"exit code 1\n": "exit code 1",
		"build failed\n#1 step\n#2 step\n\nnpm ci: exit code 1\n": "build failed: npm ci: exit code 1",
	} {
		if got := failureReason(message); got != want {
			t.Errorf("failureReason(%q) = %q, want %q", message, got, want)
		}
	}
}

func TestBuildListShowsAppAndState(t *testing.T) {
	const body = `{"error":false,"count":1,"data":[{"build_id":"` + testBuildID + `","project":"api","status":"building","created_at":"2026-12-24T01:00:00Z","updated_at":"2026-12-24T01:00:05Z"}]}`
	servePath(t, "table", http.StatusOK, "/v1/cli/builds?limit=5&project=api", body)
	output, err := capture(t, func() error { return handleBuildList("api", 5) })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{testBuildID, "api", "building"} {
		if !strings.Contains(output, want) {
			t.Errorf("output lacks %q:\n%s", want, output)
		}
	}
}

func TestBuildListJSONIsAnArrayWhenEmpty(t *testing.T) {
	servePath(t, "json", http.StatusOK, "/v1/cli/builds?limit=20", `{"error":false,"count":0,"data":[]}`)
	output, err := capture(t, func() error { return handleBuildList("", 20) })
	if err != nil {
		t.Fatal(err)
	}
	var builds []map[string]any
	if err := json.Unmarshal([]byte(output), &builds); err != nil || builds == nil {
		t.Fatalf("output = %q, want an empty array (%v)", output, err)
	}
}

func TestBuildListRefusesALimitOutOfRangeWithoutARequest(t *testing.T) {
	calls := servePath(t, "table", http.StatusOK, "", `{}`)
	for _, limit := range []int{0, 101} {
		if handleBuildList("", limit) == nil {
			t.Errorf("limit %d must be refused", limit)
		}
	}
	if *calls != 0 {
		t.Errorf("%d requests, want none", *calls)
	}
}
