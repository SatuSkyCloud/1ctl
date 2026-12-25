package api

import (
	"fmt"
	"net/http"
	"net/url"
)

const requestIDHeader = "X-Request-ID"

// DeploymentAdoptionRequest supplies the exact live-object preconditions
// required before the backend transfers Deployment field ownership.
type DeploymentAdoptionRequest struct {
	Reason                  string `json:"reason"`
	ExpectedUID             string `json:"expected_uid"`
	ExpectedResourceVersion string `json:"expected_resource_version"`
	ExpectedGeneration      int64  `json:"expected_generation"`
}

// DeploymentAdoptionResult describes the durable reconciliation state after
// a successful ownership transfer.
type DeploymentAdoptionResult struct {
	DeploymentID          string `json:"deployment_id"`
	Namespace             string `json:"namespace"`
	AppLabel              string `json:"app_label"`
	ClusterID             string `json:"cluster_id"`
	LiveUID               string `json:"live_uid"`
	LiveResourceVersion   string `json:"live_resource_version"`
	DesiredGeneration     int64  `json:"desired_generation"`
	ObservedGeneration    int64  `json:"observed_generation"`
	ReconciliationState   string `json:"reconciliation_state"`
	ReconciliationManaged bool   `json:"reconciliation_managed"`
	FieldManager          string `json:"field_manager"`
	Force                 bool   `json:"force"`
	AlreadyManaged        bool   `json:"already_managed"`
	RequestID             string `json:"request_id"`
}

// DeploymentRoutingAdoptionResult describes the live HTTPRoute after its
// field ownership is transferred to the routing reconciler.
type DeploymentRoutingAdoptionResult struct {
	DeploymentID        string `json:"deployment_id"`
	Namespace           string `json:"namespace"`
	Name                string `json:"name"`
	LiveUID             string `json:"live_uid"`
	LiveResourceVersion string `json:"live_resource_version"`
	LiveGeneration      int64  `json:"live_generation"`
	FieldManager        string `json:"field_manager"`
	Force               bool   `json:"force"`
	AlreadyManaged      bool   `json:"already_managed"`
	RequestID           string `json:"request_id"`
}

// AdoptDeployment requests a guarded adoption through the main API. The
// request ID is caller supplied so a retry is traceable and stable.
func AdoptDeployment(deploymentID, requestID string, request DeploymentAdoptionRequest) (*DeploymentAdoptionResult, error) {
	var response struct {
		Error bool                     `json:"error"`
		Data  DeploymentAdoptionResult `json:"data"`
	}
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	path := fmt.Sprintf("/admin/deployments/%s/adopt", url.PathEscape(deploymentID))
	if err := makeMainAPIRequestWithHeaders(http.MethodPost, path, request, &response, headers); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// AdoptDeploymentRouting requests guarded ownership transfer of a
// Deployment's canonical HTTPRoute through the main API.
func AdoptDeploymentRouting(deploymentID, requestID string, request DeploymentAdoptionRequest) (*DeploymentRoutingAdoptionResult, error) {
	var response struct {
		Error bool                            `json:"error"`
		Data  DeploymentRoutingAdoptionResult `json:"data"`
	}
	headers := make(http.Header)
	headers.Set(requestIDHeader, requestID)
	path := fmt.Sprintf("/admin/deployments/%s/routing/adopt", url.PathEscape(deploymentID))
	if err := makeMainAPIRequestWithHeaders(http.MethodPost, path, request, &response, headers); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// MachineStateRetireResult reports what an operator's retire call changed.
type MachineStateRetireResult struct {
	MachineID  string `json:"machine_id"`
	Generation int64  `json:"generation"`
	Retired    int64  `json:"retired"`
}

// RetireMachineStateDeadLetters clears a dead-lettered machine-state event so the
// platform can reconcile that machine generation again.
//
// EnsureReconciliationEvent refuses to queue while a dead-letter exists for the same
// (machine, generation) — "intentionally left for an operator" — and a machine's
// generation never advances on its own, so a single dead-letter is permanent without
// this call (satusky-core_backend#660). Generation is required for the same reason:
// retiring the wrong one clears a different incident than the operator is looking at.
func RetireMachineStateDeadLetters(machineID string, generation int64) (*MachineStateRetireResult, error) {
	var response struct {
		Error bool                     `json:"error"`
		Data  MachineStateRetireResult `json:"data"`
	}
	path := fmt.Sprintf("/admin/machine-state/%s/dead-letters/retire", url.PathEscape(machineID))
	body := struct {
		Generation int64 `json:"generation"`
	}{Generation: generation}
	if err := makeMainAPIRequestWithHeaders(http.MethodPost, path, body, &response, nil); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// PlacementMoveResult is what the API reports after accepting a placement move.
type PlacementMoveResult struct {
	DesiredGeneration int64 `json:"desired_generation"`
	Changed           bool  `json:"changed"`
}

// MoveDeploymentPlacement asks the platform to run a deployment on
// targetMachineID instead of sourceMachineID. The API checks the target,
// reserves it and returns at once; the rolling update runs in the background.
func MoveDeploymentPlacement(deploymentID, sourceMachineID, targetMachineID string) (*PlacementMoveResult, error) {
	return changeDeploymentPlacement(deploymentID, "move", sourceMachineID, targetMachineID)
}

// AddDeploymentMachine lets a deployment also run on machineID.
func AddDeploymentMachine(deploymentID, machineID string) (*PlacementMoveResult, error) {
	return changeDeploymentPlacement(deploymentID, "add", "", machineID)
}

// RemoveDeploymentMachine stops a deployment from using machineID. The API
// refuses to remove the deployment's only machine.
func RemoveDeploymentMachine(deploymentID, machineID string) (*PlacementMoveResult, error) {
	return changeDeploymentPlacement(deploymentID, "remove", machineID, "")
}

func changeDeploymentPlacement(deploymentID, change, sourceMachineID, targetMachineID string) (*PlacementMoveResult, error) {
	var response struct {
		Error bool                `json:"error"`
		Data  PlacementMoveResult `json:"data"`
	}
	path := fmt.Sprintf("/admin/deployments/%s/placement/%s", url.PathEscape(deploymentID), change)
	body := struct {
		SourceMachineID string `json:"source_machine_id,omitempty"`
		TargetMachineID string `json:"target_machine_id,omitempty"`
	}{SourceMachineID: sourceMachineID, TargetMachineID: targetMachineID}
	if err := makeMainAPIRequestWithHeaders(http.MethodPost, path, body, &response, nil); err != nil {
		return nil, err
	}
	return &response.Data, nil
}
