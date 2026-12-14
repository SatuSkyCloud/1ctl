package doctor

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"1ctl/internal/api"
)

// stubTargets swaps the resolver and API seams for one test.
func stubTargets(t *testing.T, resolve func(depID, app, cfg string) (string, error), all []api.Deployment) *int {
	t.Helper()
	listed := 0
	origResolve, origGet, origList := resolveDeploymentID, getDeployment, listDeployments
	t.Cleanup(func() { resolveDeploymentID, getDeployment, listDeployments = origResolve, origGet, origList })

	resolveDeploymentID = resolve
	getDeployment = func(id string) (*api.Deployment, error) {
		for i := range all {
			if all[i].DeploymentID.String() == id {
				return &all[i], nil
			}
		}
		return nil, errors.New("not found")
	}
	listDeployments = func() ([]api.Deployment, error) {
		listed++
		return all, nil
	}
	return &listed
}

func TestResolveDoctorTargetsAppSelectsOneDeployment(t *testing.T) {
	want := api.Deployment{DeploymentID: uuid.New()}
	other := api.Deployment{DeploymentID: uuid.New()}
	listed := stubTargets(t, func(depID, app, _ string) (string, error) {
		if depID != "" || app != "my-app" {
			t.Fatalf("resolver got depID=%q app=%q", depID, app)
		}
		return want.DeploymentID.String(), nil
	}, []api.Deployment{other, want})

	got, healthPath, targeted, err := resolveDoctorTargets(doctorInput{App: "my-app", HealthPath: " /ready "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !targeted || len(got) != 1 || got[0].DeploymentID != want.DeploymentID {
		t.Fatalf("want only %s targeted, got targeted=%v %v", want.DeploymentID, targeted, got)
	}
	if healthPath != "/ready" {
		t.Fatalf("explicit health path should apply, got %q", healthPath)
	}
	if *listed != 0 {
		t.Fatalf("--app must not list the namespace, listed %d times", *listed)
	}
}

func TestResolveDoctorTargetsUnknownAppIsAnError(t *testing.T) {
	listed := stubTargets(t, func(_, app, _ string) (string, error) {
		return "", errors.New(`app "` + app + `" not found`)
	}, []api.Deployment{{DeploymentID: uuid.New()}})

	got, _, _, err := resolveDoctorTargets(doctorInput{App: "nope"})
	if err == nil {
		t.Fatalf("want a resolution error, got targets %v", got)
	}
	if *listed != 0 {
		t.Fatalf("an unknown app must not fall back to the namespace, listed %d times", *listed)
	}
}

func TestResolveDoctorTargetsNoTargetListsNamespace(t *testing.T) {
	all := []api.Deployment{{DeploymentID: uuid.New()}, {DeploymentID: uuid.New()}}
	listed := stubTargets(t, func(_, _, _ string) (string, error) {
		t.Fatal("resolver must not run without a target")
		return "", nil
	}, all)

	got, _, targeted, err := resolveDoctorTargets(doctorInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if targeted || len(got) != len(all) || *listed != 1 {
		t.Fatalf("want namespace-wide (%d), got targeted=%v len=%d listed=%d", len(all), targeted, len(got), *listed)
	}
}

func TestResolveDoctorTargetsDeploymentIDSelectsOneDeployment(t *testing.T) {
	want := api.Deployment{DeploymentID: uuid.New()}
	other := api.Deployment{DeploymentID: uuid.New()}
	listed := stubTargets(t, func(depID, app, _ string) (string, error) {
		if depID != want.DeploymentID.String() || app != "" {
			t.Fatalf("resolver got depID=%q app=%q", depID, app)
		}
		return depID, nil
	}, []api.Deployment{other, want})

	got, _, targeted, err := resolveDoctorTargets(doctorInput{DeploymentID: want.DeploymentID.String()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !targeted || len(got) != 1 || got[0].DeploymentID != want.DeploymentID {
		t.Fatalf("want only %s targeted, got targeted=%v %v", want.DeploymentID, targeted, got)
	}
	if *listed != 0 {
		t.Fatalf("--deployment-id must not list the namespace, listed %d times", *listed)
	}
}

func TestResolveDoctorTargetsLoadFailureIsWrapped(t *testing.T) {
	missing := uuid.New().String()
	stubTargets(t, func(string, string, string) (string, error) { return missing, nil }, nil)

	_, _, _, err := resolveDoctorTargets(doctorInput{App: "ghost-deploy"})
	if err == nil || !strings.Contains(err.Error(), "failed to load deployment "+missing) {
		t.Fatalf("want a wrapped load error naming %s, got %v", missing, err)
	}
}
