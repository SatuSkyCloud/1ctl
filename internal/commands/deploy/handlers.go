package deploy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"1ctl/internal/api"
	"1ctl/internal/config"
	satuskyctx "1ctl/internal/context"
	deploypkg "1ctl/internal/deploy"
	"1ctl/internal/utils"
	"1ctl/internal/validator"

	"github.com/google/uuid"
)

// --- Handlers -----------------------------------------------------------

func handleDeploy(ctx context.Context, in DeployInput) error {
	if err := satuskyctx.CheckTokenExpiry(); err != nil {
		return err
	}

	cfg, err := config.FindConfig(in.Config)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to load config: %s", err.Error()), nil)
	}

	merged := mergeConfig(in, cfg)

	if shouldShowDeployHelp(merged, cfg) {
		return utils.NewError("insufficient configuration — use flags or satusky.toml to specify CPU/memory or --image", nil)
	}

	if err := validateInputs(merged); err != nil {
		return utils.NewError(fmt.Sprintf("validation failed: %s", err.Error()), nil)
	}

	opts, err := prepareDeploymentOptions(merged, cfg)
	if err != nil {
		return utils.NewError(fmt.Sprintf("deployment preparation failed: %s", err.Error()), nil)
	}
	// A named USER, or an image that runs as root, runs as uid 1000 on the
	// platform (#148). Say so before the build, so an EACCES at start is not a
	// surprise.
	if notice := validator.ImageUserNotice(opts.DockerfilePath, opts.RunAsUser); notice != "" && !utils.IsJSONOutput() {
		utils.PrintInfo("%s", notice)
	}

	requestID := uuid.NewString()
	resp, err := deploypkg.Deploy(opts, requestID)
	if err != nil {
		if _, ok := err.(*utils.ResourceExhaustedCLIError); ok {
			return err
		}
		return fmt.Errorf("deployment failed: %w", err)
	}
	if resp.Intent != nil {
		return reportAtomicIntent(resp.Intent, resp.Image, merged.Wait, merged.WaitMode, merged.HealthPath, merged.StrictSmoke)
	}

	ingressID := ""
	if resp != nil && resp.IngressID != uuid.Nil {
		ingressID = resp.IngressID.String()
	}
	publicURL := deploypkg.PublicURLReadiness{Reason: "public URL has not been checked"}
	if merged.Wait {
		mode, err := api.ValidateDeploymentWaitMode(merged.WaitMode)
		if err != nil {
			return err
		}
		if mode == api.DeploymentWaitModeWorkload {
			utils.PrintWarning("--wait-mode workload bypasses application verification; success only means the reconciled workload is available.")
		}
		waitOptions := api.DeploymentWaitOptions{Mode: mode}
		verifier := attachPublicVerifier(&waitOptions, resp.DeploymentID.String(), merged.HealthPath)
		final, waitErr := api.WaitForDeploymentWithOptions(resp.DeploymentID.String(), 5*time.Minute, waitOptions)
		if waitErr != nil {
			return waitErr
		}
		printWaitSuccess(resp.AppLabel, mode, final, verifier, merged.HealthPath)
		if verifier != nil && verifier.Reached && sameHost(verifier.Host, resp.Domain) {
			// The CLI already reached the URL itself. Waiting for the backend's
			// DNS verdict on top of that only repeats a check that has passed.
			publicURL = deploypkg.PublicURLReadiness{Ready: true}
		}
	}
	if resp.Domain != "" && !publicURL.Ready {
		publicURL = deploypkg.WaitForPublicURL(ingressID, resp.Domain)
		if merged.Wait && !publicURL.Ready {
			return utils.NewError("deployment public URL remains unverified: "+publicURL.Reason, nil)
		}
	}
	return deploypkg.ReportDeployResult(resp.AppLabel, resp.DeploymentID.String(), resp.Domain, publicURL, merged.HealthPath, merged.StrictSmoke, nil)
}

// volumeGroupNotice tells the user that this deploy changes files on a volume
// that already has data, and how to stop it. It is empty for every other deploy.
func volumeGroupNotice(accepted *api.DeploymentIntentAccepted) string {
	if !accepted.VolumeGroupChanged {
		return ""
	}
	if accepted.VolumeGroup == nil {
		return "The volume no longer has a group. Its files keep the group they have now."
	}
	return fmt.Sprintf("The app can now write to its volume: its files get group %d. To leave them as they are, set volume_group = \"off\" under [app] in satusky.toml.", *accepted.VolumeGroup)
}

// removedSettingsNotice tells the user which plain settings this deploy took
// away: a deploy replaces them as a whole. It is empty for every other deploy.
func removedSettingsNotice(accepted *api.DeploymentIntentAccepted) string {
	if len(accepted.RemovedEnvironmentKeys) == 0 {
		return ""
	}
	return fmt.Sprintf("This deploy removes these environment variables from the app: %s. To keep them, set them with --env or under [env] in satusky.toml.", strings.Join(accepted.RemovedEnvironmentKeys, ", "))
}

func reportAtomicIntent(accepted *api.DeploymentIntentAccepted, image string, wait bool, waitMode, healthPath string, strictSmoke bool) error {
	if !wait && utils.TryPrintJSON(map[string]interface{}{"mode": "atomic", "intent": accepted}) {
		return nil
	}
	if !utils.IsJSONOutput() {
		utils.PrintStatusLine("Deployment path", "atomic intent")
		utils.PrintStatusLine("Operation ID", accepted.OperationID)
		utils.PrintStatusLine("Deployment ID", accepted.DeploymentID)
		utils.PrintStatusLine("Generation", fmt.Sprintf("%d", accepted.Generation))
		utils.PrintStatusLine("State", accepted.State)
		if accepted.RunAsUserSource == api.RunAsUserSourcePlatformDefault && accepted.EffectiveRunAsUser != nil {
			utils.PrintStatusLine("Runs as", fmt.Sprintf("uid %d (the image has no numeric non-root USER)", *accepted.EffectiveRunAsUser))
		}
		if notice := volumeGroupNotice(accepted); notice != "" {
			utils.PrintInfo("%s", notice)
		}
		if notice := removedSettingsNotice(accepted); notice != "" {
			utils.PrintWarning("%s", notice)
		}
		if len(accepted.MissingRequiredSecrets) > 0 {
			utils.PrintWarning("Required secret keys are not supplied by satusky.toml: %s", strings.Join(accepted.MissingRequiredSecrets, ", "))
		}
	}
	if !wait {
		utils.PrintInfo("Deployment intent was accepted and is pending reconciliation. Use --wait to observe readiness.")
		return nil
	}
	mode, err := api.ValidateDeploymentWaitMode(waitMode)
	if err != nil {
		return err
	}
	if mode == api.DeploymentWaitModeWorkload && !utils.IsJSONOutput() {
		utils.PrintWarning("--wait-mode workload bypasses application verification; success only means the reconciled workload is available.")
	}
	waitOptions := api.DeploymentWaitOptions{Mode: mode, Generation: accepted.Generation, Image: image}
	var ingress *api.Ingress
	verifier := attachPublicVerifier(&waitOptions, accepted.DeploymentID, healthPath)
	final, err := api.WaitForDeploymentWithOptions(accepted.DeploymentID, 5*time.Minute, waitOptions)
	if err != nil {
		return err
	}
	confirmRelease := func() error {
		return api.CheckDeploymentSuperseded(accepted.DeploymentID, accepted.Generation, image)
	}
	readyGeneration := accepted.Generation
	if final.Readiness != nil && final.Readiness.Reconciliation.Generation > readyGeneration {
		readyGeneration = final.Readiness.Reconciliation.Generation
	}
	if !utils.IsJSONOutput() {
		if readyGeneration > accepted.Generation {
			utils.PrintInfo("Generation %d is ready. It is newer than the requested generation %d, but it runs the same image.", readyGeneration, accepted.Generation)
		} else {
			utils.PrintStatusLine("Ready generation", fmt.Sprintf("%d", readyGeneration))
		}
	}
	structured := map[string]interface{}{"requested_generation": accepted.Generation, "ready_generation": readyGeneration, "mode": "atomic", "intent": accepted, "readiness": final, "wait_mode": mode}
	if verifier != nil && verifier.Reached {
		// Keep the client proof separate from the server's potentially
		// unconfigured probe state.
		structured["application_verification"] = map[string]interface{}{
			"source": "client_public_http", "verified": true, "health_path": healthPath,
			"host": verifier.Host, "path": verifier.Path, "status_code": verifier.StatusCode,
		}
	}
	if mode == api.DeploymentWaitModeWorkload {
		if utils.TryPrintJSON(structured) {
			return nil
		}
		utils.PrintSuccess("Deployment %s workload is available (%s); application readiness was not verified.", accepted.AppLabel, final.WorkloadStatus())
		return nil
	}
	ingress, err = api.GetIngressByDeploymentID(accepted.DeploymentID)
	if err != nil {
		var statusErr *api.HTTPStatusError
		if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusNotFound {
			return fmt.Errorf("application is ready but public route lookup failed: %w", err)
		}
	}
	if ingress != nil && ingress.DomainName != "" {
		// The atomic path reports and smokes the same address the wait loop
		// verifies: ingress.DomainName is the managed <random>.satusky.com
		// hostname, fronted by Cloudflare, not the address anyone opens.
		host := verificationHost(ingress)
		publicURL := deploypkg.PublicURLReadiness{Ready: true}
		if verifier == nil || !verifier.Reached || !sameHost(verifier.Host, host) {
			publicURL = deploypkg.WaitForPublicURL(ingress.IngressID.String(), host)
		}
		if !publicURL.Ready {
			return utils.NewError("application is ready but public URL remains unverified: "+publicURL.Reason, nil)
		}
		structured["public_url"] = map[string]interface{}{"domain": ingress.DomainName, "dns_and_route_verified": publicURL.Ready}
		// The public URL wait above can take minutes; another release may have
		// taken over since.
		if err := confirmRelease(); err != nil {
			return err
		}
		if utils.TryPrintJSON(structured) {
			return nil
		}
		if !utils.IsJSONOutput() {
			printWaitSuccess(accepted.AppLabel, mode, final, verifier, healthPath)
		}
		return deploypkg.ReportDeployResult(accepted.AppLabel, accepted.DeploymentID, host, publicURL, healthPath, strictSmoke, confirmRelease)
	}
	structured["public_url"] = map[string]interface{}{"dns_and_route_verified": false, "reason": "no public hostname observed"}
	if utils.TryPrintJSON(structured) {
		return nil
	}
	utils.PrintSuccess("Deployment %s application readiness is verified (%s)", accepted.AppLabel, final.ApplicationReadinessText())
	utils.PrintInfo("No public hostname has been observed; external access was not verified.")
	return nil
}

// verificationHost picks the hostname to verify. The ingress's own DomainName is
// the managed <random>.satusky.com one it was generated with, and that hostname is
// fronted by Cloudflare — so probing it from a GitHub runner tested Cloudflare's
// treatment of the runner's IP rather than the deployment. A custom domain attaches
// as an ingress alias and is served by the Satusky edge, which is what customers
// actually open, so it is the address worth verifying.
func verificationHost(ingress *api.Ingress) string {
	if ingress == nil || ingress.DomainName == "" {
		return ""
	}
	aliases, err := api.ListDomainAliases(ingress.IngressID.String())
	if err != nil {
		// The alias list is a refinement, not a requirement: fall back to the
		// managed hostname rather than failing verification over a lookup.
		return ingress.DomainName
	}
	return pickVerificationHost(ingress, aliases)
}

// pickVerificationHost is the decision on its own, so the precedence can be
// tested without an API round trip.
func pickVerificationHost(ingress *api.Ingress, aliases []api.IngressAlias) string {
	if ingress == nil || ingress.DomainName == "" {
		return ""
	}
	for _, alias := range aliases {
		// A redirect alias points at its target instead of serving the app, so
		// probing it would follow the redirect rather than test this deployment.
		if alias.IsRedirect {
			continue
		}
		host := strings.TrimSpace(alias.DomainName)
		if host == "" {
			continue
		}
		lower := strings.ToLower(host)
		if lower == "satusky.com" || strings.HasSuffix(lower, ".satusky.com") {
			continue
		}
		return host
	}
	return ingress.DomainName
}

// attachPublicVerifier sets the client-side public URL check for an
// application-mode wait. An explicit health path is required on top of the
// server's verdict; without one, an app that has no readiness probe is proven
// by its public URL answering (1ctl#146).
func attachPublicVerifier(options *api.DeploymentWaitOptions, deploymentID, healthPath string) *publicURLVerifier {
	if options.Mode != "" && options.Mode != api.DeploymentWaitModeApplication {
		return nil
	}
	if healthPath != "" {
		verifier := newHealthPathVerifier(deploymentID, healthPath)
		options.VerifyApplication = verifier.Verify
		return verifier
	}
	verifier := newUnconfiguredAppVerifier(deploymentID)
	options.VerifyUnconfiguredApplication = verifier.Verify
	return verifier
}

func printWaitSuccess(appLabel string, mode api.DeploymentWaitMode, final *api.DeploymentStatus, verifier *publicURLVerifier, healthPath string) {
	switch {
	case mode == api.DeploymentWaitModeWorkload:
		utils.PrintSuccess("Deployment %s workload is available (%s); application readiness was not verified.", appLabel, final.WorkloadStatus())
	case verifier != nil && verifier.Reached && healthPath != "":
		utils.PrintSuccess("Deployment %s application readiness is verified by successful public health check %s", appLabel, healthPath)
	case verifier != nil && verifier.Reached:
		utils.PrintSuccess("Deployment %s is running. It has no readiness probe, so its public URL answering (HTTP %d on %s) was taken as ready.", appLabel, verifier.StatusCode, verifier.Path)
	default:
		utils.PrintSuccess("Deployment %s application readiness is verified (%s)", appLabel, final.ApplicationReadinessText())
	}
	if verifier != nil && verifier.Reached {
		utils.PrintSuccess("Public URL is reachable: https://%s", verifier.Host)
	}
}

func sameHost(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

type mergedInput struct {
	DeployInput
	StrictSmoke  bool
	AppName      string
	Organization string
	TargetArch   string
	UserSetFlags map[string]bool
}

func mergeConfig(in DeployInput, cfg *config.ProjectConfig) mergedInput {
	m := mergedInput{DeployInput: in}
	m.UserSetFlags = in.SetFlags
	if m.UserSetFlags == nil {
		// mergeConfig is also used directly by package tests. Production callers
		// always provide cmd.IsSet results through DeployInput.SetFlags.
		m.UserSetFlags = map[string]bool{
			flagCPU:               in.CPU != "",
			flagCPURequest:        in.CPURequest != "" && in.CPURequest != "250m",
			flagCPULimit:          in.CPULimit != "" && in.CPULimit != "1",
			flagMemory:            in.Memory != "" && in.Memory != "256Mi",
			flagDomain:            in.Domain != "",
			flagHealthPath:        in.HealthPath != "",
			flagDockerfile:        in.Dockerfile != "" && in.Dockerfile != "Dockerfile",
			flagImage:             in.Image != "",
			flagStrategy:          in.Strategy != "" && in.Strategy != "rolling",
			flagRollingMaxSurge:   in.RollingMaxSurge != "" && in.RollingMaxSurge != "25%",
			flagRollingMaxUnavail: in.RollingMaxUnavail != "" && in.RollingMaxUnavail != "25%",
			flagMachineTag:        in.MachineTag != "",
			flagMulticluster:      in.Multicluster,
			flagFast:              in.Fast,
			flagHPA:               in.HPA,
			flagVPA:               in.VPA,
			flagPDB:               in.PDB,
		}
	}
	isSet := func(name string) bool { return m.UserSetFlags[name] }

	if cfg != nil {
		if !isSet(flagCPURequest) {
			if cfg.App.CPURequest != "" {
				m.CPURequest = cfg.App.CPURequest
			}
		}
		if !isSet(flagCPULimit) && !isSet(flagCPU) {
			if cfg.App.CPULimit != "" {
				m.CPULimit = cfg.App.CPULimit
			} else if cfg.App.CPU != "" {
				m.CPULimit = cfg.App.CPU
			}
		}
		if !isSet(flagMemory) && cfg.App.Memory != "" {
			m.Memory = cfg.App.Memory
		}
		if !isSet(flagPort) {
			if cfg.App.Port != 0 {
				m.Port = cfg.App.Port
			}
		}
		if !isSet(flagDomain) && cfg.App.Domain != "" {
			m.Domain = cfg.App.Domain
		}
		if !isSet(flagDockerfile) && !isSet(flagImage) {
			if cfg.Build.Dockerfile != "" {
				m.Dockerfile = cfg.Build.Dockerfile
			}
			if cfg.Build.Image != "" {
				m.Image = cfg.Build.Image
			}
		}
		m.TargetArch = cfg.Build.TargetArch
		if cfg.App.RunAsUser != nil {
			m.RunAsUser = cfg.App.RunAsUser
		}
		if !isSet(flagReplicas) {
			if cfg.App.Replicas > 0 {
				m.Replicas = cfg.App.Replicas
			}
		}
		if !isSet(flagZone) {
			applyIf(&m.Zone, cfg.App.Zone)
		}
		applyIf(&m.Organization, cfg.App.Organization)
		if !isSet(flagHealthPath) {
			applyIf(&m.HealthPath, cfg.Checks.HealthPath)
		}
		if !isSet(flagStrategy) && cfg.Deploy.Strategy != "" {
			m.Strategy = cfg.Deploy.Strategy
		}
		if !isSet(flagRollingMaxSurge) && cfg.Deploy.RollingMaxSurge != "" {
			m.RollingMaxSurge = cfg.Deploy.RollingMaxSurge
		}
		if !isSet(flagRollingMaxUnavail) && cfg.Deploy.RollingMaxUnavailable != "" {
			m.RollingMaxUnavail = cfg.Deploy.RollingMaxUnavailable
		}
		if !isSet(flagVolumeSize) {
			applyIf(&m.VolumeSize, cfg.Volume.Size)
		}
		if !isSet(flagVolumeMount) {
			applyIf(&m.VolumeMount, cfg.Volume.Mount)
		}
		if !isSet(flagVolumeGroup) {
			applyIf(&m.VolumeGroup, string(cfg.App.VolumeGroup))
		}
		if !isSet(flagMachineTag) {
			applyIf(&m.MachineTag, cfg.Deploy.MachineTag)
		}
		if !isSet(flagMulticluster) {
			m.Multicluster = cfg.Multicluster.Enabled
		}
		if !isSet(flagMulticlusterMode) && cfg.Multicluster.Mode != "" {
			m.MulticlusterMode = cfg.Multicluster.Mode
		}
		hasMulticlusterConfig := cfg.Multicluster.Enabled || cfg.Multicluster.Mode != "" ||
			cfg.Multicluster.BackupEnabled || cfg.Multicluster.BackupSchedule != "" ||
			cfg.Multicluster.BackupRetention != "" || cfg.Multicluster.BackupPriorityCluster != 0
		if hasMulticlusterConfig && !isSet(flagBackupEnabled) {
			m.BackupEnabled = cfg.Multicluster.BackupEnabled
		}
		if !isSet(flagBackupSchedule) && cfg.Multicluster.BackupSchedule != "" {
			m.BackupSchedule = cfg.Multicluster.BackupSchedule
		}
		if !isSet(flagBackupRetention) && cfg.Multicluster.BackupRetention != "" {
			m.BackupRetention = cfg.Multicluster.BackupRetention
		}
		if !isSet(flagBackupPriority) && cfg.Multicluster.BackupPriorityCluster != 0 {
			m.BackupPriority = cfg.Multicluster.BackupPriorityCluster
		}
		if !isSet(flagFast) {
			m.Fast = cfg.Build.FastBuild
		}
		if !isSet(flagHPA) {
			m.HPA = cfg.HPA.Enabled
		}
		if !isSet(flagHPAMinReplicas) && cfg.HPA.MinReplicas > 0 {
			m.HPAMinReplicas = int(cfg.HPA.MinReplicas)
		}
		if !isSet(flagHPAMaxReplicas) && cfg.HPA.MaxReplicas > 0 {
			m.HPAMaxReplicas = int(cfg.HPA.MaxReplicas)
		}
		if !isSet(flagHPACPUCoreTarget) && cfg.HPA.CPUTarget > 0 {
			m.HPACPUCoreTarget = int(cfg.HPA.CPUTarget)
		}
		if !isSet(flagHPAMemoryTarget) && cfg.HPA.MemoryTarget > 0 {
			m.HPAMemoryTarget = int(cfg.HPA.MemoryTarget)
		}
		if !isSet(flagVPA) {
			m.VPA = cfg.VPA.Enabled
		}
		if !isSet(flagVPAMode) && cfg.VPA.Mode != "" {
			m.VPAMode = cfg.VPA.Mode
		}
		if !isSet(flagVPAMinCPU) {
			applyIf(&m.VPAMinCPU, cfg.VPA.MinCPU)
		}
		if !isSet(flagVPAMaxCPU) {
			applyIf(&m.VPAMaxCPU, cfg.VPA.MaxCPU)
		}
		if !isSet(flagVPAMinMemory) {
			applyIf(&m.VPAMinMemory, cfg.VPA.MinMemory)
		}
		if !isSet(flagVPAMaxMemory) {
			applyIf(&m.VPAMaxMemory, cfg.VPA.MaxMemory)
		}
		if !isSet(flagPDB) {
			m.PDB = cfg.PDB.Enabled
		}
		if !isSet(flagPDBType) && cfg.PDB.Type != "" {
			m.PDBType = cfg.PDB.Type
		}
		if !isSet(flagPDBMinAvailable) && cfg.PDB.MinAvailable > 0 {
			m.PDBMinAvailable = int(cfg.PDB.MinAvailable)
		}
		if !isSet(flagPDBPercent) && cfg.PDB.Percent > 0 {
			m.PDBPercent = int(cfg.PDB.Percent)
		}
		if len(m.WaitFor) == 0 && len(cfg.Deploy.WaitFor) > 0 {
			m.WaitFor = cfg.Deploy.WaitFor
		}

		// Merge [env] from config with CLI --env flags.
		// Config values are the base; CLI flags override individual keys.
		if len(cfg.Env) > 0 {
			// Build a map from both sources
			envMap := make(map[string]string, len(cfg.Env))
			for k, v := range cfg.Env {
				envMap[k] = v
			}
			// CLI flags override config
			for _, kv := range in.Env {
				if parts := strings.SplitN(kv, "=", 2); len(parts) == 2 {
					envMap[parts[0]] = parts[1]
				}
			}
			// Convert back to []string format
			m.Env = make([]string, 0, len(envMap))
			for k, v := range envMap {
				m.Env = append(m.Env, k+"="+v)
			}
		}
	}

	if in.Name != "" {
		m.AppName = in.Name
	} else if cfg != nil && cfg.App.Name != "" {
		m.AppName = cfg.App.Name
	}

	if in.Organization != "" {
		m.Organization = in.Organization
	} else {
		m.Organization = satuskyctx.GetCurrentNamespace()
	}

	m.StrictSmoke = in.HealthPath != ""
	return m
}

func applyIf(dst *string, src string) {
	if src != "" && *dst == "" {
		*dst = src
	}
}

func shouldShowDeployHelp(m mergedInput, cfg *config.ProjectConfig) bool {
	if m.Image != "" {
		return false
	}
	if m.CPURequest != "" && m.Memory != "" {
		return false
	}
	return cfg == nil || (cfg.App.CPU == "" && cfg.App.CPURequest == "" && cfg.App.Memory == "")
}

func validateInputs(m mergedInput) error {
	if err := config.ValidateVolumeGroup(m.VolumeGroup); err != nil {
		return err
	}
	if _, err := api.ValidateDeploymentWaitMode(m.WaitMode); err != nil {
		return err
	}
	if m.Image != "" {
		if err := validator.ValidateImageReference(m.Image); err != nil {
			return utils.NewError(fmt.Sprintf("invalid image: %v", err), nil)
		}
	}
	if m.Image == "" {
		if _, err := resolveDockerfile(m.Dockerfile); err != nil {
			return err
		}
	}

	if m.CPU != "" {
		if err := validator.ValidateCPU(m.CPU); err != nil {
			return utils.NewError(fmt.Sprintf("invalid CPU value: %v", err), nil)
		}
	}
	if m.CPURequest != "" {
		if err := validator.ValidateCPU(m.CPURequest); err != nil {
			return utils.NewError(fmt.Sprintf("invalid CPU request value: %v", err), nil)
		}
	}
	if m.CPULimit != "" {
		if err := validator.ValidateCPU(m.CPULimit); err != nil {
			return utils.NewError(fmt.Sprintf("invalid CPU limit value: %v", err), nil)
		}
	}
	if m.Memory != "" {
		if err := validator.ValidateMemory(m.Memory); err != nil {
			return utils.NewError(fmt.Sprintf("invalid memory value: %v", err), nil)
		}
	}
	if m.Domain != "" {
		if err := validator.ValidateDomain(m.Domain); err != nil {
			return utils.NewError(fmt.Sprintf("invalid domain: %v", err), nil)
		}
	}
	if m.HealthPath != "" {
		if err := validator.ValidateURLPath(m.HealthPath); err != nil {
			return utils.NewError(fmt.Sprintf("invalid health path: %v", err), nil)
		}
	}
	if m.Replicas < 0 {
		return utils.NewError("replicas cannot be negative", nil)
	}
	if _, err := parseEnvVars(m.Env); err != nil {
		return err
	}
	if err := validateRollingValue("rolling-max-surge", m.RollingMaxSurge); err != nil {
		return err
	}
	if err := validateRollingValue("rolling-max-unavailable", m.RollingMaxUnavail); err != nil {
		return err
	}
	switch m.VPAMode {
	case "Off", "Initial", "Auto":
	default:
		return utils.NewError(fmt.Sprintf("invalid vpa-mode %q", m.VPAMode), nil)
	}
	switch m.BackupSchedule {
	case "hourly", "daily", "weekly":
	default:
		return utils.NewError(fmt.Sprintf("invalid backup-schedule %q", m.BackupSchedule), nil)
	}
	if m.PDB {
		switch m.PDBType {
		case "auto", "fixed", "percent":
		default:
			return utils.NewError(fmt.Sprintf("invalid pdb-type %q", m.PDBType), nil)
		}
	}

	if m.VolumeSize != "" || m.VolumeMount != "" {
		if m.VolumeSize == "" {
			return utils.NewError("volume-size is required when volume is enabled", nil)
		}
		if m.VolumeMount == "" {
			return utils.NewError("volume-mount is required when volume is enabled", nil)
		}
		if err := validator.ValidateMemory(m.VolumeSize); err != nil {
			return utils.NewError(fmt.Sprintf("invalid volume size: %v", err), nil)
		}
	}

	if m.HPA && m.VPA {
		if m.VPAMode == "Auto" {
			return utils.NewError("HPA and VPA with mode 'Auto' cannot be used together", nil)
		}
	}
	if m.HPAMinReplicas > m.HPAMaxReplicas {
		return utils.NewError("hpa-min-replicas cannot be greater than hpa-max-replicas", nil)
	}
	if m.PDBPercent < 0 || m.PDBPercent > 100 {
		return utils.NewError("pdb-percent must be between 1 and 100", nil)
	}

	if m.Multicluster {
		domain := strings.TrimSpace(strings.ToLower(m.Domain))
		domain = strings.TrimPrefix(domain, "*.")
		if domain != "" && domain != "satusky.com" && !strings.HasSuffix(domain, ".satusky.com") {
			return utils.NewError(fmt.Sprintf("--multi-cluster is not supported with custom domains yet: %q", m.Domain), nil)
		}
	}

	for _, v := range m.WaitFor {
		if _, _, err := validator.ValidateWaitFor(v); err != nil {
			return err
		}
	}

	return nil
}

// resolveDockerfile returns the Dockerfile to build. When the requested file
// exists, its own validation errors are returned as they are: they name the
// file and each problem with its line, and falling back to another Dockerfile
// would silently build something the user did not ask for. Only a missing
// file falls back to the common locations.
func resolveDockerfile(path string) (string, error) {
	validationErr := validator.ValidateDockerfile(path)
	if validationErr == nil {
		return path, nil
	}
	if _, statErr := os.Stat(path); statErr == nil {
		return "", validationErr
	}
	found, findErr := validator.FindDockerfile(".")
	if findErr != nil {
		return "", utils.NewError(fmt.Sprintf("no Dockerfile found at %s or in the common locations; add one or pass --dockerfile", path), findErr)
	}
	return found, nil
}

func prepareDeploymentOptions(m mergedInput, cfg *config.ProjectConfig) (deploypkg.DeploymentOptions, error) {
	dockerfilePath := m.Dockerfile
	if m.Image == "" && dockerfilePath != "" {
		found, err := resolveDockerfile(dockerfilePath)
		if err != nil {
			return deploypkg.DeploymentOptions{}, err
		}
		dockerfilePath = found
	}
	if m.Image != "" {
		dockerfilePath = ""
	}
	buildArgs, buildSecrets, err := resolveBuildInputs(m, cfg)
	if err != nil {
		return deploypkg.DeploymentOptions{}, err
	}

	opts := deploypkg.DeploymentOptions{
		CPU:            m.CPU,
		CPURequest:     m.CPURequest,
		CPULimit:       m.CPULimit,
		Memory:         m.Memory,
		Domain:         m.Domain,
		SmokePath:      m.HealthPath,
		StrictSmoke:    m.StrictSmoke,
		Port:           m.Port,
		DockerfilePath: dockerfilePath,
		PrebuiltImage:  m.Image,
		FastBuild:      m.Fast,
		BuildArgs:      buildArgs,
		BuildSecrets:   buildSecrets,
		TargetArch:     m.TargetArch,
		RunAsUser:      m.RunAsUser,
		VolumeGroup:    m.VolumeGroup,
	}

	opts.Name = m.AppName
	opts.Organization = m.Organization

	if len(m.Env) > 0 {
		keyValues, err := parseEnvVars(m.Env)
		if err != nil {
			return deploypkg.DeploymentOptions{}, err
		}
		opts.EnvEnabled = true
		opts.Environment = &api.Environment{
			KeyValues: keyValues,
		}
	}
	if cfg != nil {
		opts.DesiredStateConfig = deploymentDesiredStateConfig(cfg)
		opts.IntentVolumes = deploymentIntentVolumes(cfg.Volumes)
		opts.AtomicOnlyConfig = len(cfg.Secrets.Required) > 0 ||
			opts.DesiredStateConfig.StartupProbe != nil ||
			opts.DesiredStateConfig.ReadinessProbe != nil ||
			opts.DesiredStateConfig.LivenessProbe != nil ||
			cfg.UsesCanonicalVolumes()
	}

	if len(m.Machine) > 0 {
		hostnameSet := make(map[string]bool)
		for _, machineName := range m.Machine {
			machine, err := api.GetMachineByName(machineName)
			if err != nil {
				return deploypkg.DeploymentOptions{}, utils.NewError(fmt.Sprintf("failed to get machine by name: %s", err.Error()), nil)
			}
			if !machine.Monetized && machine.OwnerID.String() != satuskyctx.GetUserID() {
				return deploypkg.DeploymentOptions{}, utils.NewError(fmt.Sprintf("machine %s is not owned by you", machineName), nil)
			}
			if !hostnameSet[machine.MachineID] {
				hostnameSet[machine.MachineID] = true
				opts.Hostnames = append(opts.Hostnames, machine.MachineID)
			}
		}
	}

	if m.VolumeSize != "" || m.VolumeMount != "" {
		opts.VolumeEnabled = true
		storageClass := m.VolumeStorageClass
		if storageClass == "" {
			storageClass = "ceph-block"
		}
		opts.Volume = &api.Volume{
			StorageSize:  m.VolumeSize,
			MountPath:    m.VolumeMount,
			StorageClass: storageClass,
		}
	}

	if m.Zone != "" {
		opts.Zone = m.Zone
	}

	if m.MachineTag != "" && len(m.Machine) == 0 {
		hostnames, err := resolveMachineTagExpr(m.MachineTag)
		if err != nil {
			return deploypkg.DeploymentOptions{}, err
		}
		opts.Hostnames = hostnames
		utils.PrintInfo("Resolved --machine-tag %q to %d owned machine(s)", m.MachineTag, len(hostnames))
	}

	if m.Multicluster {
		opts.MulticlusterEnabled = true
		opts.MulticlusterMode = m.MulticlusterMode
		opts.BackupEnabled = m.BackupEnabled
		opts.BackupSchedule = m.BackupSchedule
		opts.BackupRetention = m.BackupRetention
		opts.BackupPriorityCluster = m.BackupPriority
	}

	if m.Replicas > 0 {
		opts.Replicas = m.Replicas
	}

	if m.PDB {
		pdbCfg := &deploypkg.PDBConfig{
			Enabled: true,
			Type:    deploypkg.PDBConfigType(m.PDBType),
		}
		if m.PDBMinAvailable > 0 {
			val, err := api.SafeInt32(m.PDBMinAvailable)
			if err != nil {
				return deploypkg.DeploymentOptions{}, utils.NewError("invalid pdb-min-available value", err)
			}
			pdbCfg.MinAvailable = &val
		}
		if m.PDBPercent > 0 {
			val, err := api.SafeInt32(m.PDBPercent)
			if err != nil {
				return deploypkg.DeploymentOptions{}, utils.NewError("invalid pdb-percent value", err)
			}
			pdbCfg.Percent = &val
		}
		opts.PDBConfig = pdbCfg
	}

	if m.HPA {
		cpuTarget, err := api.SafeInt32(m.HPACPUCoreTarget)
		if err != nil {
			return deploypkg.DeploymentOptions{}, utils.NewError("invalid hpa-cpu-target value", err)
		}
		minReplicas, err := api.SafeInt32(m.HPAMinReplicas)
		if err != nil {
			return deploypkg.DeploymentOptions{}, utils.NewError("invalid hpa-min-replicas value", err)
		}
		maxReplicas, err := api.SafeInt32(m.HPAMaxReplicas)
		if err != nil {
			return deploypkg.DeploymentOptions{}, utils.NewError("invalid hpa-max-replicas value", err)
		}
		hpaCfg := &api.HPAConfig{
			Enabled:     true,
			MinReplicas: minReplicas,
			MaxReplicas: maxReplicas,
			CPUTarget:   &cpuTarget,
		}
		if m.HPAMemoryTarget > 0 {
			memTarget, err := api.SafeInt32(m.HPAMemoryTarget)
			if err != nil {
				return deploypkg.DeploymentOptions{}, utils.NewError("invalid hpa-memory-target value", err)
			}
			hpaCfg.MemoryTarget = &memTarget
		}
		opts.HPAConfig = hpaCfg
	}

	if m.VPA {
		opts.VPAConfig = &api.VPAConfig{
			Enabled:    true,
			UpdateMode: m.VPAMode,
			MinCPU:     m.VPAMinCPU,
			MaxCPU:     m.VPAMaxCPU,
			MinMemory:  m.VPAMinMemory,
			MaxMemory:  m.VPAMaxMemory,
		}
	}

	for _, v := range m.WaitFor {
		host, port, err := validator.ValidateWaitFor(v)
		if err != nil {
			return deploypkg.DeploymentOptions{}, err
		}
		opts.WaitFor = append(opts.WaitFor, api.WaitFor{Host: host, Port: port})
	}

	opts.Strategy = m.Strategy
	opts.RollingMaxSurge = m.RollingMaxSurge
	opts.RollingMaxUnavailable = m.RollingMaxUnavail
	opts.RollingFlagsExplicit = m.UserSetFlags["rolling-max-surge"] || m.UserSetFlags["rolling-max-unavailable"]
	switch opts.Strategy {
	case "rolling", "recreate":
	default:
		return deploypkg.DeploymentOptions{}, utils.NewError(fmt.Sprintf("invalid --strategy %q: must be 'rolling' or 'recreate'", opts.Strategy), nil)
	}

	return opts, nil
}

func deploymentDesiredStateConfig(cfg *config.ProjectConfig) api.DeploymentDesiredStateConfig {
	return api.DeploymentDesiredStateConfig{
		StartupProbe:    deploymentProbe(cfg.Checks.Startup),
		ReadinessProbe:  deploymentProbe(cfg.Checks.Readiness),
		LivenessProbe:   deploymentProbe(cfg.Checks.Liveness),
		RequiredSecrets: requiredSecretDeclarations(cfg.Secrets.Required),
	}
}

func requiredSecretDeclarations(keys []string) []api.DeploymentRequiredSecret {
	declarations := make([]api.DeploymentRequiredSecret, 0, len(keys))
	for _, key := range keys {
		declarations = append(declarations, api.DeploymentRequiredSecret{Key: key})
	}
	return declarations
}

func deploymentProbe(probe *config.ProbeConfig) *api.DeploymentProbe {
	if probe == nil {
		return nil
	}
	converted := &api.DeploymentProbe{
		InitialDelaySeconds: probe.InitialDelaySeconds,
		TimeoutSeconds:      probe.TimeoutSeconds,
		PeriodSeconds:       probe.PeriodSeconds,
		SuccessThreshold:    probe.SuccessThreshold,
		FailureThreshold:    probe.FailureThreshold,
	}
	if probe.HTTPGet != nil {
		converted.HTTPGet = &api.DeploymentHTTPGetProbe{Path: probe.HTTPGet.Path, Port: probe.HTTPGet.Port}
	}
	if probe.TCPSocket != nil {
		converted.TCPSocket = &api.DeploymentTCPSocketProbe{Port: probe.TCPSocket.Port}
	}
	if probe.Exec != nil {
		converted.Exec = &api.DeploymentExecProbe{Command: append([]string(nil), probe.Exec.Command...)}
	}
	return converted
}

func deploymentIntentVolumes(volumes []config.VolumeConfig) []api.DeploymentIntentVolume {
	converted := make([]api.DeploymentIntentVolume, 0, len(volumes))
	for _, volume := range volumes {
		converted = append(converted, api.DeploymentIntentVolume{
			VolumeName: volume.Name, ClaimName: volume.Claim, StorageClass: volume.StorageClass,
			StorageSize: volume.Size, MountPath: volume.Mount,
		})
	}
	return converted
}

func resolveMachineTagExpr(expr string) ([]string, error) {
	userID := satuskyctx.GetUserID()
	if userID == "" {
		return nil, utils.NewError("not authenticated — run '1ctl auth login' first", nil)
	}
	userUUID, err := api.ParseUUID(userID)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("invalid user ID in context: %s", err.Error()), nil)
	}
	machines, err := api.GetMachinesByOwnerID(userUUID)
	if err != nil {
		return nil, utils.NewError(fmt.Sprintf("failed to list owned machines: %s", err.Error()), nil)
	}
	if len(machines) == 0 {
		return nil, utils.NewError("no owned machines found — register a machine before using --machine-tag", nil)
	}

	var hostnames []string
	for _, m := range machines {
		if m.Status != "online" {
			continue
		}
		labels, err := api.GetMachineLabels(m.MachineID)
		if err != nil {
			utils.PrintWarning("Could not read labels for machine %s: %s", m.MachineID, err.Error())
			continue
		}

		match, evalErr := deploypkg.EvaluateTagExpr(expr, labels)
		if evalErr != nil {
			return nil, utils.NewError(fmt.Sprintf("invalid tag expression: %s", evalErr.Error()), nil)
		}
		if match {
			hostnames = append(hostnames, m.MachineID)
		}
	}
	if len(hostnames) == 0 {
		return nil, utils.NewError(fmt.Sprintf("no online machines matched tag expression %q", expr), nil)
	}
	return hostnames, nil
}

// --- List / Get ---------------------------------------------------------

func handleListDeployments(ctx context.Context) error {
	namespace, err := satuskyctx.GetCurrentNamespaceOrError()
	if err != nil {
		return err
	}
	deployments, err := api.ListDeploymentsByNamespace(namespace)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to list deployments: %s", err.Error()), nil)
	}

	if utils.PrintListOrJSON(deployments, "No deployments found") {
		return nil
	}

	var domains map[string]string
	if utils.IsWideOutput() {
		domains = deploymentDomains()
	}

	headers, rows := deploymentListTable(deployments, domains, utils.IsWideOutput())
	utils.PrintTable(headers, rows)
	return nil
}

// deploymentDomains maps deployment ID to its ingress domain for the current
// namespace. One namespace-wide call rather than one lookup per deployment.
//
// A failure here is not fatal: the URL is an extra column on a listing that is
// otherwise complete, so the column renders as "-" and the listing still
// prints.
func deploymentDomains() map[string]string {
	ingresses, err := api.ListIngresses()
	if err != nil {
		utils.PrintWarning("Could not resolve application URLs: %s", err.Error())
		return nil
	}
	domains := make(map[string]string, len(ingresses))
	for _, ing := range ingresses {
		if ing.DomainName == "" {
			continue
		}
		domains[ing.DeploymentID.String()] = "https://" + ing.DomainName
	}
	return domains
}

// deploymentListTable renders the `app list` table. In wide mode it gains a URL
// column resolved from domains, which HOSTNAMES does not carry — that column is
// the machines a deployment is pinned to, and is empty for every deployment
// that was not machine-targeted.
func deploymentListTable(deployments []api.Deployment, domains map[string]string, wide bool) ([]string, [][]string) {
	headers := []string{"NAME", "DEPLOYMENT ID", "HOSTNAMES", "STATUS", "CREATED"}
	if wide {
		headers = []string{"NAME", "DEPLOYMENT ID", "URL", "HOSTNAMES", "STATUS", "CREATED"}
	}

	rows := make([][]string, 0, len(deployments))
	for _, d := range deployments {
		name := d.AppLabel
		if name == "" {
			name = "-"
		}
		row := []string{name, d.DeploymentID.String()}
		if wide {
			domain := domains[d.DeploymentID.String()]
			if domain == "" {
				domain = "-"
			}
			row = append(row, domain)
		}
		row = append(row,
			strings.Join(d.Hostnames, ", "),
			d.Status,
			api.FormatTimeAgo(d.CreatedAt),
		)
		rows = append(rows, row)
	}
	return headers, rows
}

func handleGetDeployment(ctx context.Context, in GetDeploymentInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	deployment, err := api.GetDeployment(deploymentID)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to get deployment: %s", err.Error()), nil)
	}

	if ingress, iErr := api.GetIngressByDeploymentID(deploymentID); iErr == nil && ingress != nil && ingress.DomainName != "" {
		deployment.Domain = "https://" + ingress.DomainName
	}

	if utils.TryPrintJSON(deployment) {
		return nil
	}

	utils.PrintHeader("Deployment Details")
	if deployment.MarketplaceAppName != "" {
		utils.PrintStatusLine("Application (from marketplace)", deployment.MarketplaceAppName)
	}
	utils.PrintStatusLine("Deployment ID", deployment.DeploymentID.String())
	utils.PrintStatusLine("Status", deployment.Status)
	if deployment.Domain != "" {
		utils.PrintStatusLine("URL", deployment.Domain)
	}
	utils.PrintStatusLine("Deployed to machines", strings.Join(deployment.Hostnames, ", "))
	utils.PrintStatusLine("Type", deployment.Type)
	utils.PrintStatusLine("Zone", deployment.Zone)
	version := "untagged"
	if parts := strings.SplitN(deployment.Image, ":", 2); len(parts) == 2 {
		version = parts[1]
	}
	utils.PrintStatusLine("Version", version)
	utils.PrintStatusLine("Port", fmt.Sprintf("%d", deployment.Port))
	utils.PrintStatusLine("CPU Request", deployment.CpuRequest)
	utils.PrintStatusLine("Memory Request", deployment.MemoryRequest)
	utils.PrintStatusLine("Memory Limit", deployment.MemoryLimit)
	utils.PrintStatusLine("Created", api.FormatTimeAgo(deployment.CreatedAt))
	utils.PrintStatusLine("Last Updated", api.FormatTimeAgo(deployment.UpdatedAt))
	return nil
}

// --- Status -------------------------------------------------------------

func handleDeploymentStatus(ctx context.Context, in StatusInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}

	deployment, err := api.GetDeployment(deploymentID)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to get deployment details: %s", err.Error()), nil)
	}

	mode, err := api.ValidateDeploymentWaitMode(in.WaitMode)
	if err != nil {
		return err
	}
	var status *api.DeploymentStatus
	if deployment.IsMarketplaceManaged() {
		// Marketplace deployments are reconciled through the canonical deployment
		// record. The legacy /deployments/status endpoint has no marketplace row.
		status = &api.DeploymentStatus{Status: deployment.Status}
	} else if in.Watch {
		if mode == api.DeploymentWaitModeWorkload {
			utils.PrintWarning("--wait-mode workload bypasses application verification; success only means the reconciled workload is available.")
		}
		status, err = api.WaitForDeploymentWithOptions(deploymentID, 5*time.Minute, api.DeploymentWaitOptions{
			Mode:       mode,
			Generation: deployment.DesiredGeneration,
		})
		if err != nil {
			return err
		}
	} else {
		status, err = api.GetDeploymentStatus(deploymentID)
		if err != nil {
			return utils.NewError(fmt.Sprintf("failed to get deployment status: %s", err.Error()), nil)
		}
	}
	if !in.Watch {
		if live, liveErr := api.GetLiveDeploymentStatus(deploymentID); liveErr == nil {
			status.ReplicaStatus = live.ReplicaStatus
			status.Readiness = live.Readiness
		} else if statusErr, ok := liveErr.(*api.HTTPStatusError); !ok || statusErr.StatusCode != http.StatusNotFound {
			return utils.NewError(fmt.Sprintf("failed to get live deployment readiness: %s", liveErr.Error()), nil)
		}
	}

	var ingress *api.Ingress
	var domainStatus *api.DomainStatusResponse
	if ing, ingErr := api.GetIngressByDeploymentID(deploymentID); ingErr == nil {
		ingress = ing
		if ing.DomainName != "" {
			if ds, dsErr := api.GetDomainStatus(ing.IngressID.String(), ing.DomainName, false); dsErr == nil {
				domainStatus = ds
			}
		}
	}

	details := struct {
		Deployment   *api.Deployment           `json:"deployment"`
		Status       *api.DeploymentStatus     `json:"status"`
		Ingress      *api.Ingress              `json:"ingress,omitempty"`
		DomainStatus *api.DomainStatusResponse `json:"domain_status,omitempty"`
	}{
		Deployment:   deployment,
		Status:       status,
		Ingress:      ingress,
		DomainStatus: domainStatus,
	}
	if utils.TryPrintJSON(details) {
		return nil
	}

	utils.PrintHeader("Deployment Status")
	utils.PrintStatusLine("App", deployment.AppLabel)
	utils.PrintStatusLine("Deployment ID", deployment.DeploymentID.String())
	utils.PrintStatusLine("Namespace", deployment.Namespace)
	if ingress != nil && ingress.DomainName != "" {
		utils.PrintStatusLine("URL", "https://"+ingress.DomainName)
	}
	utils.PrintStatusLine("Workload", status.WorkloadStatus())
	utils.PrintStatusLine("Application readiness", status.ApplicationReadinessText())
	if routeReadiness, observed := status.RouteReadinessText(); observed {
		utils.PrintStatusLine("Route readiness", routeReadiness)
	}
	if status.Message != "" {
		utils.PrintStatusLine("Message", status.Message)
	}
	utils.PrintStatusLine("Progress", fmt.Sprintf("%d%%", status.Progress))
	utils.PrintStatusLine("Image", deployment.Image)
	utils.PrintStatusLine("Replicas", fmt.Sprintf("%d desired", deployment.Replicas))
	utils.PrintStatusLine("Strategy", deploymentStrategyText(deployment.StrategyConfig))
	utils.PrintStatusLine("Environment", enabledText(deployment.EnvEnabled))
	utils.PrintStatusLine("Secrets", enabledText(deployment.SecretEnabled))
	utils.PrintStatusLine("Volume", enabledText(deployment.VolumeEnabled))
	if domainStatus != nil {
		utils.PrintStatusLine("Route", domainRouteText(domainStatus.Route))
		utils.PrintStatusLine("DNS", domainDNSText(domainStatus.DNS))
		if domainStatus.DNS.Condition != nil {
			utils.PrintStatusLine("DNS condition", domainDNSConditionText(*domainStatus.DNS.Condition))
		}
		utils.PrintStatusLine("TLS", domainTLSText(domainStatus.TLS))
	}
	utils.PrintStatusLine("Created", api.FormatTimeAgo(deployment.CreatedAt))
	utils.PrintStatusLine("Last Updated", api.FormatTimeAgo(deployment.UpdatedAt))
	return nil
}

// --- Destroy ------------------------------------------------------------

func handleDestroyDeployment(ctx context.Context, in DestroyInput) error {
	if utils.IsJSONOutput() && !in.Yes {
		return utils.NewError("JSON deletion requires --yes; inspect the deployment before confirming deletion", nil)
	}
	if in.PurgeRetained && in.RetainVolumes {
		return utils.NewError("--purge-retained conflicts with --retain-volumes", nil)
	}
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}

	// Delete means delete. Volumes go with the app unless --retain-volumes says
	// otherwise, because an app deleted from the CLI leaving 10Gi of bound
	// storage behind is invisible: nothing lists it and, once the deployment
	// record is gone, no command can reach it.
	purgeRetained := in.PurgeRetainedResources()

	if purgeRetained {
		deployment, getErr := api.GetDeployment(deploymentID)
		if getErr != nil {
			return utils.NewError(fmt.Sprintf("failed to verify deployment source: %s", getErr.Error()), nil)
		}
		if !deployment.IsMarketplaceManaged() {
			// The backend only supports purging for marketplace-managed
			// deployments. An explicit request must still fail loudly; the
			// default must not turn every generic delete into an error.
			if in.PurgeExplicit {
				return utils.NewError("--purge-retained is only supported for marketplace-managed deployments; generic deployments must retain their resources", nil)
			}
			if utils.IsJSONOutput() {
				fmt.Fprintln(os.Stderr, "Retained resources are kept: purging is only supported for marketplace-managed deployments.")
			} else {
				utils.PrintWarning("Retained resources are kept: purging is only supported for marketplace-managed deployments.")
			}
			purgeRetained = false
		}
	}

	preview, pErr := previewDeletion(deploymentID, purgeRetained)
	if utils.IsJSONOutput() {
		if pErr == nil {
			fmt.Fprintln(os.Stderr, strings.Join(preview, "\n"))
		} else {
			fmt.Fprintln(os.Stderr, "Could not preview deletion resources.")
		}
	} else if pErr == nil {
		fmt.Println(strings.Join(preview, "\n"))
		fmt.Println()
	} else {
		utils.PrintWarning("Could not preview resources: %s", pErr.Error())
	}

	confirmation := "This will permanently destroy the deployment and all its associated resources."
	if purgeRetained {
		confirmation += " Persistent volumes and the data in them are deleted too and cannot be recovered (pass --retain-volumes to keep them)."
	}
	if !utils.Confirm(confirmation, in.Yes) {
		fmt.Println("Aborted.")
		return nil
	}

	if !utils.IsJSONOutput() {
		utils.PrintInfo("Requesting deletion of deployment %s...", deploymentID)
	}
	operation, err := api.DeleteDeployment(deploymentID, purgeRetained)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to delete deployment: %s", err.Error()), nil)
	}

	if in.NoWait {
		printDeploymentDeletionOperation(operation)
		if operation.IsTerminal() && !operation.IsSuccessful() {
			return utils.NewError(fmt.Sprintf("deployment deletion failed: %s", deletionLifecycleError(operation)), nil)
		}
		return nil
	}

	final, waitErr := api.WaitForDeploymentDeletion(operation, 5*time.Minute)
	if final != nil {
		printDeploymentDeletionOperation(final)
	}
	if waitErr != nil {
		var deletionFailure *api.DeploymentDeletionFailureError
		if errors.As(waitErr, &deletionFailure) {
			return utils.NewError(fmt.Sprintf("deployment deletion failed: %s", deletionLifecycleError(deletionFailure.Operation)), nil)
		}
		return utils.NewError(fmt.Sprintf("deployment deletion did not complete: %s", waitErr.Error()), nil)
	}
	if !final.IsSuccessful() {
		return utils.NewError(fmt.Sprintf("deployment deletion failed: %s", deletionLifecycleError(final)), nil)
	}
	return nil
}

func printDeploymentDeletionOperation(operation *api.DeploymentDeletionOperation) {
	if utils.TryPrintJSON(operation) {
		return
	}
	if !operation.IsTerminal() {
		utils.PrintInfo("Deletion accepted; waiting for backend convergence.")
	}
	utils.PrintHeader("Deployment Deletion")
	utils.PrintStatusLine("Operation ID", operation.OperationID)
	utils.PrintStatusLine("Deployment ID", operation.DeploymentID)
	utils.PrintStatusLine("Status URL", operation.StatusURL)
	utils.PrintStatusLine("Purge retained", fmt.Sprintf("%t", operation.PurgeRetained))
	utils.PrintStatusLine("Status", operation.Status)
	state := operation.State
	if state == "" {
		state = operation.Lifecycle.State
	}
	if state == "" {
		state = operation.Status
	}
	utils.PrintStatusLine("State", state)
	utils.PrintStatusLine("Terminal", fmt.Sprintf("%t", operation.IsTerminal()))
	if operation.RemediationCode != "" {
		utils.PrintStatusLine("Remediation code", operation.RemediationCode)
	}
	if operation.RemediationDetail != "" {
		utils.PrintStatusLine("Remediation", operation.RemediationDetail)
	}
	if operation.Lifecycle.ErrorCode != "" {
		utils.PrintStatusLine("Error code", operation.Lifecycle.ErrorCode)
	}
	if operation.Lifecycle.ErrorMessage != "" {
		utils.PrintStatusLine("Error message", operation.Lifecycle.ErrorMessage)
	} else if operation.Lifecycle.Message != "" {
		utils.PrintStatusLine("Message", operation.Lifecycle.Message)
	}
	if len(operation.RetainedResources) > 0 {
		utils.PrintHeader("Retained Resources")
		rows := make([][]string, 0, len(operation.RetainedResources))
		for _, resource := range operation.RetainedResources {
			rows = append(rows, []string{resource.ResourceClass, resource.Kind, resource.Resource, resource.Namespace, resource.Name})
		}
		utils.PrintTable([]string{"CLASS", "KIND", "RESOURCE", "NAMESPACE", "NAME"}, rows)
	}
}

func deletionLifecycleError(operation *api.DeploymentDeletionOperation) string {
	if operation.RemediationDetail != "" {
		if operation.RemediationCode != "" {
			return fmt.Sprintf("%s: %s", operation.RemediationCode, operation.RemediationDetail)
		}
		return operation.RemediationDetail
	}
	if operation.RemediationCode != "" {
		return operation.RemediationCode
	}
	if message := operation.Lifecycle.ErrorText(); message != "" {
		return message
	}
	if operation.Lifecycle.State != "" {
		return operation.Lifecycle.State
	}
	return operation.Status
}

// previewDeletion lists what the delete will take. purgeRetained decides which
// side of the list the volumes fall on, and they are always named: the volumes
// were absent from this preview entirely, so a caller was never told that
// deleting an app left its storage behind, still billed and unreachable.
func previewDeletion(deploymentID string, purgeRetained bool) ([]string, error) {
	var lines []string
	var retainedLines []string
	dep, err := api.GetDeployment(deploymentID)
	if err != nil {
		return nil, err
	}
	lines = append(lines, fmt.Sprintf("App: %s (ID: %s)", dep.AppLabel, deploymentID))
	lines = append(lines, "")
	lines = append(lines, "Resources that will be deleted:")

	ing, err := api.GetIngressByDeploymentID(deploymentID)
	if err == nil && ing != nil {
		domainDisplay := ing.DomainName
		if domainDisplay == "" {
			domainDisplay = "(no domain attached)"
		}
		lines = append(lines, fmt.Sprintf("  • Ingress  — %s", domainDisplay))
	}

	volumes, err := api.GetDeploymentVolumeLifecycleStatuses(deploymentID)
	if err == nil {
		for _, v := range volumes {
			if purgeRetained {
				lines = append(lines, fmt.Sprintf(
					"  • Volume   — %s (%s) AND ITS DATA", v.Volume.ClaimName, v.Volume.StorageSize))
				continue
			}
			retainedLines = append(retainedLines, fmt.Sprintf(
				"  • Volume   — %s (%s)", v.Volume.ClaimName, v.Volume.StorageSize))
		}
	}

	services, err := api.ListServices()
	if err == nil {
		for _, s := range services {
			if s.DeploymentID.String() == deploymentID {
				lines = append(lines, fmt.Sprintf("  • Service  — %s (port: %d)", s.ServiceName, s.Port))
			}
		}
	}

	if len(lines) == 3 {
		lines = append(lines, "  (no additional resources found)")
	}

	// Anything surviving the delete is named too. Storage that outlives its app
	// is still billed, and after the deployment record is gone no command can
	// reach it -- so silence here is the expensive kind.
	if len(retainedLines) > 0 {
		lines = append(lines, "")
		lines = append(lines, "Resources that will be KEPT (--retain-volumes):")
		lines = append(lines, retainedLines...)
	}
	return lines, nil
}

// --- Restart / Releases / Rollback / Open / Scale -----------------------

func handleRestartDeployment(ctx context.Context, in DeployRefInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	utils.PrintInfo("Initiating rolling restart for deployment %s...", deploymentID)
	if err := api.RestartDeployment(deploymentID, uuid.NewString()); err != nil {
		return utils.NewError(fmt.Sprintf("failed to restart: %s", err.Error()), nil)
	}
	utils.PrintSuccess("Rolling restart initiated.")
	utils.PrintInfo("Use '1ctl app status %s' to monitor progress.", in.App)
	return nil
}

func handleListReleases(ctx context.Context, in DeployRefInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	versions, err := api.ListDeploymentVersions(deploymentID)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to list releases: %s", err.Error()), nil)
	}
	if utils.PrintListOrJSON(versions, "No releases found") {
		return nil
	}
	headers := []string{"VERSION", "IMAGE", "STATUS", "DEPLOYED"}
	rows := make([][]string, 0, len(versions))
	for _, v := range versions {
		rows = append(rows, []string{
			fmt.Sprintf("%d", v.VersionNumber),
			v.Image,
			v.Status,
			api.FormatTimeAgo(v.DeployedAt),
		})
	}
	utils.PrintTable(headers, rows)
	return nil
}

func handleRollback(ctx context.Context, in RollbackInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	version := in.Version
	if version == 0 {
		versions, err := api.ListDeploymentVersions(deploymentID)
		if err != nil {
			return utils.NewError(fmt.Sprintf("failed to fetch releases: %s", err.Error()), nil)
		}
		if len(versions) < 2 {
			return utils.NewError("no previous release to roll back to", nil)
		}
		version = versions[1].VersionNumber
	}

	if !utils.Confirm(fmt.Sprintf("Roll back deployment %s to version %d?", deploymentID, version), in.Yes) {
		fmt.Println("Aborted.")
		return nil
	}

	if err := api.RollbackDeployment(deploymentID, version, uuid.NewString()); err != nil {
		return utils.NewError(fmt.Sprintf("rollback failed: %s", err.Error()), nil)
	}
	utils.PrintSuccess("Rollback to version %d initiated", version)
	utils.PrintInfo("Use '1ctl app status %s' to monitor progress.", in.App)
	return nil
}

func handleOpenDeployment(ctx context.Context, in DeployRefInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	ing, err := api.GetIngressByDeploymentID(deploymentID)
	if err != nil || ing == nil || ing.DomainName == "" {
		return utils.NewError(fmt.Sprintf("no domain attached to deployment %s — use '1ctl domains add' first", deploymentID), nil)
	}
	url := "https://" + ing.DomainName
	utils.PrintInfo("Opening %s", url)
	if err := deploypkg.OpenBrowser(url); err != nil {
		utils.PrintWarning("Could not open browser: %s", err.Error())
		utils.PrintInfo("URL: %s", url)
	}
	return nil
}

func handleScaleDeployment(ctx context.Context, in ScaleInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	replicas, err := api.SafeInt32(in.Replicas)
	if err != nil {
		return utils.NewError("invalid --replicas value", err)
	}
	if replicas < 1 {
		return utils.NewError("--replicas must be >= 1", nil)
	}
	if replicas > 4 {
		return utils.NewError("--replicas must be <= 4", nil)
	}

	current, err := api.GetDeployment(deploymentID)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to fetch deployment: %s", err.Error()), nil)
	}
	if current.HPAConfig != nil && current.HPAConfig.Enabled {
		return utils.NewError(fmt.Sprintf("deployment %s is managed by HPA — adjust --hpa-min-replicas / --hpa-max-replicas instead", deploymentID), nil)
	}
	if current.VPAConfig != nil && current.VPAConfig.Enabled {
		return utils.NewError(fmt.Sprintf("deployment %s is managed by VPA", deploymentID), nil)
	}
	if current.Replicas == replicas {
		utils.PrintInfo("Deployment %s already at %d replicas — no change.", deploymentID, replicas)
		return nil
	}
	accepted, err := submitScaleDeployment(deploymentID, replicas, current.DesiredGeneration, uuid.NewString(), api.ScaleDeployment)
	if err != nil {
		return utils.NewError(fmt.Sprintf("failed to scale deployment: %s", err.Error()), nil)
	}
	utils.PrintSuccess("Scaled deployment %s to %d replicas (generation %d accepted)", deploymentID, replicas, accepted.DesiredGeneration)
	return nil
}

func submitScaleDeployment(
	deploymentID string,
	replicas int32,
	currentGeneration int64,
	requestID string,
	scale func(string, int32, string) (*api.DeploymentScaleAccepted, error),
) (*api.DeploymentScaleAccepted, error) {
	accepted, err := scale(deploymentID, replicas, requestID)
	if err != nil {
		return nil, err
	}
	if accepted == nil || accepted.Data.DeploymentID != deploymentID || accepted.Data.Replicas != replicas {
		return nil, errors.New("backend returned a mismatched scale acceptance")
	}
	if accepted.DesiredGeneration <= currentGeneration {
		return nil, errors.New("backend did not accept a new deployment generation")
	}
	return accepted, nil
}

// --- Display helpers ----------------------------------------------------

func deploymentStrategyText(strategy *api.DeploymentStrategyConfig) string {
	if strategy == nil {
		return "default"
	}
	if strategy.Rolling == nil {
		return string(strategy.Type)
	}
	return fmt.Sprintf("%s (maxSurge=%s, maxUnavailable=%s)",
		strategy.Type,
		strategy.Rolling.MaxSurge,
		strategy.Rolling.MaxUnavailable,
	)
}

func enabledText(enabled bool) string {
	if enabled {
		return "attached"
	}
	return "not attached"
}

var environmentVariableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func parseEnvVars(envVars []string) ([]api.KeyValuePair, error) {
	var keyValues []api.KeyValuePair
	for _, env := range envVars {
		parts := strings.SplitN(env, "=", 2)
		if len(parts) != 2 || !environmentVariableName.MatchString(parts[0]) {
			return nil, utils.NewError(fmt.Sprintf("invalid environment variable %q: expected KEY=VALUE", env), nil)
		}
		keyValues = append(keyValues, api.KeyValuePair{Key: parts[0], Value: parts[1]})
	}
	return keyValues, nil
}

func validateRollingValue(name, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	percent := strings.HasSuffix(value, "%")
	if percent {
		value = strings.TrimSuffix(value, "%")
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < 0 || (percent && number > 100) {
		return utils.NewError(fmt.Sprintf("%s must be a non-negative integer or percentage from 0%% to 100%%", name), nil)
	}
	return nil
}

func domainRouteText(status api.DomainRouteStatus) string {
	if !status.Attached {
		if status.Message != "" {
			return "not attached: " + status.Message
		}
		return "not attached"
	}
	if status.ResourceKind == "" && status.ResourceName == "" {
		return "attached"
	}
	return fmt.Sprintf("attached to %s/%s", status.ResourceKind, status.ResourceName)
}

func domainDNSText(status api.DNSStatusResponse) string {
	parts := []string{string(status.Status)}
	if len(status.ResolvedIPs) > 0 {
		parts = append(parts, "resolved "+strings.Join(status.ResolvedIPs, ", "))
	}
	if status.ExpectedIP != "" {
		parts = append(parts, "expected "+status.ExpectedIP)
	}
	if status.Message != "" {
		parts = append(parts, status.Message)
	}
	return strings.Join(parts, " - ")
}

func domainDNSConditionText(condition api.DNSCondition) string {
	parts := []string{string(condition.Status)}
	if condition.Code != "" {
		parts = append(parts, condition.Code)
	}
	if condition.CheckedAt != nil {
		parts = append(parts, "checked "+condition.CheckedAt.Format(time.RFC3339))
	}
	if condition.ObservedAt != nil {
		parts = append(parts, "observed "+condition.ObservedAt.Format(time.RFC3339))
	}
	return strings.Join(parts, " - ")
}

func domainTLSText(status api.TLSStatusResponse) string {
	if status.Status == "" {
		return "unknown"
	}
	if status.ExpiresAt != nil {
		return fmt.Sprintf("%s, expires %s", status.Status, status.ExpiresAt.Format("2006-01-02"))
	}
	if status.Message != "" {
		return fmt.Sprintf("%s - %s", status.Message, status.Status)
	}
	return string(status.Status)
}

func handlePublicAccess(_ context.Context, in PublicAccessInput) error {
	deploymentID, err := deploypkg.ResolveDeploymentID(in.DeploymentID, in.App, in.Config)
	if err != nil {
		return err
	}
	if err := api.SetMarketplacePublicAccess(deploymentID, in.Enabled); err != nil {
		return utils.NewError(fmt.Sprintf("failed to change public access: %s", err.Error()), nil)
	}
	if in.Enabled {
		utils.PrintSuccess("Public access enabled for %s. The public address appears in '1ctl marketplace outputs' once applied.", deploymentID)
	} else {
		utils.PrintSuccess("Public access disabled for %s. Outputs now show the in-cluster address once applied.", deploymentID)
	}
	return nil
}
