package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeToml writes a satusky.toml with the given contents to a fresh temp dir
// and returns the path to the file (and the dir, so the caller can chdir).
func writeToml(t *testing.T, contents string) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, DefaultConfigFile)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatalf("write toml: %v", err)
	}
	return dir, path
}

func TestParseV2Schema_ScalarFields(t *testing.T) {
	contents := `
[app]
name = "myapp"
port = 3000
dockerfile = "Dockerfile.prod"
cpu = "1"
memory = "512Mi"
replicas = 3
domain = "myapp.example.com"
health_path = "/healthz"
zone = "my-kul-1b"
organization = "my-org-slug"
strategy = "recreate"
rolling_max_surge = "50%"
rolling_max_unavailable = "0"
machine_tag = "production"
wait_for = ["postgres:5432", "redis:6379"]
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.App.Name != "myapp" {
		t.Errorf("Name = %q, want myapp", cfg.App.Name)
	}
	if cfg.App.Port != 3000 {
		t.Errorf("Port = %d, want 3000", cfg.App.Port)
	}
	if cfg.App.Dockerfile != "" {
		t.Errorf("App.Dockerfile = %q, want empty (cleared by Normalize)", cfg.App.Dockerfile)
	}
	if cfg.Build.Dockerfile != "Dockerfile.prod" {
		t.Errorf("Build.Dockerfile = %q, want Dockerfile.prod (issue #18: was silently ignored before v2)", cfg.Build.Dockerfile)
	}
	if cfg.App.CPU != "1" {
		t.Errorf("CPU = %q, want 1", cfg.App.CPU)
	}
	if cfg.App.Memory != "512Mi" {
		t.Errorf("Memory = %q, want 512Mi", cfg.App.Memory)
	}
	if cfg.App.Domain != "myapp.example.com" {
		t.Errorf("Domain = %q, want myapp.example.com", cfg.App.Domain)
	}
	if cfg.Checks.HealthPath != "/healthz" {
		t.Errorf("HealthPath = %q, want /healthz", cfg.Checks.HealthPath)
	}
	if cfg.App.Replicas != 3 {
		t.Errorf("Replicas = %d, want 3 (issue #18: was silently ignored before v2)", cfg.App.Replicas)
	}
	if cfg.App.Zone != "my-kul-1b" {
		t.Errorf("Zone = %q, want my-kul-1b", cfg.App.Zone)
	}
	if cfg.App.Organization != "my-org-slug" {
		t.Errorf("Organization = %q, want my-org-slug", cfg.App.Organization)
	}
	if cfg.Deploy.Strategy != "recreate" {
		t.Errorf("Strategy = %q, want recreate", cfg.Deploy.Strategy)
	}
	if cfg.Deploy.RollingMaxSurge != "50%" {
		t.Errorf("RollingMaxSurge = %q, want 50%%", cfg.Deploy.RollingMaxSurge)
	}
	if cfg.Deploy.RollingMaxUnavailable != "0" {
		t.Errorf("RollingMaxUnavailable = %q, want 0", cfg.Deploy.RollingMaxUnavailable)
	}
	if cfg.Deploy.MachineTag != "production" {
		t.Errorf("MachineTag = %q, want production", cfg.Deploy.MachineTag)
	}
	if len(cfg.Deploy.WaitFor) != 2 || cfg.Deploy.WaitFor[0] != "postgres:5432" || cfg.Deploy.WaitFor[1] != "redis:6379" {
		t.Errorf("WaitFor = %v, want [postgres:5432 redis:6379]", cfg.Deploy.WaitFor)
	}
}

func TestParseV2Schema_VolumeSection(t *testing.T) {
	contents := `
[app]
name = "myapp"

[volume]
size = "10Gi"
mount = "/data"
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Volume.Size != "10Gi" {
		t.Errorf("Volume.Size = %q, want 10Gi", cfg.Volume.Size)
	}
	if cfg.Volume.Mount != "/data" {
		t.Errorf("Volume.Mount = %q, want /data", cfg.Volume.Mount)
	}
}

func TestParseV2Schema_HPASection(t *testing.T) {
	contents := `
[app]
name = "myapp"

[hpa]
enabled = true
min_replicas = 2
max_replicas = 8
cpu_target = 75
memory_target = 80
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.HPA.Enabled {
		t.Error("HPA.Enabled = false, want true")
	}
	if cfg.HPA.MinReplicas != 2 {
		t.Errorf("HPA.MinReplicas = %d, want 2", cfg.HPA.MinReplicas)
	}
	if cfg.HPA.MaxReplicas != 8 {
		t.Errorf("HPA.MaxReplicas = %d, want 8", cfg.HPA.MaxReplicas)
	}
	if cfg.HPA.CPUTarget != 75 {
		t.Errorf("HPA.CPUTarget = %d, want 75", cfg.HPA.CPUTarget)
	}
	if cfg.HPA.MemoryTarget != 80 {
		t.Errorf("HPA.MemoryTarget = %d, want 80", cfg.HPA.MemoryTarget)
	}
}

func TestParseV2Schema_VPASection(t *testing.T) {
	contents := `
[app]
name = "myapp"

[vpa]
enabled = true
mode = "Initial"
min_cpu = "100m"
max_cpu = "2"
min_memory = "128Mi"
max_memory = "4Gi"
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.VPA.Enabled {
		t.Error("VPA.Enabled = false, want true")
	}
	if cfg.VPA.Mode != "Initial" {
		t.Errorf("VPA.Mode = %q, want Initial", cfg.VPA.Mode)
	}
	if cfg.VPA.MinCPU != "100m" || cfg.VPA.MaxCPU != "2" {
		t.Errorf("VPA CPU bounds = %q..%q, want 100m..2", cfg.VPA.MinCPU, cfg.VPA.MaxCPU)
	}
	if cfg.VPA.MinMemory != "128Mi" || cfg.VPA.MaxMemory != "4Gi" {
		t.Errorf("VPA mem bounds = %q..%q, want 128Mi..4Gi", cfg.VPA.MinMemory, cfg.VPA.MaxMemory)
	}
}

func TestParseV2Schema_PDBSection(t *testing.T) {
	contents := `
[app]
name = "myapp"

[pdb]
enabled = true
type = "percent"
percent = 60
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.PDB.Enabled {
		t.Error("PDB.Enabled = false, want true")
	}
	if cfg.PDB.Type != "percent" {
		t.Errorf("PDB.Type = %q, want percent", cfg.PDB.Type)
	}
	if cfg.PDB.Percent != 60 {
		t.Errorf("PDB.Percent = %d, want 60", cfg.PDB.Percent)
	}
}

func TestParseV2Schema_MulticlusterSection(t *testing.T) {
	contents := `
[app]
name = "myapp"

[multicluster]
enabled = true
mode = "active-active"
backup_enabled = true
backup_schedule = "hourly"
backup_retention = "72h"
backup_priority_cluster = 2
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.Multicluster.Enabled {
		t.Error("Multicluster.Enabled = false, want true")
	}
	if cfg.Multicluster.Mode != "active-active" {
		t.Errorf("Multicluster.Mode = %q, want active-active", cfg.Multicluster.Mode)
	}
	if !cfg.Multicluster.BackupEnabled {
		t.Error("Multicluster.BackupEnabled = false, want true")
	}
	if cfg.Multicluster.BackupSchedule != "hourly" {
		t.Errorf("Multicluster.BackupSchedule = %q, want hourly", cfg.Multicluster.BackupSchedule)
	}
	if cfg.Multicluster.BackupRetention != "72h" {
		t.Errorf("Multicluster.BackupRetention = %q, want 72h", cfg.Multicluster.BackupRetention)
	}
	if cfg.Multicluster.BackupPriorityCluster != 2 {
		t.Errorf("Multicluster.BackupPriorityCluster = %d, want 2", cfg.Multicluster.BackupPriorityCluster)
	}
}

func TestParseV2Schema_AllSectionsTogether(t *testing.T) {
	// End-to-end sanity: a fully-populated v2 config parses without error and
	// every section is reachable from a single cfg object.
	contents := `
[app]
name = "fullapp"
port = 8080
cpu = "1"
memory = "1Gi"
replicas = 3
zone = "my-bki-1a"

[build]
dockerfile = "Dockerfile.prod"
fast_build = true

[checks]
health_path = "/health"

[deploy]
strategy = "rolling"
machine_tag = "production"
wait_for = ["postgres:5432"]

[volume]
size = "20Gi"
mount = "/var/data"

[hpa]
enabled = true
min_replicas = 1
max_replicas = 5
cpu_target = 70

[pdb]
enabled = true
type = "fixed"
min_available = 1

[multicluster]
enabled = false
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.App.Name != "fullapp" {
		t.Errorf("App.Name = %q, want fullapp", cfg.App.Name)
	}
	if cfg.Build.Dockerfile != "Dockerfile.prod" {
		t.Errorf("Build.Dockerfile = %q, want Dockerfile.prod", cfg.Build.Dockerfile)
	}
	if !cfg.Build.FastBuild {
		t.Error("Build.FastBuild = false, want true")
	}
	if cfg.Checks.HealthPath != "/health" {
		t.Errorf("Checks.HealthPath = %q, want /health", cfg.Checks.HealthPath)
	}
	if cfg.Deploy.Strategy != "rolling" {
		t.Errorf("Deploy.Strategy = %q, want rolling", cfg.Deploy.Strategy)
	}
	if cfg.Deploy.MachineTag != "production" {
		t.Errorf("Deploy.MachineTag = %q, want production", cfg.Deploy.MachineTag)
	}
	if cfg.Volume.Size != "20Gi" || !cfg.HPA.Enabled || cfg.PDB.Type != "fixed" || cfg.Multicluster.Enabled {
		t.Errorf("Combined parse mismatch: %+v", cfg)
	}
}

func TestParseV2Schema_BackwardsCompatibleV1(t *testing.T) {
	// A pre-v2 toml (only [app] with the original 7 fields) must still parse
	// without errors and leave the new sections zero-valued.
	contents := `
[app]
name = "v1app"
port = 8080
cpu = "0.5"
memory = "256Mi"
domain = "v1.example.com"
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.App.Name != "v1app" || cfg.App.Domain != "v1.example.com" {
		t.Errorf("v1 fields lost: %+v", cfg.App)
	}
	if cfg.HPA.Enabled || cfg.Volume.Size != "" || cfg.Multicluster.Enabled {
		t.Errorf("v2 sections should be zero-valued on v1 input: %+v", cfg)
	}
}

func TestParseV2Schema_NormalizeBackwardCompat(t *testing.T) {
	// Old-style satusky.toml with build/check/deploy fields under [app]
	// must Normalize() them into the canonical new sections.
	contents := `
[app]
name = "oldapp"
dockerfile = "Dockerfile.old"
fast_build = true
health_path = "/oldhealth"
strategy = "recreate"
rolling_max_surge = "30%"
rolling_max_unavailable = "10%"
machine_tag = "staging"
wait_for = ["redis:6379"]
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Build.Dockerfile != "Dockerfile.old" {
		t.Errorf("Build.Dockerfile = %q, want Dockerfile.old (not forwarded from [app])", cfg.Build.Dockerfile)
	}
	if !cfg.Build.FastBuild {
		t.Error("Build.FastBuild = false, want true (not forwarded from [app])")
	}
	if cfg.Checks.HealthPath != "/oldhealth" {
		t.Errorf("Checks.HealthPath = %q, want /oldhealth (not forwarded from [app])", cfg.Checks.HealthPath)
	}
	if cfg.Deploy.Strategy != "recreate" {
		t.Errorf("Deploy.Strategy = %q, want recreate (not forwarded from [app])", cfg.Deploy.Strategy)
	}
	if cfg.Deploy.RollingMaxSurge != "30%" {
		t.Errorf("Deploy.RollingMaxSurge = %q, want 30%% (not forwarded from [app])", cfg.Deploy.RollingMaxSurge)
	}
	if cfg.Deploy.RollingMaxUnavailable != "10%" {
		t.Errorf("Deploy.RollingMaxUnavailable = %q, want 10%% (not forwarded from [app])", cfg.Deploy.RollingMaxUnavailable)
	}
	if cfg.Deploy.MachineTag != "staging" {
		t.Errorf("Deploy.MachineTag = %q, want staging (not forwarded from [app])", cfg.Deploy.MachineTag)
	}
	if len(cfg.Deploy.WaitFor) != 1 || cfg.Deploy.WaitFor[0] != "redis:6379" {
		t.Errorf("Deploy.WaitFor = %v, want [redis:6379] (not forwarded from [app])", cfg.Deploy.WaitFor)
	}
}

func TestParseV2Schema_NewSectionsTakePrecedence(t *testing.T) {
	// When both [app].dockerfile and [build].dockerfile are set,
	// [build] wins after Normalize().
	contents := `
[app]
name = "app"
dockerfile = "old.Dockerfile"
health_path = "/old"
strategy = "recreate"

[build]
dockerfile = "new.Dockerfile"

[checks]
health_path = "/new"

[deploy]
strategy = "rolling"
`
	_, path := writeToml(t, contents)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Build.Dockerfile != "new.Dockerfile" {
		t.Errorf("Build.Dockerfile = %q, want new.Dockerfile (new section did not take precedence)", cfg.Build.Dockerfile)
	}
	if cfg.Checks.HealthPath != "/new" {
		t.Errorf("Checks.HealthPath = %q, want /new (new section did not take precedence)", cfg.Checks.HealthPath)
	}
	if cfg.Deploy.Strategy != "rolling" {
		t.Errorf("Deploy.Strategy = %q, want rolling (new section did not take precedence)", cfg.Deploy.Strategy)
	}
	// Backward-compat fields in AppConfig should still have the original [app] values.
	// After Normalize(), legacy [app] fields should be cleared since the
	// canonical values now live in [build]/[checks]/[deploy].
	if cfg.App.Dockerfile != "" {
		t.Errorf("App.Dockerfile = %q, want empty (legacy field should be cleared after Normalize)", cfg.App.Dockerfile)
	}
	if cfg.App.HealthPath != "" {
		t.Errorf("App.HealthPath = %q, want empty (legacy field should be cleared after Normalize)", cfg.App.HealthPath)
	}
	if cfg.App.Strategy != "" {
		t.Errorf("App.Strategy = %q, want empty (legacy field should be cleared after Normalize)", cfg.App.Strategy)
	}
}

func TestParseBuildImageAndTargetArch(t *testing.T) {
	_, path := writeToml(t, `
[app]
name = "prebuilt-app"

[build]
image = "  ghcr.io/acme/api:v1  "
target_arch = " arm64 "
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Build.Image != "ghcr.io/acme/api:v1" {
		t.Errorf("Build.Image = %q, want trimmed image reference", cfg.Build.Image)
	}
	if cfg.Build.TargetArch != "arm64" {
		t.Errorf("Build.TargetArch = %q, want arm64", cfg.Build.TargetArch)
	}
}

func TestLoadConfigRejectsMutuallyExclusiveBuildSourcesAfterNormalize(t *testing.T) {
	_, path := writeToml(t, `
[app]
dockerfile = "Dockerfile.legacy"

[build]
image = "ghcr.io/acme/api:v1"
`)
	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("LoadConfig() error = nil, want mutually-exclusive build source error")
	}
	if !strings.Contains(err.Error(), "[build].image and [build].dockerfile are mutually exclusive") {
		t.Fatalf("LoadConfig() error = %q, want actionable mutual-exclusion message", err)
	}
}

func TestLoadConfigRejectsInvalidTargetArch(t *testing.T) {
	for _, arch := range []string{"x86_64", "ARM64", "linux/amd64"} {
		t.Run(arch, func(t *testing.T) {
			_, path := writeToml(t, "[build]\ntarget_arch = "+fmt.Sprintf("%q", arch)+"\n")
			_, err := LoadConfig(path)
			if err == nil {
				t.Fatal("LoadConfig() error = nil, want target_arch validation error")
			}
			if !strings.Contains(err.Error(), `[build].target_arch must be empty, "amd64", or "arm64"`) {
				t.Fatalf("LoadConfig() error = %q, want actionable target_arch message", err)
			}
		})
	}
}

func TestLoadConfigRejectsUnknownKeys(t *testing.T) {
	contents := `
unknown_section = true

[app]
name = "myapp"

[build]
dockerfle = "Dockerfile"
`
	_, path := writeToml(t, contents)
	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("LoadConfig() error = nil, want unknown-key error")
	}
	for _, key := range []string{"build.dockerfle", "unknown_section"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("LoadConfig() error = %q, want fully-qualified key %q", err, key)
		}
	}
}

func TestFindConfigRejectsUnknownKeys(t *testing.T) {
	_, path := writeToml(t, `
[app]
name = "myapp"
memroy = "256Mi"
`)
	_, err := FindConfig(path)
	if err == nil || !strings.Contains(err.Error(), "app.memroy") {
		t.Fatalf("FindConfig() error = %v, want fully-qualified unknown key app.memroy", err)
	}
}

func TestFindConfigRequiresExplicitPathToExist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.toml")

	_, err := FindConfig(path)
	if err == nil || !os.IsNotExist(err) {
		t.Fatalf("FindConfig(%q) error = %v, want not-exist error", path, err)
	}
}

func TestLoadConfigAcceptsDynamicEnvKeys(t *testing.T) {
	_, path := writeToml(t, `
[app]
name = "myapp"

[env]
ARBITRARY_NAME = "value"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Env["ARBITRARY_NAME"] != "value" {
		t.Errorf("Env[ARBITRARY_NAME] = %q, want value", cfg.Env["ARBITRARY_NAME"])
	}
}

func TestLoadConfigParsesCanonicalDesiredStateDeclarations(t *testing.T) {
	_, path := writeToml(t, `
[app]
name = "api"

[secrets]
required = ["DATABASE_URL", "API_TOKEN"]

[checks.startup]
initial_delay_seconds = 0
timeout_seconds = 2
period_seconds = 5
success_threshold = 1
failure_threshold = 3
[checks.startup.http_get]
path = "/startup"
port = 8080

[checks.readiness]
[checks.readiness.tcp_socket]
port = 8080

[checks.liveness]
[checks.liveness.exec]
command = ["/bin/check", "--live"]

[[volumes]]
name = "data"
claim = "api-data-pvc"
size = "10Gi"
mount = "/data"
storage_class = "ceph-block"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got, want := cfg.Secrets.Required, []string{"DATABASE_URL", "API_TOKEN"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Secrets.Required = %v, want %v", got, want)
	}
	if cfg.Checks.Startup == nil || cfg.Checks.Startup.HTTPGet == nil || cfg.Checks.Startup.HTTPGet.Path != "/startup" || cfg.Checks.Startup.HTTPGet.Port != 8080 {
		t.Errorf("Startup = %+v, want http_get /startup:8080", cfg.Checks.Startup)
	}
	if cfg.Checks.Readiness == nil || cfg.Checks.Readiness.TCPSocket == nil || cfg.Checks.Readiness.TCPSocket.Port != 8080 {
		t.Errorf("Readiness = %+v, want tcp_socket 8080", cfg.Checks.Readiness)
	}
	if cfg.Checks.Liveness == nil || cfg.Checks.Liveness.Exec == nil || strings.Join(cfg.Checks.Liveness.Exec.Command, ",") != "/bin/check,--live" {
		t.Errorf("Liveness = %+v, want exec command", cfg.Checks.Liveness)
	}
	if len(cfg.Volumes) != 1 || cfg.Volumes[0] != (VolumeConfig{Name: "data", Claim: "api-data-pvc", Size: "10Gi", Mount: "/data", StorageClass: "ceph-block"}) {
		t.Errorf("Volumes = %+v, want canonical data volume", cfg.Volumes)
	}
}

func TestLoadConfigRejectsInvalidCanonicalDesiredStateDeclarations(t *testing.T) {
	tests := []struct {
		name     string
		contents string
		want     string
	}{
		{
			name: "mixed legacy and canonical volumes",
			contents: `
[volume]
size = "1Gi"
mount = "/legacy"
[[volumes]]
name = "data"
claim = "data-pvc"
size = "1Gi"
mount = "/data"
storage_class = "ceph-block"`,
			want: "[volume] and [[volumes]] cannot be used together",
		},
		{
			name: "duplicate secret key",
			contents: `
[secrets]
required = ["TOKEN", "TOKEN"]`,
			want: "declared more than once",
		},
		{
			name: "duplicate volume name",
			contents: `
[[volumes]]
name = "data"
claim = "data-pvc"
size = "1Gi"
mount = "/data"
storage_class = "ceph-block"
[[volumes]]
name = "data"
claim = "cache-pvc"
size = "1Gi"
mount = "/cache"
storage_class = "ceph-block"`,
			want: "duplicate volume name",
		},
		{
			name: "duplicate volume claim",
			contents: `
[[volumes]]
name = "data"
claim = "shared-pvc"
size = "1Gi"
mount = "/data"
storage_class = "ceph-block"
[[volumes]]
name = "cache"
claim = "shared-pvc"
size = "1Gi"
mount = "/cache"
storage_class = "ceph-block"`,
			want: "duplicate volume claim",
		},
		{
			name: "duplicate volume mount",
			contents: `
[[volumes]]
name = "data"
claim = "data-pvc"
size = "1Gi"
mount = "/data"
storage_class = "ceph-block"
[[volumes]]
name = "cache"
claim = "cache-pvc"
size = "1Gi"
mount = "/data"
storage_class = "ceph-block"`,
			want: "duplicate volume mount",
		},
		{
			name: "incomplete volume",
			contents: `
[[volumes]]
name = "data"
claim = "data-pvc"
size = "0Gi"
mount = "data"
storage_class = "ceph-block"`,
			want: "positive Kubernetes quantity",
		},
		{
			name: "probe without handler",
			contents: `
[checks.startup]
period_seconds = 5`,
			want: "exactly one handler",
		},
		{
			name: "probe with multiple handlers",
			contents: `
[checks.readiness]
[checks.readiness.http_get]
path = "/ready"
port = 8080
[checks.readiness.tcp_socket]
port = 8080`,
			want: "exactly one handler",
		},
		{
			name: "invalid http probe path",
			contents: `
[checks.liveness]
[checks.liveness.http_get]
path = "health"
port = 8080`,
			want: "path must start with /",
		},
		{
			name: "invalid probe port and thresholds",
			contents: `
[checks.startup]
success_threshold = 2
[checks.startup.tcp_socket]
port = 0`,
			want: "port must be between 1 and 65535",
		},
		{
			name: "invalid exec command",
			contents: `
[checks.liveness]
[checks.liveness.exec]
command = [" "]`,
			want: "must not contain an empty argument",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, path := writeToml(t, tt.contents)
			_, err := LoadConfig(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadConfig() error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestCheckedInExamplesLoad(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "satusky*.toml"))
	if err != nil {
		t.Fatalf("glob examples: %v", err)
	}
	nestedPaths, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "*", "satusky*.toml"))
	if err != nil {
		t.Fatalf("glob nested examples: %v", err)
	}
	if len(nestedPaths) == 0 {
		t.Fatal("no checked-in nested example configs found")
	}
	paths = append(paths, nestedPaths...)
	if len(paths) == 0 {
		t.Fatal("no checked-in example configs found")
	}
	for _, path := range paths {
		path := path
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			if _, err := LoadConfig(path); err != nil {
				t.Fatalf("LoadConfig(%q): %v", path, err)
			}
		})
	}
}

func TestValidateRejectsNonPositiveRunAsUser(t *testing.T) {
	zero := int64(0)
	cfg := &ProjectConfig{App: AppConfig{Name: "api", RunAsUser: &zero}, Deploy: DeployConfig{Strategy: "rolling"}}
	err := cfg.Validate()
	if err == nil || !strings.Contains(err.Error(), "run_as_user must be a positive uid") {
		t.Fatalf("Validate() with run_as_user=0 = %v, want a run_as_user error", err)
	}

	valid := int64(101)
	cfg.App.RunAsUser = &valid
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() with run_as_user=101 = %v, want nil", err)
	}
}

func TestLoadConfigReadsBuildInputs(t *testing.T) {
	_, path := writeToml(t, `
[build]
dockerfile = "Dockerfile"
[build.args]
APP_VERSION = "1.4.0"
EMPTY = ""
[build.secrets]
npm_token = { env = "BUILD_INPUT_TEST_UNSET" }
npmrc = { file = "does-not-exist" }
`)
	// The sources are not read here: commands that do not build must still load.
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if len(cfg.Build.Args) != 2 || cfg.Build.Args["APP_VERSION"] != "1.4.0" {
		t.Errorf("Build.Args = %v", cfg.Build.Args)
	}
	if cfg.Build.Secrets["npm_token"].Env != "BUILD_INPUT_TEST_UNSET" || cfg.Build.Secrets["npmrc"].File != "does-not-exist" {
		t.Errorf("Build.Secrets = %v", cfg.Build.Secrets)
	}
}

func TestLoadConfigRejectsInvalidBuildInputs(t *testing.T) {
	const literal = "s3cret-literal"
	for _, tt := range []struct{ name, contents, want string }{
		{"arg name", "[build.args]\n\"MY-ARG\" = \"1\"", `[build.args] name "MY-ARG" is invalid`},
		{"secret id", "[build.secrets]\n\"a b\" = { env = \"X\" }", `[build.secrets] id "a b" is invalid`},
		{"no source", "[build.secrets]\ntoken = {}", `[build.secrets] "token" must be`},
		{"two sources", "[build.secrets]\ntoken = { env = \"X\", file = \"y\" }", `[build.secrets] "token" must be`},
		{"literal string", "[build.secrets]\ntoken = \"" + literal + "\"", "token"},
		{"literal value key", "[build.secrets]\ntoken = { value = \"" + literal + "\" }", "build.secrets.token.value"},
		{"image with args", "[build]\nimage = \"example/api:v1\"\n[build.args]\nA = \"1\"", "[build].image cannot be used with"},
		{"image with secrets", "[build]\nimage = \"example/api:v1\"\n[build.secrets]\na = { env = \"X\" }", "[build].image cannot be used with"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, path := writeToml(t, tt.contents)
			_, err := LoadConfig(path)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("LoadConfig() error = %v, want substring %q", err, tt.want)
			}
			if strings.Contains(err.Error(), literal) {
				t.Fatalf("the error contains the secret value: %v", err)
			}
		})
	}
}
