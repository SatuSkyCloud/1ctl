package validator

import (
	"fmt"
	"regexp"
)

// Limits on build arguments and build secrets. The server enforces the same
// ones; checking here reports a problem before the build context is uploaded.
const (
	MaxBuildArgs           = 100
	MaxBuildSecrets        = 20
	MaxBuildInputBytes     = 64 * 1024
	MaxBuildInputsAllBytes = 256 * 1024
)

var (
	buildArgNamePattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	buildSecretIDPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
)

// IsBuildArgName reports whether name can be a build argument (ARG) name.
func IsBuildArgName(name string) bool { return buildArgNamePattern.MatchString(name) }

// IsBuildSecretID reports whether id can be a build secret id.
func IsBuildSecretID(id string) bool { return buildSecretIDPattern.MatchString(id) }

// ValidateBuildInputs checks the number and size of resolved build arguments
// and secrets. Its errors name the argument or secret and never hold a value.
func ValidateBuildInputs(args, secrets map[string]string) error {
	if len(args) > MaxBuildArgs {
		return fmt.Errorf("too many build arguments: %d, the maximum is %d", len(args), MaxBuildArgs)
	}
	if len(secrets) > MaxBuildSecrets {
		return fmt.Errorf("too many build secrets: %d, the maximum is %d", len(secrets), MaxBuildSecrets)
	}
	total := 0
	for name, value := range args {
		if len(value) > MaxBuildInputBytes {
			return fmt.Errorf("the value of build argument %q is larger than %d KiB", name, MaxBuildInputBytes/1024)
		}
		total += len(value)
	}
	for id, value := range secrets {
		if value == "" {
			return fmt.Errorf("the value of build secret %q is empty", id)
		}
		if len(value) > MaxBuildInputBytes {
			return fmt.Errorf("the value of build secret %q is larger than %d KiB", id, MaxBuildInputBytes/1024)
		}
		total += len(value)
	}
	if total > MaxBuildInputsAllBytes {
		return fmt.Errorf("build arguments and build secrets are larger than %d KiB in total", MaxBuildInputsAllBytes/1024)
	}
	return nil
}
