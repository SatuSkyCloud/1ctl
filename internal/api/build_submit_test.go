package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func buildContextArchive(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "context.tar.gz")
	if err := os.WriteFile(path, []byte("not-a-real-archive"), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return path
}

func testBuildRequest(t *testing.T) BuildRequest {
	t.Helper()
	return BuildRequest{ContextPath: buildContextArchive(t), Project: "backend", Dockerfile: "Dockerfile"}
}

func buildSubmitServer(t *testing.T, status int, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1/cli"
}

// A cloud build is queued rather than performed, so the backend answers
// 202 Accepted with the build ID to poll. Enumerating 200 and 201 as the only
// acceptable codes turned that correct response into "deployment failed" while
// the build carried on running server-side.
func TestSubmitBuildAcceptsQueuedResponse(t *testing.T) {
	configureAdminAPITestContext(t, buildSubmitServer(t, http.StatusAccepted,
		`{"error":false,"data":{"build_id":"a6be58ac-afb4-46bd-a29f-c1b4f25a70e4","status":"queued"}}`))

	buildID, err := SubmitBuild(testBuildRequest(t))

	if err != nil {
		t.Fatalf("SubmitBuild() error = %v, want the queued build to be accepted", err)
	}
	if buildID != "a6be58ac-afb4-46bd-a29f-c1b4f25a70e4" {
		t.Fatalf("buildID = %q, want the ID from the accepted response", buildID)
	}
}

func TestSubmitBuildAcceptsOKAndCreated(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusCreated} {
		configureAdminAPITestContext(t, buildSubmitServer(t, status,
			`{"error":false,"data":{"build_id":"11111111-1111-1111-1111-111111111111","status":"queued"}}`))

		buildID, err := SubmitBuild(testBuildRequest(t))
		if err != nil {
			t.Fatalf("SubmitBuild() with HTTP %d error = %v", status, err)
		}
		if buildID == "" {
			t.Fatalf("SubmitBuild() with HTTP %d returned an empty build ID", status)
		}
	}
}

// Issue #132: the server's 413 body is a bare "Request Entity Too Large".
// The CLI must say how big the upload was and what to exclude.
func TestSubmitBuildExplainsRequestEntityTooLarge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = w.Write([]byte("Request Entity Too Large"))
	}))
	t.Cleanup(server.Close)
	configureAdminAPITestContext(t, server.URL+"/v1/cli")

	_, err := SubmitBuild(testBuildRequest(t))

	if err == nil {
		t.Fatal("SubmitBuild() error = nil, want the 413 reported")
	}
	for _, want := range []string{"build context is too large", "MB compressed", ".dockerignore", "node_modules"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to mention %q", err, want)
		}
	}
}

// A real rejection must still be reported, otherwise widening the accepted
// range would swallow genuine failures.
func TestSubmitBuildReportsRejection(t *testing.T) {
	configureAdminAPITestContext(t, buildSubmitServer(t, http.StatusBadRequest,
		`{"error":true,"message":"dockerfile not found"}`))

	_, err := SubmitBuild(testBuildRequest(t))

	if err == nil {
		t.Fatal("SubmitBuild() error = nil, want the rejection reported")
	}
	if !strings.Contains(err.Error(), "dockerfile not found") {
		t.Fatalf("error = %q, want the server's reason", err)
	}
}

// An envelope flagged as an error is a rejection whatever the status code says.
func TestSubmitBuildHonoursTheErrorFlag(t *testing.T) {
	configureAdminAPITestContext(t, buildSubmitServer(t, http.StatusAccepted,
		`{"error":true,"data":{"build_id":"","status":"failed"}}`))

	_, err := SubmitBuild(testBuildRequest(t))

	if err == nil {
		t.Fatal("SubmitBuild() error = nil, want the flagged rejection reported")
	}
}

// An accepted response carrying no build ID would otherwise return an empty
// string and leave the caller polling /builds//status indefinitely.
func TestSubmitBuildRejectsAnAcceptedResponseWithNoBuildID(t *testing.T) {
	configureAdminAPITestContext(t, buildSubmitServer(t, http.StatusAccepted,
		`{"error":false,"data":{"status":"queued"}}`))

	_, err := SubmitBuild(testBuildRequest(t))

	if err == nil {
		t.Fatal("SubmitBuild() error = nil, want a missing build ID reported")
	}
	if !strings.Contains(err.Error(), "no build ID") {
		t.Fatalf("error = %q, want it to name the missing build ID", err)
	}
}

func TestSubmitBuildSendsArgsAndSecretsInOrder(t *testing.T) {
	var fields []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader, err := r.MultipartReader()
		if err != nil {
			t.Errorf("MultipartReader() error = %v", err)
			return
		}
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			if name := part.FormName(); name == "build_arg" || name == "build_secret" {
				value, _ := io.ReadAll(part)
				fields = append(fields, fmt.Sprintf("%s:%s", name, value))
			}
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"error":false,"data":{"build_id":"b1"}}`))
	}))
	t.Cleanup(server.Close)
	configureAdminAPITestContext(t, server.URL+"/v1/cli")

	build := testBuildRequest(t)
	build.Args = map[string]string{"C": "", "A": "x=1,y=2", "B": "two words"}
	build.Secrets = map[string]string{"npmrc": "line1\nline2\n", "npm.token": "s=1"}
	if _, err := SubmitBuild(build); err != nil {
		t.Fatalf("SubmitBuild() error = %v", err)
	}

	want := []string{
		"build_arg:A=x=1,y=2", "build_arg:B=two words", "build_arg:C=",
		"build_secret:npm.token=s=1", "build_secret:npmrc=line1\nline2\n",
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %q, want %q", fields, want)
	}
}
