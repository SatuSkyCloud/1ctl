package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// supersededServer answers a deployment that is always live and ready, and
// takes the desired generation and image from release, which receives the number
// of the release lookup.
func supersededServer(t *testing.T, release func(lookup int) (int64, string)) {
	t.Helper()
	lookups := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/deployments/id/"):
			lookups++
			generation, image := release(lookups)
			_, _ = fmt.Fprintf(w, `{"error":false,"data":{"image":%q,"desired_generation":%d}}`, image, generation)
		case strings.Contains(r.URL.Path, "/deployments/status/"):
			_, _ = fmt.Fprint(w, `{"data":{"status":"Running"}}`)
		default:
			writeLiveReadiness(w, readinessStatus("verified", "current", "available"))
		}
	}))
	t.Cleanup(server.Close)
	configureAdminAPITestContext(t, server.URL+"/v1/cli")
}

// #163: a broken image must not look shipped because a later, fixed release
// became ready while the first command was still waiting.
func TestWaitForDeploymentSuperseded(t *testing.T) {
	tests := map[string]struct {
		release    func(lookup int) (int64, string)
		superseded bool
	}{
		"replaced before the first check": {func(int) (int64, string) { return 2, "app:fixed" }, true},
		"replaced while readiness was read": {func(lookup int) (int64, string) {
			if lookup == 1 {
				return 1, "app:broken"
			}
			return 2, "app:fixed"
		}, true},
		"same generation":                   {func(int) (int64, string) { return 1, "app:broken" }, false},
		"newer generation, same image":      {func(int) (int64, string) { return 3, "app:broken" }, false},
		"backend that omits the generation": {func(int) (int64, string) { return 0, "" }, false},
	}
	for name, tt := range tests {
		for _, mode := range []DeploymentWaitMode{DeploymentWaitModeApplication, DeploymentWaitModeWorkload} {
			t.Run(name+"/"+string(mode), func(t *testing.T) {
				supersededServer(t, tt.release)
				_, err := WaitForDeploymentWithOptions("dep-1", time.Second, DeploymentWaitOptions{
					Mode: mode, Generation: 1, Image: "app:broken", PollInterval: time.Millisecond,
				})
				if !tt.superseded {
					if err != nil {
						t.Fatalf("error = %v, want nil", err)
					}
					return
				}
				var statusErr *HTTPStatusError
				if !errors.As(err, &statusErr) || statusErr.Code != DeploymentSupersededCode {
					t.Fatalf("error = %v, want %s", err, DeploymentSupersededCode)
				}
				if !strings.Contains(err.Error(), "generation 1 was replaced by generation 2") {
					t.Fatalf("message does not name both generations: %v", err)
				}
			})
		}
	}
}

// A successful public health check cannot say which image answered it.
func TestWaitForDeploymentSupersededAfterHealthCheck(t *testing.T) {
	verified := false
	supersededServer(t, func(int) (int64, string) {
		if verified {
			return 2, "app:fixed"
		}
		return 1, "app:broken"
	})
	_, err := WaitForDeploymentWithOptions("dep-1", time.Second, DeploymentWaitOptions{
		Generation: 1, Image: "app:broken", PollInterval: time.Millisecond,
		VerifyApplication: func() bool { verified = true; return true },
	})
	if err == nil || !strings.Contains(err.Error(), "superseded") {
		t.Fatalf("error = %v, want superseded", err)
	}
}
