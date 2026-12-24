package api

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type APIToken struct {
	TokenID   uuid.UUID `json:"token_id"`
	UserID    uuid.UUID `json:"user_id"`
	Name      string    `json:"name"`
	Token     string    `json:"token,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type TokenValidate struct {
	Valid            bool      `json:"valid"`
	ExpiresAt        time.Time `json:"expires_at"`
	IsActive         bool      `json:"is_active"`
	TokenID          string    `json:"token_id,omitempty"`
	UserID           string    `json:"user_id,omitempty"`
	Token            string    `json:"token,omitempty"`
	UserEmail        string    `json:"user_email,omitempty"`
	UserConfigKey    string    `json:"user_config_key,omitempty"`
	OrganizationID   string    `json:"organization_id,omitempty"`
	OrganizationName string    `json:"organization_name,omitempty"`
	Namespace        string    `json:"namespace,omitempty"`
	Message          string    `json:"message,omitempty"`
}

// MulticlusterConfig represents multi-cluster deployment configuration
type MulticlusterConfig struct {
	Enabled               bool   `json:"enabled"`
	Mode                  string `json:"mode"`                              // "active-active" or "active-passive"
	TargetClusters        string `json:"target_clusters,omitempty"`         // "all" or comma-separated cluster names
	BackupEnabled         bool   `json:"backup_enabled,omitempty"`          // Enable Velero backups (works for both modes)
	BackupSchedule        string `json:"backup_schedule,omitempty"`         // Cron schedule (e.g., "0 0 * * *")
	BackupRetention       string `json:"backup_retention,omitempty"`        // Duration (e.g., "168h" for 7 days)
	BackupPriorityCluster int    `json:"backup_priority_cluster,omitempty"` // Which priority cluster performs backups (1 = highest priority)
	FailoverEnabled       bool   `json:"failover_enabled,omitempty"`        // Enable automatic failover (active-passive only)
	RestoreOnFailover     bool   `json:"restore_on_failover,omitempty"`     // Restore from backup on failover (active-passive only)
}

// PDBConfig represents PodDisruptionBudget configuration
type PDBConfig struct {
	Enabled      bool   `json:"enabled"`
	Type         string `json:"type"`                    // "auto", "fixed", "percent"
	MinAvailable *int32 `json:"min_available,omitempty"` // For type=fixed
	Percent      *int32 `json:"percent,omitempty"`       // For type=percent
}

// HPAConfig represents HorizontalPodAutoscaler configuration
type HPAConfig struct {
	Enabled                bool   `json:"enabled"`
	MinReplicas            int32  `json:"min_replicas"`
	MaxReplicas            int32  `json:"max_replicas"`
	CPUTarget              *int32 `json:"cpu_target,omitempty"`
	MemoryTarget           *int32 `json:"memory_target,omitempty"`
	ScaleUpStabilization   *int32 `json:"scale_up_stabilization,omitempty"`
	ScaleDownStabilization *int32 `json:"scale_down_stabilization,omitempty"`
	ScaleUpMaxPods         *int32 `json:"scale_up_max_pods,omitempty"`
	ScaleDownMaxPods       *int32 `json:"scale_down_max_pods,omitempty"`
}

// VPAConfig represents VerticalPodAutoscaler configuration
type VPAConfig struct {
	Enabled    bool   `json:"enabled"`
	UpdateMode string `json:"update_mode"`          // "Off", "Initial", "Auto"
	MinCPU     string `json:"min_cpu,omitempty"`    // e.g., "100m"
	MaxCPU     string `json:"max_cpu,omitempty"`    // e.g., "4"
	MinMemory  string `json:"min_memory,omitempty"` // e.g., "128Mi"
	MaxMemory  string `json:"max_memory,omitempty"` // e.g., "8Gi"
}

// WaitFor declares a TCP dependency that must be reachable before the app starts.
// The platform injects an init container that polls HOST:PORT until it responds,
// so the main container never starts — and never crashes — while dependencies are unavailable.
type WaitFor struct {
	Host string `json:"host"`
	Port int32  `json:"port"`
}

// DeploymentStrategyType represents the rollout strategy type
type DeploymentStrategyType string

const (
	StrategyRolling  DeploymentStrategyType = "rolling"
	StrategyRecreate DeploymentStrategyType = "recreate"
)

// RollingUpdateConfig configures rolling update behaviour
type RollingUpdateConfig struct {
	MaxSurge       string `json:"max_surge"`
	MaxUnavailable string `json:"max_unavailable"`
}

// DeploymentStrategyConfig holds the complete strategy configuration
type DeploymentStrategyConfig struct {
	Type    DeploymentStrategyType `json:"type"`
	Rolling *RollingUpdateConfig   `json:"rolling,omitempty"`
}

type Deployment struct {
	DeploymentID         uuid.UUID                 `json:"deployment_id,omitempty"`
	UserID               uuid.UUID                 `json:"user_id"`
	Hostnames            []string                  `json:"hostnames"`
	Type                 string                    `json:"type"`
	Zone                 string                    `json:"zone"`
	Region               string                    `json:"region"`
	SSD                  string                    `json:"ssd"`
	GPU                  string                    `json:"gpu"`
	Namespace            string                    `json:"namespace"`
	Replicas             int32                     `json:"replicas"`
	Image                string                    `json:"image"`
	AppLabel             string                    `json:"app_label"`
	Port                 int32                     `json:"port"`
	CpuRequest           string                    `json:"cpu_request"`
	CPULimit             string                    `json:"cpu_limit,omitempty"`
	MemoryRequest        string                    `json:"memory_request"`
	MemoryLimit          string                    `json:"memory_limit"`
	StorageSize          string                    `json:"storage_size,omitempty"`
	RepoURL              string                    `json:"repo_url,omitempty"`
	BranchName           string                    `json:"branch_name,omitempty"`
	DockerfilePath       string                    `json:"dockerfile_path,omitempty"`
	EnvEnabled           bool                      `json:"env_enabled"`
	SecretEnabled        bool                      `json:"secret_enabled"`
	VolumeEnabled        bool                      `json:"volume_enabled"`
	DesiredGeneration    int64                     `json:"desired_generation"`
	ObservedGeneration   int64                     `json:"observed_generation"`
	Status               string                    `json:"status"`
	Environment          string                    `json:"environment"`
	DeploymentSource     string                    `json:"deployment_source,omitempty"`
	MarketplaceReleaseID string                    `json:"marketplace_release_id,omitempty"`
	Source               string                    `json:"source,omitempty"`
	MarketplaceAppID     string                    `json:"marketplace_app_id,omitempty"`
	MarketplaceAppName   string                    `json:"marketplace_app_name"`
	MulticlusterConfig   *MulticlusterConfig       `json:"multicluster_config,omitempty"`
	PDBConfig            *PDBConfig                `json:"pdb_config,omitempty"`
	RunAsUser            *int64                    `json:"run_as_user,omitempty"`
	HPAConfig            *HPAConfig                `json:"hpa_config,omitempty"`
	VPAConfig            *VPAConfig                `json:"vpa_config,omitempty"`
	StrategyConfig       *DeploymentStrategyConfig `json:"deployment_strategy,omitempty"`
	WaitFor              []WaitFor                 `json:"wait_for,omitempty"`
	TargetArch           string                    `json:"target_arch,omitempty"`
	Domain               string                    `json:"domain,omitempty"`
	CreatedAt            time.Time                 `json:"created_at"`
	UpdatedAt            time.Time                 `json:"updated_at"`
}

// IsMarketplaceManaged reports whether the backend metadata identifies this
// deployment as marketplace-managed. Purging retained resources is only
// valid for these deployments.
func (d Deployment) IsMarketplaceManaged() bool {
	source := d.DeploymentSource
	if source == "" {
		source = d.Source
	}
	switch strings.ToLower(strings.TrimSpace(source)) {
	case "marketplace", "marketplace_app", "managed", "managed_marketplace":
		return true
	case "generic", "custom", "user", "user_deployed":
		return false
	}
	return d.MarketplaceReleaseID != "" || d.MarketplaceAppID != "" || d.MarketplaceAppName != ""
}

type DeploymentDeletionLifecycle struct {
	State        string `json:"state,omitempty"`
	Terminal     bool   `json:"terminal"`
	Retryable    bool   `json:"retryable,omitempty"`
	Code         string `json:"code,omitempty"`
	Message      string `json:"message,omitempty"`
	ErrorCode    string `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// DeploymentDeletionRetainedResource is a renter-safe resource retained by a
// durable deployment deletion operation.
type DeploymentDeletionRetainedResource struct {
	ResourceClass string `json:"resource_class"`
	Kind          string `json:"kind"`
	Resource      string `json:"resource"`
	Namespace     string `json:"namespace,omitempty"`
	Name          string `json:"name"`
}

func (l DeploymentDeletionLifecycle) ErrorText() string {
	message := l.ErrorMessage
	if message == "" {
		message = l.Message
	}
	code := l.ErrorCode
	if code == "" {
		code = l.Code
	}
	if code != "" && message != "" {
		return fmt.Sprintf("%s: %s", code, message)
	}
	if message != "" {
		return message
	}
	return code
}

// DeploymentDeletionOperation is the backend-authoritative async deletion
// contract returned by DELETE /v1/deployments/:id and its status URL.
type DeploymentDeletionOperation struct {
	OperationID       string                               `json:"operation_id,omitempty"`
	DeploymentID      string                               `json:"deployment_id"`
	Namespace         string                               `json:"namespace"`
	AppLabel          string                               `json:"app_label"`
	Operation         string                               `json:"operation"`
	Status            string                               `json:"status"`
	State             string                               `json:"state,omitempty"`
	Terminal          bool                                 `json:"terminal"`
	AcceptedAt        time.Time                            `json:"accepted_at,omitempty" tstype:",required"`
	StatusURL         string                               `json:"status_url,omitempty"`
	PollAfterMs       int                                  `json:"poll_after_ms,omitempty"`
	PurgeRetained     bool                                 `json:"purge_retained"`
	CleanupScope      []string                             `json:"cleanup_scope,omitempty"`
	RetainedResources []DeploymentDeletionRetainedResource `json:"retained_resources,omitempty"`
	RemediationCode   string                               `json:"remediation_code,omitempty"`
	RemediationDetail string                               `json:"remediation_detail,omitempty"`
	Lifecycle         DeploymentDeletionLifecycle          `json:"lifecycle"`
}

// DeploymentDeletionFailureError reports a terminal durable deletion outcome
// that did not complete successfully. Operation carries the backend-provided
// status and safe remediation for callers that need structured reporting.
type DeploymentDeletionFailureError struct {
	Operation *DeploymentDeletionOperation
}

func (e *DeploymentDeletionFailureError) Error() string {
	if e == nil || e.Operation == nil {
		return "deployment deletion failed"
	}
	status := e.Operation.State
	if status == "" {
		status = e.Operation.Status
	}
	if e.Operation.RemediationCode != "" && e.Operation.RemediationDetail != "" {
		return fmt.Sprintf("deployment deletion %s: %s: %s", status, e.Operation.RemediationCode, e.Operation.RemediationDetail)
	}
	if e.Operation.RemediationDetail != "" {
		return fmt.Sprintf("deployment deletion %s: %s", status, e.Operation.RemediationDetail)
	}
	return fmt.Sprintf("deployment deletion %s", status)
}

func (o DeploymentDeletionOperation) IsTerminal() bool {
	return o.Terminal || o.Lifecycle.Terminal
}

func (o DeploymentDeletionOperation) IsSuccessful() bool {
	if !o.IsTerminal() {
		return false
	}
	if o.State != "" {
		return o.State == "deleted" || o.State == "completed"
	}
	if o.Status != "" {
		return o.Status == "deleted" || o.Status == "completed"
	}
	return o.Lifecycle.State == "deleted" || o.Lifecycle.State == "completed"
}

type CreateDeploymentResponse struct {
	DeploymentID uuid.UUID `json:"deployment_id"`
	IngressID    uuid.UUID `json:"ingress_id,omitempty"`
	AppLabel     string    `json:"app_label"`
	Domain       string    `json:"domain"`
	// Intent is populated only for the atomic desired-state workflow. It is
	// intentionally not serialized as part of legacy API responses.
	Intent *DeploymentIntentAccepted `json:"-"`
	// Image is the image reference submitted with Intent.
	Image string `json:"-"`
}

// DeploymentVersion represents a single release in the deployment version history.
type DeploymentVersion struct {
	VersionID     string    `json:"version_id"`
	DeploymentID  string    `json:"deployment_id"`
	VersionNumber int       `json:"version_number"`
	Image         string    `json:"image"`
	CPU           string    `json:"cpu"`
	Memory        string    `json:"memory"`
	Replicas      int       `json:"replicas"`
	DeployedAt    time.Time `json:"deployed_at"`
	Status        string    `json:"status"`
}

type Secret struct {
	SecretID     uuid.UUID      `json:"secret_id"`
	DeploymentID uuid.UUID      `json:"deployment_id"`
	Namespace    string         `json:"namespace"`
	KeyValues    []KeyValuePair `json:"key_values,omitempty"`
	Keys         []string       `json:"keys,omitempty"`
	KeyCount     int            `json:"key_count,omitempty"`
	AppLabel     string         `json:"app_label"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

type KeyValuePair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Ingress struct {
	IngressID    uuid.UUID     `json:"ingress_id"`
	DeploymentID uuid.UUID     `json:"deployment_id"`
	Namespace    string        `json:"namespace"`
	ServiceID    uuid.UUID     `json:"service_id"`
	AppLabel     string        `json:"app_label"`
	Port         int32         `json:"port"`
	DomainName   string        `json:"domain_name"`
	DnsConfig    DnsConfigType `json:"dns_config"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

type IngressAlias struct {
	AliasID    uuid.UUID     `json:"alias_id"`
	IngressID  uuid.UUID     `json:"ingress_id"`
	DomainName string        `json:"domain_name"`
	DnsConfig  DnsConfigType `json:"dns_config"`
	DomainID   *uuid.UUID    `json:"domain_id,omitempty"`
	IsRedirect bool          `json:"is_redirect"`
	RedirectTo string        `json:"redirect_to,omitempty"`
	CreatedAt  time.Time     `json:"created_at"`
	UpdatedAt  time.Time     `json:"updated_at"`
}

type AttachDomainRequest struct {
	OrgID           uuid.UUID `json:"org_id"`
	DomainName      string    `json:"domain_name"`
	WithWWWRedirect bool      `json:"with_www_redirect"`
}

type DetachDomainRequest struct {
	OrgID      uuid.UUID `json:"org_id"`
	DomainName string    `json:"domain_name"`
}

type DNSStatus string

const (
	DNSStatusResolved      DNSStatus = "resolved"
	DNSStatusPropagating   DNSStatus = "propagating"
	DNSStatusNotConfigured DNSStatus = "not_configured"
)

// DNSConditionStatus is the backend's authoritative assessment of the
// default hostname's DNS record.
type DNSConditionStatus string

const (
	DNSConditionStatusPending     DNSConditionStatus = "pending"
	DNSConditionStatusNXDomain    DNSConditionStatus = "nxdomain"
	DNSConditionStatusWrongTarget DNSConditionStatus = "wrong_target"
	DNSConditionStatusVerified    DNSConditionStatus = "verified"
	DNSConditionStatusError       DNSConditionStatus = "error"
)

// DNSCondition adds a typed DNS assessment without changing the legacy DNS
// status contract. A nil condition indicates a backend version that does not
// provide the assessment.
type DNSCondition struct {
	Status     DNSConditionStatus `json:"status"`
	Code       string             `json:"code,omitempty"`
	ObservedAt *time.Time         `json:"observed_at,omitempty"`
	CheckedAt  *time.Time         `json:"checked_at,omitempty"`
}

type DNSStatusResponse struct {
	Status      DNSStatus     `json:"status"`
	Domain      string        `json:"domain"`
	ExpectedIP  string        `json:"expected_ip,omitempty"`
	ResolvedIPs []string      `json:"resolved_ips,omitempty"`
	Message     string        `json:"message,omitempty"`
	Condition   *DNSCondition `json:"condition,omitempty"`
}

type TLSStatus string

const (
	TLSStatusProvisioning  TLSStatus = "provisioning"
	TLSStatusActive        TLSStatus = "active"
	TLSStatusExpiringSoon  TLSStatus = "expiring_soon"
	TLSStatusError         TLSStatus = "error"
	TLSStatusNotApplicable TLSStatus = "not_applicable"
)

type TLSStatusResponse struct {
	Status    TLSStatus  `json:"status"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Message   string     `json:"message,omitempty"`
}

type DomainRouteStatus struct {
	Attached     bool     `json:"attached"`
	ResourceKind string   `json:"resource_kind,omitempty"`
	ResourceName string   `json:"resource_name,omitempty"`
	Namespace    string   `json:"namespace,omitempty"`
	Hostnames    []string `json:"hostnames,omitempty"`
	Message      string   `json:"message,omitempty"`
}

type DomainReachabilityStatus struct {
	Checked    bool   `json:"checked"`
	Reachable  bool   `json:"reachable"`
	StatusCode int    `json:"status_code,omitempty"`
	URL        string `json:"url,omitempty"`
	Message    string `json:"message,omitempty"`
}

type DomainStatusResponse struct {
	IngressID    uuid.UUID                `json:"ingress_id"`
	DeploymentID uuid.UUID                `json:"deployment_id"`
	AppLabel     string                   `json:"app_label"`
	Namespace    string                   `json:"namespace"`
	DomainName   string                   `json:"domain_name"`
	DnsConfig    DnsConfigType            `json:"dns_config"`
	Attached     bool                     `json:"attached"`
	Route        DomainRouteStatus        `json:"route"`
	DNS          DNSStatusResponse        `json:"dns"`
	TLS          TLSStatusResponse        `json:"tls"`
	Reachability DomainReachabilityStatus `json:"reachability"`
	// Edge is the anycast edge publication state. Older backends omit it.
	Edge *DomainEdgeStatus `json:"edge,omitempty"`
}

// DomainEdgeStatus reports whether the anycast edge serves the hostname.
// Status is one of disabled, not_requested, pending, published, failed,
// not_eligible or unpublished.
type DomainEdgeStatus struct {
	Status            string     `json:"status"`
	Message           string     `json:"message,omitempty"`
	PublicationStatus string     `json:"publication_status,omitempty"`
	AutoPublished     bool       `json:"auto_published"`
	UpdatedAt         *time.Time `json:"updated_at,omitempty"`
}

type Dependency struct {
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	Service *Service `json:"service,omitempty"`
	Volume  *Volume  `json:"volume,omitempty"`
}

type Volume struct {
	VolumeID        uuid.UUID `json:"volume_id"`
	DeploymentID    uuid.UUID `json:"deployment_id"`
	VolumeName      string    `json:"volume_name"`
	StorageClass    string    `json:"storage_class"`
	StorageSize     string    `json:"storage_size"`
	ClaimName       string    `json:"claim_name"`
	MountPath       string    `json:"mount_path"`
	Namespace       string    `json:"namespace"`
	DesiredAttached bool      `json:"desired_attached"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type VolumePVCStatus struct {
	Name           string     `json:"name"`
	Namespace      string     `json:"namespace"`
	Exists         bool       `json:"exists"`
	Phase          string     `json:"phase,omitempty"`
	StorageClass   string     `json:"storage_class,omitempty"`
	Capacity       string     `json:"capacity,omitempty"`
	Message        string     `json:"message,omitempty"`
	LastObservedAt *time.Time `json:"last_observed_at,omitempty"`
}

type VolumeMountStatus struct {
	Attached       bool       `json:"attached"`
	Mounted        bool       `json:"mounted"`
	Path           string     `json:"path,omitempty"`
	Message        string     `json:"message,omitempty"`
	RunAsUser      *int64     `json:"run_as_user,omitempty"`
	VolumeGroup    *int64     `json:"volume_group,omitempty"`
	Writable       string     `json:"writable,omitempty"`
	LastObservedAt *time.Time `json:"last_observed_at,omitempty"`
}

type VolumeLifecycleStatus struct {
	Volume        Volume            `json:"volume"`
	PVC           VolumePVCStatus   `json:"pvc"`
	Mount         VolumeMountStatus `json:"mount"`
	DestroyPolicy string            `json:"destroy_policy"`
}

type VolumeDestroyResult struct {
	VolumeID      uuid.UUID `json:"volume_id"`
	VolumeName    string    `json:"volume_name"`
	ClaimName     string    `json:"claim_name"`
	Namespace     string    `json:"namespace"`
	Status        string    `json:"status"`
	DestroyPolicy string    `json:"destroy_policy"`
	Message       string    `json:"message,omitempty"`
}

type DeletionResult struct {
	DeletedDeployments []string              `json:"deleted_deployments"`
	Namespace          string                `json:"namespace"`
	AppLabel           string                `json:"app_label"`
	IsCNPGDeployment   bool                  `json:"is_cnpg_deployment"`
	Volumes            []VolumeDestroyResult `json:"volumes,omitempty"`
}

type Service struct {
	ServiceID    uuid.UUID `json:"service_id"`
	DeploymentID uuid.UUID `json:"deployment_id"`
	Namespace    string    `json:"namespace"`
	ServiceName  string    `json:"service_name"`
	Port         int32     `json:"port"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Environment struct {
	EnvironmentID uuid.UUID      `json:"environment_id"`
	DeploymentID  uuid.UUID      `json:"deployment_id"`
	Namespace     string         `json:"namespace"`
	AppLabel      string         `json:"app_label"`
	KeyValues     []KeyValuePair `json:"key_values"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type Organization struct {
	OrganizationID   uuid.UUID `json:"organization_id"`
	OrganizationName string    `json:"organization_name"`
	Namespace        string    `json:"namespace,omitempty"`
	Description      string    `json:"description,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type User struct {
	UserID          uuid.UUID `json:"user_id"`
	Email           string    `json:"email"`
	UserName        string    `json:"user_name"`
	OrganizationIDs []string  `json:"organization_ids"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type UserProfile struct {
	UserID       string    `json:"user_id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Organization string    `json:"organization"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

type DnsConfigType string

const (
	DnsConfigDefault DnsConfigType = "default"
	DnsConfigCustom  DnsConfigType = "custom"
)

type APIError struct {
	Message     string      `json:"message"`
	Code        string      `json:"code"`
	Details     interface{} `json:"details"`
	Retryable   *bool       `json:"retryable,omitempty"`
	Remediation []string    `json:"remediation,omitempty"`
	RequestID   string      `json:"request_id,omitempty"`
}

// HTTPStatusError preserves the HTTP status and retry hint for callers that
// need contract-specific handling of an API response.
type HTTPStatusError struct {
	StatusCode  int
	Message     string
	RetryAfter  time.Duration
	Code        string
	Details     interface{}
	Retryable   *bool
	Remediation []string
	RequestID   string
}

func (e *HTTPStatusError) Error() string { return e.Message }

// HTTPStatusCode, RetryAfterDuration, and the remaining accessors let the CLI
// renderer retain structured API diagnostics without importing this package.
func (e *HTTPStatusError) HTTPStatusCode() int               { return e.StatusCode }
func (e *HTTPStatusError) RetryAfterDuration() time.Duration { return e.RetryAfter }
func (e *HTTPStatusError) ErrorCode() string                 { return e.Code }
func (e *HTTPStatusError) ErrorDetails() interface{}         { return e.Details }
func (e *HTTPStatusError) ErrorRetryable() *bool             { return e.Retryable }
func (e *HTTPStatusError) ErrorRemediation() []string        { return e.Remediation }
func (e *HTTPStatusError) ErrorRequestID() string            { return e.RequestID }

func (e *APIError) Error() string {
	return fmt.Sprintf("(%s): %s", e.Code, e.Message)
}

const (
	StatusPending     = "pending"
	StatusCreating    = "creating"
	StatusRunning     = "running"
	StatusFailed      = "failed"
	StatusCompleted   = "completed"
	StatusNotReady    = "NotReady"
	StatusRunningK8s  = "Running"
	StatusFailedK8s   = "Failed"
	StatusProgressing = "Progressing"
	StatusUnknown     = "Unknown"
)

type DeploymentStatus struct {
	Status        string               `json:"status"`
	Message       string               `json:"message,omitempty"`
	Progress      int                  `json:"progress"`
	ReplicaStatus string               `json:"replica_status,omitempty"`
	Readiness     *DeploymentReadiness `json:"readiness,omitempty"`
}

// DeploymentReadiness is the authoritative, additive live readiness contract.
// A nil value means an older backend did not provide readiness conditions.
type DeploymentReadiness struct {
	Reconciliation     DeploymentReconciliationReadiness `json:"reconciliation"`
	Workload           DeploymentWorkloadReadiness       `json:"workload"`
	Application        DeploymentConditionReadiness      `json:"application"`
	Route              DeploymentConditionReadiness      `json:"route"`
	DNS                DeploymentConditionReadiness      `json:"dns"`
	PublicReachability DeploymentConditionReadiness      `json:"public_reachability"`
}

type DeploymentReconciliationReadiness struct {
	State              string `json:"state"`
	Generation         int64  `json:"generation"`
	ObservedGeneration int64  `json:"observed_generation"`
}

type DeploymentWorkloadReadiness struct {
	State string `json:"state"`
	// Code and Remediation explain a failing workload when the server knows why,
	// for example a container that can never start.
	Code              string `json:"code,omitempty"`
	Remediation       string `json:"remediation,omitempty"`
	DesiredReplicas   int32  `json:"desired_replicas"`
	ReadyReplicas     int32  `json:"ready_replicas"`
	AvailableReplicas int32  `json:"available_replicas"`
	UpdatedReplicas   int32  `json:"updated_replicas"`
}

type DeploymentConditionReadiness struct {
	Basis       string `json:"basis"`
	State       string `json:"state"`
	Code        string `json:"code,omitempty"`
	Remediation string `json:"remediation,omitempty"`
}

// DeploymentWaitMode selects the explicitly requested readiness threshold.
type DeploymentWaitMode string

const (
	DeploymentWaitModeApplication DeploymentWaitMode = "application"
	DeploymentWaitModeWorkload    DeploymentWaitMode = "workload"
)

// deploymentReadinessEvaluation centralizes wait semantics so polling does not
// depend on backend status strings.
type deploymentReadinessEvaluation struct {
	Ready         bool
	TerminalError error
	Reason        string
}

func (s DeploymentStatus) readinessEvaluation(mode DeploymentWaitMode) deploymentReadinessEvaluation {
	if s.Readiness == nil {
		return deploymentReadinessEvaluation{Reason: "backend did not provide readiness conditions"}
	}

	r := s.Readiness
	if r.Reconciliation.State == "failing" {
		return deploymentReadinessFailure("deployment reconciliation is failing")
	}
	if r.Workload.State == "failing" {
		if r.Workload.Remediation != "" {
			return deploymentReadinessFailure("deployment workload is failing: " + r.Workload.Remediation)
		}
		return deploymentReadinessFailure("deployment workload is failing")
	}
	if r.Application.State == "failing" {
		return deploymentReadinessFailure("application readiness is failing")
	}

	if mode == DeploymentWaitModeWorkload {
		if r.Reconciliation.State == "current" && r.Workload.State == "available" {
			return deploymentReadinessEvaluation{Ready: true}
		}
		return deploymentReadinessEvaluation{Reason: "waiting for current reconciliation and available workload"}
	}
	if r.Reconciliation.State != "current" || r.Workload.State != "available" {
		return deploymentReadinessEvaluation{Reason: "waiting for current reconciliation and available workload"}
	}

	switch r.Application.State {
	case "verified":
		return deploymentReadinessEvaluation{Ready: true}
	case "unconfigured":
		return deploymentReadinessEvaluation{
			TerminalError: newReadinessStatusError("READINESS_UNVERIFIED", "application readiness is unconfigured; configure a readiness probe or verify a public health endpoint"),
			Reason:        "application readiness is unconfigured",
		}
	default:
		return deploymentReadinessEvaluation{Reason: "waiting for verified application readiness"}
	}
}

func deploymentReadinessFailure(message string) deploymentReadinessEvaluation {
	return deploymentReadinessEvaluation{
		TerminalError: newReadinessStatusError("READINESS_FAILED", message),
		Reason:        message,
	}
}

func newReadinessStatusError(code, message string) *HTTPStatusError {
	return &HTTPStatusError{
		Code:        code,
		Message:     message,
		Remediation: []string{"inspect deployment status and application logs", "correct the reported readiness condition before retrying"},
	}
}

func (s DeploymentStatus) WorkloadStatus() string {
	if s.ReplicaStatus != "" {
		return s.ReplicaStatus
	}
	return s.Status
}

func (s DeploymentStatus) ApplicationReadinessText() string {
	if s.Readiness == nil {
		return "unknown (backend did not provide readiness conditions)"
	}
	state := s.Readiness.Application.State
	if state == "" {
		state = "unknown"
	}
	basis := s.Readiness.Application.Basis
	if basis == "" {
		basis = "not provided"
	}
	return fmt.Sprintf("%s (%s)", state, basis)
}

// RouteReadinessText returns live route evidence without inferring route
// success from a missing condition supplied by an older backend.
func (s DeploymentStatus) RouteReadinessText() (string, bool) {
	if s.Readiness == nil {
		return "", false
	}
	route := s.Readiness.Route
	if route.Basis == "" && route.State == "" && route.Code == "" && route.Remediation == "" {
		return "", false
	}
	state := route.State
	if state == "" {
		state = "unknown"
	}
	basis := route.Basis
	if basis == "" {
		basis = "not observed"
	}
	parts := []string{fmt.Sprintf("%s (%s)", state, basis)}
	if route.Code != "" {
		parts = append(parts, route.Code)
	}
	if route.Remediation != "" {
		parts = append(parts, "remediation: "+route.Remediation)
	}
	return strings.Join(parts, "; "), true
}

type Machine struct {
	ID                  int64      `db:"id" json:"id"`
	MachineID           string     `db:"machine_id" json:"machine_id" validate:"required"`
	MachineName         string     `db:"machine_name" json:"machine_name" validate:"required"`
	MachineTypes        []string   `db:"machine_types" json:"machine_types" validate:"required"`
	OwnerID             uuid.UUID  `db:"owner_id" json:"owner_id" validate:"required,uuid"`
	IsVerified          bool       `db:"is_verified" json:"is_verified" validate:"required"`
	MachineRegion       string     `db:"machine_region" json:"machine_region" validate:"required"`
	MachineZone         string     `db:"machine_zone" json:"machine_zone" validate:"required"`
	IpAddr              string     `db:"ip_addr" json:"ip_addr" validate:"required"`
	TalosVersion        string     `db:"talos_version" json:"talos_version" validate:"required"`
	TalosReady          bool       `json:"talos_ready"`
	KubernetesVersion   string     `db:"kubernetes_version" json:"kubernetes_version" validate:"required"`
	CPUCores            int        `db:"cpu_cores" json:"cpu_cores" validate:"required"`
	MemoryGB            int        `db:"memory_gb" json:"memory_gb" validate:"required"`
	StorageGB           int        `db:"storage_gb" json:"storage_gb" validate:"required"`
	GPUCount            int        `db:"gpu_count" json:"gpu_count" validate:"required"`
	GPUType             string     `db:"gpu_type" json:"gpu_type" validate:"required"`
	BandwidthGbps       int        `db:"bandwidth_gbps" json:"bandwidth_gbps" validate:"required"`
	Brand               string     `db:"brand" json:"brand" validate:"required"`
	Model               string     `db:"model" json:"model" validate:"required"`
	Manufacturer        string     `db:"manufacturer" json:"manufacturer" validate:"required"`
	FormFactor          string     `db:"form_factor" json:"form_factor" validate:"required"`
	Monetized           bool       `db:"monetized" json:"monetized" validate:"required"`
	Status              string     `db:"status" json:"status"`
	LastHealthCheck     *time.Time `db:"last_health_check" json:"last_health_check" tstype:"string | null,required"`
	Recommended         bool       `db:"recommended" json:"recommended"`
	ResourceScore       *float64   `db:"resource_score" json:"resource_score" tstype:"number | null,required"`
	CPUUsagePercent     *float64   `db:"cpu_usage_percent" json:"cpu_usage_percent" tstype:"number | null,required"`
	MemoryUsagePercent  *float64   `db:"memory_usage_percent" json:"memory_usage_percent" tstype:"number | null,required"`
	StorageUsagePercent *float64   `db:"storage_usage_percent" json:"storage_usage_percent" tstype:"number | null,required"`
	NetworkUsageGbps    *float64   `db:"network_usage_gbps" json:"network_usage_gbps" tstype:"number | null,required"`
	NetworkMetricsType  string     `db:"network_metrics_type" json:"network_metrics_type"`
	ConnectionMode      *string    `db:"connection_mode" json:"connection_mode,omitempty"`
	VMState             *string    `db:"vm_state" json:"vm_state,omitempty"`
	UptimePercent       *float64   `db:"uptime_percent" json:"uptime_percent" tstype:"number | null,required"`
	ResponseTimeMs      *int       `db:"response_time_ms" json:"response_time_ms" tstype:"number | null,required"`
	NodeType            string     `db:"node_type" json:"node_type"`
	HasGPU              bool       `db:"has_gpu" json:"has_gpu"`
	HasHDD              bool       `db:"has_hdd" json:"has_hdd"`
	HasNVME             bool       `db:"has_nvme" json:"has_nvme"`
	PricingTier         string     `db:"pricing_tier" json:"pricing_tier"`
	HourlyCost          float64    `db:"hourly_cost" json:"hourly_cost"`
	CreatedAt           time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt           time.Time  `db:"updated_at" json:"updated_at"`
	CPUArch             string     `json:"cpu_arch"`
	OrganizationID      string     `json:"organization_id,omitempty"`
}

type MachineIDs struct {
	MachineIDs []string `json:"machine_ids" validate:"required"`
}

// Mac agent command type constants
const (
	CmdStart         = "CMD_START"
	CmdStop          = "CMD_STOP"
	CmdForceStop     = "CMD_FORCE_STOP"
	CmdReboot        = "CMD_REBOOT"
	CmdResize        = "CMD_RESIZE"
	CmdApplyConfig   = "CMD_APPLY_TALOS_CONFIG"
	CmdStreamConsole = "CMD_STREAM_CONSOLE"
)

// Domain management types

// Domain represents a domain registered in the system
type Domain struct {
	DomainID  string    `json:"domain_id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	TTL       int       `json:"ttl"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DNSRecord represents a DNS record for a domain
type DNSRecord struct {
	RecordID  string    `json:"record_id"`
	DomainID  string    `json:"domain_id"`
	Type      string    `json:"type"`
	Name      string    `json:"name"`
	Data      string    `json:"data"`
	Priority  *int      `json:"priority,omitempty"`
	Port      *int      `json:"port,omitempty"`
	Weight    *int      `json:"weight,omitempty"`
	TTL       int       `json:"ttl"`
	Flags     *int      `json:"flags,omitempty"`
	Tag       *string   `json:"tag,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DomainPrice represents pricing information for a domain
type DomainPrice struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// DomainAvailabilityResult is the result of a domain availability check
type DomainAvailabilityResult struct {
	Domain       string       `json:"domain"`
	Available    bool         `json:"available"`
	Status       string       `json:"status"`
	Reason       string       `json:"reason,omitempty"`
	IsPremium    bool         `json:"is_premium,omitempty"`
	Price        *DomainPrice `json:"price,omitempty"`
	PremiumPrice float64      `json:"premium_price,omitempty"`
}

// DomainSearchResult is a single domain search result
type DomainSearchResult struct {
	Domain    string  `json:"domain"`
	Extension string  `json:"extension"`
	Available bool    `json:"available"`
	Status    string  `json:"status"`
	Price     float64 `json:"price"`
	Currency  string  `json:"currency"`
	IsPremium bool    `json:"is_premium"`
	Period    int     `json:"period"`
}

// NameserverStatus is the result of a nameserver verification
type NameserverStatus struct {
	Verified            bool     `json:"verified"`
	CurrentNameservers  []string `json:"current_nameservers"`
	ExpectedNameservers []string `json:"expected_nameservers"`
	Message             string   `json:"message"`
}

// DomainContactInfo contains contact information for domain registration
type DomainContactInfo struct {
	FirstName        string `json:"first_name"`
	LastName         string `json:"last_name"`
	Email            string `json:"email"`
	PhoneCountryCode string `json:"phone_country_code"`
	PhoneNumber      string `json:"phone_number"`
	Street           string `json:"street"`
	StreetNumber     string `json:"street_number"`
	PostalCode       string `json:"postal_code"`
	City             string `json:"city"`
	State            string `json:"state,omitempty"`
	Country          string `json:"country"`
	CompanyName      string `json:"company_name,omitempty"`
}

// DomainCreateRequest is the request for creating a new domain
type DomainCreateRequest struct {
	Name      string `json:"name"`
	IPAddress string `json:"ip_address,omitempty"`
}

// DomainCheckRequest is the request for checking domain availability
type DomainCheckRequest struct {
	Domains   []string `json:"domains"`
	WithPrice bool     `json:"with_price"`
}

// DomainSearchRequest is the request for searching domain availability
type DomainSearchRequest struct {
	DomainName string   `json:"domain_name"`
	Extensions []string `json:"extensions,omitempty"`
	Period     int      `json:"period,omitempty"`
}

// DomainPurchaseRequest is the request for purchasing a domain
type DomainPurchaseRequest struct {
	Domain  string             `json:"domain"`
	Period  int                `json:"period,omitempty"`
	Contact *DomainContactInfo `json:"contact" tstype:"DomainContactInfo | null,required"`
}

// DomainPurchaseIntentResponse is returned when a domain purchase intent is created
type DomainPurchaseIntentResponse struct {
	SessionID   string  `json:"session_id"`
	RedirectURL string  `json:"redirect_url"`
	Domain      string  `json:"domain"`
	Price       float64 `json:"price"`
	Currency    string  `json:"currency"`
	IntentID    string  `json:"intent_id"`
}

// DomainPurchaseIntentStatus is the status of a domain purchase intent
type DomainPurchaseIntentStatus struct {
	IntentID string `json:"intent_id"`
	Domain   string `json:"domain"`
	Status   string `json:"status"`
}

// DNSRecordCreateRequest is the request for creating a new DNS record
type DNSRecordCreateRequest struct {
	Type     string  `json:"type"`
	Name     string  `json:"name"`
	Data     string  `json:"data"`
	Priority *int    `json:"priority,omitempty"`
	Port     *int    `json:"port,omitempty"`
	Weight   *int    `json:"weight,omitempty"`
	TTL      *int    `json:"ttl,omitempty"`
	Flags    *int    `json:"flags,omitempty"`
	Tag      *string `json:"tag,omitempty"`
}

// DNSRecordUpdateRequest is the request for updating a DNS record
type DNSRecordUpdateRequest struct {
	Type     *string `json:"type,omitempty"`
	Name     *string `json:"name,omitempty"`
	Data     *string `json:"data,omitempty"`
	Priority *int    `json:"priority,omitempty"`
	Port     *int    `json:"port,omitempty"`
	Weight   *int    `json:"weight,omitempty"`
	TTL      *int    `json:"ttl,omitempty"`
	Flags    *int    `json:"flags,omitempty"`
	Tag      *string `json:"tag,omitempty"`
}

// ============================================================
// Machine Usage (user-facing)
// ============================================================

// MachineUsageRecord represents a raw machine usage record from the usage tracking API
type MachineUsageRecord struct {
	UsageID        string  `json:"usage_id"`
	DeploymentID   string  `json:"deployment_id"`
	MachineID      string  `json:"machine_id"`
	UserID         string  `json:"user_id"`
	OrganizationID string  `json:"organization_id"`
	StartTime      string  `json:"start_time"`
	EndTime        *string `json:"end_time,omitempty"`
	HourlyRate     float64 `json:"hourly_rate"`
	Status         string  `json:"status"`
	IsBilled       bool    `json:"is_billed"`
	LastBilledAt   *string `json:"last_billed_at,omitempty"`
	MachineRefID   int64   `json:"machine_ref_id,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

// UsageCostResponse is the response from GET /machine-usage/:usageId/cost
type UsageCostResponse struct {
	UsageID string  `json:"usage_id"`
	Cost    float64 `json:"cost"`
}

// ============================================================
// Pricing Configuration
// ============================================================

// PricingConfig represents a pricing configuration entry
type PricingConfig struct {
	ConfigID          string  `json:"config_id"`
	Region            string  `json:"region"`
	MachineType       string  `json:"machine_type"`
	SLATier           string  `json:"sla_tier"`
	BaseHourlyRate    float64 `json:"base_hourly_rate"`
	CPUCoreRate       float64 `json:"cpu_core_rate"`
	MemoryGBRate      float64 `json:"memory_gb_rate"`
	StorageGBRate     float64 `json:"storage_gb_rate"`
	GPURate           float64 `json:"gpu_rate"`
	BandwidthGBPSRate float64 `json:"bandwidth_gbps_rate"`
	CreatedAt         string  `json:"created_at"`
	UpdatedAt         string  `json:"updated_at"`
}

// CostCalculationRequest is the request body for POST /pricing/calculate/:machine_ref_id/:machine_id
type CostCalculationRequest struct {
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

// CostBreakdown contains per-component cost details
type CostBreakdown struct {
	BaseCost      float64 `json:"base_cost"`
	CPUCost       float64 `json:"cpu_cost"`
	MemoryCost    float64 `json:"memory_cost"`
	StorageCost   float64 `json:"storage_cost"`
	GPUCost       float64 `json:"gpu_cost"`
	BandwidthCost float64 `json:"bandwidth_cost"`
}

// CostCalculationResponse is the response from POST /pricing/calculate
type CostCalculationResponse struct {
	MachineID    string        `json:"machine_id"`
	MachineRefID int64         `json:"machine_ref_id"`
	StartTime    string        `json:"start_time"`
	EndTime      string        `json:"end_time"`
	TotalCost    float64       `json:"total_cost"`
	Breakdown    CostBreakdown `json:"breakdown"`
}

// ============================================================
// Billing Settings
// ============================================================

// AutoTopupSettings represents the auto-topup configuration for an organization
type AutoTopupSettings struct {
	SettingsID         string  `json:"settings_id"`
	OrganizationID     string  `json:"organization_id"`
	Enabled            bool    `json:"enabled"`
	ThresholdAmount    float64 `json:"threshold_amount"`
	TopupAmount        float64 `json:"topup_amount"`
	HasPaymentMethod   bool    `json:"has_payment_method"`
	PaymentMethodLast4 string  `json:"payment_method_last4,omitempty"`
	PaymentMethodBrand string  `json:"payment_method_brand,omitempty"`
	LastTopupAt        *string `json:"last_topup_at,omitempty"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}

// AutoTopupSettingsRequest is the request to update auto-topup settings
type AutoTopupSettingsRequest struct {
	Enabled         bool    `json:"enabled"`
	ThresholdAmount float64 `json:"threshold_amount"`
	TopupAmount     float64 `json:"topup_amount"`
}

// NotificationPreferences represents the billing notification preferences
type NotificationPreferences struct {
	ID                         string   `json:"id"`
	OrganizationID             string   `json:"organization_id"`
	EmailEnabled               bool     `json:"email_enabled"`
	InAppEnabled               bool     `json:"in_app_enabled"`
	WebhookEnabled             bool     `json:"webhook_enabled"`
	WebhookURL                 string   `json:"webhook_url,omitempty"`
	EnabledTypes               []string `json:"enabled_types"`
	QuietHoursEnabled          bool     `json:"quiet_hours_enabled"`
	QuietHoursTimezone         string   `json:"quiet_hours_timezone,omitempty"`
	DigestEnabled              bool     `json:"digest_enabled"`
	DigestFrequency            string   `json:"digest_frequency,omitempty"`
	LowBalanceThresholdPercent int      `json:"low_balance_threshold_percent"`
	LowBalanceThresholdAmount  float64  `json:"low_balance_threshold_amount"`
	AlertCooldownHours         int      `json:"alert_cooldown_hours"`
}

// NotificationPreferencesRequest is the request to update notification preferences
type NotificationPreferencesRequest struct {
	EmailEnabled               bool     `json:"email_enabled"`
	InAppEnabled               bool     `json:"in_app_enabled"`
	WebhookEnabled             bool     `json:"webhook_enabled"`
	WebhookURL                 string   `json:"webhook_url,omitempty"`
	EnabledTypes               []string `json:"enabled_types,omitempty"`
	QuietHoursEnabled          bool     `json:"quiet_hours_enabled"`
	QuietHoursStart            string   `json:"quiet_hours_start,omitempty"`
	QuietHoursEnd              string   `json:"quiet_hours_end,omitempty"`
	QuietHoursTimezone         string   `json:"quiet_hours_timezone,omitempty"`
	DigestEnabled              bool     `json:"digest_enabled"`
	DigestFrequency            string   `json:"digest_frequency,omitempty"`
	LowBalanceThresholdPercent int      `json:"low_balance_threshold_percent"`
	LowBalanceThresholdAmount  float64  `json:"low_balance_threshold_amount"`
	AlertCooldownHours         int      `json:"alert_cooldown_hours"`
}

// SendCommandRequest is the request body for POST /machines/:machineId/command
type SendCommandRequest struct {
	Type    string                 `json:"type"`
	Payload map[string]interface{} `json:"payload,omitempty"`
}

// SendCommandResponse is the response from POST /machines/:machineId/command
type SendCommandResponse struct {
	CommandID string `json:"command_id"`
	Status    string `json:"status"`
}

type MachineLogFetchRequest struct {
	MachineID      string   `json:"machine_id,omitempty"`
	Sources        []string `json:"sources,omitempty"`
	Follow         bool     `json:"follow,omitempty"`
	TailLines      int      `json:"tail_lines,omitempty"`
	Since          string   `json:"since,omitempty"`
	Filter         string   `json:"filter,omitempty"`
	Components     []string `json:"components,omitempty"`
	IncludePrevLog bool     `json:"include_prev_log,omitempty"`
}

type MachineLogEntry struct {
	Timestamp string `json:"timestamp"`
	Source    string `json:"source"`
	Stage     string `json:"stage"`
	Message   string `json:"message"`
	Severity  string `json:"severity,omitempty"`
	Component string `json:"component,omitempty"`
}

type MachineLogsResponse struct {
	MachineID string            `json:"machine_id"`
	Entries   []MachineLogEntry `json:"entries"`
	Count     int               `json:"count"`
	Stage     string            `json:"stage"`
	FetchedAt string            `json:"fetched_at"`
}

type MachineEvent struct {
	ID      string `json:"id"`
	TypeURL string `json:"type_url"`
	ActorID string `json:"actor_id,omitempty"`
	Node    string `json:"node,omitempty"`
	Payload string `json:"payload,omitempty"`
}

type MachineEventsResponse struct {
	MachineID string         `json:"machine_id"`
	Events    []MachineEvent `json:"events"`
	Count     int            `json:"count"`
}
