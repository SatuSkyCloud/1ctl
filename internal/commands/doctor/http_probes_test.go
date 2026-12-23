package doctor

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"1ctl/internal/api"
	"1ctl/internal/deploy"
)

func disagreeingEntry(smokeReady bool) doctorDeploymentReport {
	return doctorDeploymentReport{
		AppLabel: "web", Domain: "web.example.com", Status: "ready",
		DomainStatus: &api.DomainStatusResponse{
			Route:        api.DomainRouteStatus{Attached: true},
			DNS:          api.DNSStatusResponse{Status: api.DNSStatusResolved},
			Reachability: api.DomainReachabilityStatus{Checked: true, Message: "no such host"},
		},
		Smoke: &deploy.PublicURLSmokeResult{Ready: smokeReady, Path: "/ready"},
	}
}

// #159: the platform check failed while the public URL answered.
func TestDoctorExplainsDisagreeingHTTPChecks(t *testing.T) {
	entry := disagreeingEntry(true)
	if issues := deploymentHealthIssues(entry); len(issues) != 0 {
		t.Fatalf("a publicly reachable app must not be an issue: %v", issues)
	}
	notes := deploymentHealthNotes(entry)
	if len(notes) != 1 || !strings.Contains(notes[0], "no such host") || !strings.Contains(notes[0], "DNS") {
		t.Fatalf("notes = %v", notes)
	}
}

func TestDoctorStillReportsHTTPWhenBothChecksFail(t *testing.T) {
	entry := disagreeingEntry(false)
	if !containsSubstring(deploymentHealthIssues(entry), "http") || len(deploymentHealthNotes(entry)) != 0 {
		t.Fatal("a failure seen from both sides must stay an issue")
	}
	entry.Smoke = nil
	if !containsSubstring(deploymentHealthIssues(entry), "http") {
		t.Fatal("without a check from this machine the platform failure must stay an issue")
	}
}

func TestProbeTextNamesOriginTargetAndTime(t *testing.T) {
	at := time.Date(2026, 12, 22, 1, 2, 3, 0, time.UTC)
	probe := newHTTPProbe(probeOriginThisMachine, http.MethodGet, "https://web.example.com/ready", true, 200, "", at)
	if probe.Scheme != "https" || probe.Path != "/ready" {
		t.Fatalf("probe = %+v", probe)
	}
	want := "ok (HTTP 200): GET https://web.example.com/ready, checked 2026-12-22T01:02:03Z"
	if got := probeText(probe); got != want || probeLabel(probe) != "HTTP from this machine" {
		t.Fatalf("got %q", got)
	}
}
