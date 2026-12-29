package deploy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"1ctl/internal/config"
	"1ctl/internal/utils"
	"1ctl/internal/validator"

	"github.com/urfave/cli/v3"
)

// rawListFlag is a repeatable string flag that keeps each value whole. The
// library's own slice flag splits every value at commas, which would break
// "id=npm,env=NPM_TOKEN" and any build argument that contains a comma.
type rawListFlag = cli.FlagBase[[]string, cli.NoConfig, rawList]

type rawList struct{ values *[]string }

func (rawList) Create(initial []string, dest *[]string, _ cli.NoConfig) cli.Value {
	*dest = append([]string{}, initial...)
	return &rawList{values: dest}
}

func (rawList) ToString(values []string) string { return strings.Join(values, ", ") }

// Set never fails: the library repeats a rejected value in its error, and that
// value could be a secret. resolveBuildInputs validates instead.
func (l *rawList) Set(value string) error {
	*l.values = append(*l.values, value)
	return nil
}

func (l *rawList) Get() any { return *l.values }

func (l *rawList) String() string {
	if l.values == nil {
		return ""
	}
	return l.ToString(*l.values)
}

func optionalRawList(name, usage string, dest *[]string) *rawListFlag {
	return &rawListFlag{Name: name, Usage: usage, Destination: dest}
}

const buildSecretFlagForm = "id=<id>,env=<VAR> or id=<id>,src=<file>" // #nosec G101 -- help text, not a credential

// resolveBuildInputs merges the build arguments and secrets of satusky.toml
// with the flags (a flag wins over the same name) and reads their values.
// Errors never contain a value. They also leave out the variable name or path
// given for a secret, because a literal secret may have been put there by mistake.
func resolveBuildInputs(m mergedInput, cfg *config.ProjectConfig) (args, secrets map[string]string, err error) {
	if m.Image != "" {
		if len(m.BuildArgs) > 0 || len(m.BuildSecrets) > 0 {
			return nil, nil, utils.NewError("--build-arg and --build-secret have no effect with a pre-built image; remove them, or remove the image to build from source", nil)
		}
		return nil, nil, nil
	}

	args = map[string]string{}
	sources := map[string]config.BuildSecretSource{}
	if cfg != nil {
		for name, value := range cfg.Build.Args {
			args[name] = value
		}
		for id, source := range cfg.Build.Secrets {
			sources[id] = source
		}
	}

	flagArgs, err := parseBuildArgFlags(m.BuildArgs)
	if err != nil {
		return nil, nil, err
	}
	for name, value := range flagArgs {
		args[name] = value
	}
	flagSources, err := parseBuildSecretFlags(m.BuildSecrets)
	if err != nil {
		return nil, nil, err
	}
	for id, source := range flagSources {
		sources[id] = source
	}

	if len(sources) > validator.MaxBuildSecrets {
		return nil, nil, utils.NewError(fmt.Sprintf("too many build secrets: %d, the maximum is %d", len(sources), validator.MaxBuildSecrets), nil)
	}
	secrets = make(map[string]string, len(sources))
	for id, source := range sources {
		value, readErr := readBuildSecret(source)
		if readErr != nil {
			return nil, nil, utils.NewError(fmt.Sprintf("build secret %q: %s", id, readErr.Error()), nil)
		}
		secrets[id] = value
	}
	if err := validator.ValidateBuildInputs(args, secrets); err != nil {
		return nil, nil, utils.NewError(err.Error(), nil)
	}
	return args, secrets, nil
}

func parseBuildArgFlags(values []string) (map[string]string, error) {
	args := make(map[string]string, len(values))
	for _, raw := range values {
		name, value, hasValue := strings.Cut(raw, "=")
		if !validator.IsBuildArgName(name) {
			return nil, utils.NewError(fmt.Sprintf("invalid --build-arg name %q: use letters, digits and underscores, not starting with a digit (at most 128 characters)", name), nil)
		}
		if _, duplicate := args[name]; duplicate {
			return nil, utils.NewError(fmt.Sprintf("--build-arg %s is given more than once", name), nil)
		}
		if !hasValue {
			var found bool
			if value, found = os.LookupEnv(name); !found {
				return nil, utils.NewError(fmt.Sprintf("--build-arg %s has no value and the environment variable %s is not set; use --build-arg %s=<value> or set the variable", name, name, name), nil)
			}
		}
		args[name] = value
	}
	return args, nil
}

func parseBuildSecretFlags(values []string) (map[string]config.BuildSecretSource, error) {
	sources := make(map[string]config.BuildSecretSource, len(values))
	for index, raw := range values {
		id, source, ok := parseBuildSecretFlag(raw)
		if !ok {
			return nil, utils.NewError(fmt.Sprintf("--build-secret number %d is invalid: use %s; the secret value itself cannot be given on the command line", index+1, buildSecretFlagForm), nil)
		}
		if !validator.IsBuildSecretID(id) {
			return nil, utils.NewError(fmt.Sprintf("--build-secret number %d has an invalid id: use letters, digits, '_', '.' and '-', starting with a letter, digit or '_' (at most 128 characters)", index+1), nil)
		}
		if _, duplicate := sources[id]; duplicate {
			return nil, utils.NewError(fmt.Sprintf("--build-secret id %q is given more than once", id), nil)
		}
		sources[id] = source
	}
	return sources, nil
}

// parseBuildSecretFlag accepts exactly one id and exactly one of env and src.
func parseBuildSecretFlag(raw string) (string, config.BuildSecretSource, bool) {
	fields := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		key, value, found := strings.Cut(part, "=")
		if _, duplicate := fields[key]; !found || duplicate || value == "" {
			return "", config.BuildSecretSource{}, false
		}
		switch key {
		case "id", "env", "src":
			fields[key] = value
		default:
			return "", config.BuildSecretSource{}, false
		}
	}
	source := config.BuildSecretSource{Env: fields["env"], File: fields["src"]}
	return fields["id"], source, len(fields) == 2 && fields["id"] != ""
}

func readBuildSecret(source config.BuildSecretSource) (string, error) {
	if source.Env != "" {
		value, found := os.LookupEnv(source.Env)
		if !found {
			return "", errors.New("its environment variable is not set")
		}
		if value == "" {
			return "", errors.New("its environment variable is empty")
		}
		return value, nil
	}

	file, err := os.Open(source.File) // #nosec G304 -- the user names the file to send
	if err != nil {
		return "", secretFileError(err)
	}
	defer func() { _ = file.Close() }() //nolint:errcheck
	// One byte over the limit is enough for the size check to refuse the file.
	data, err := io.ReadAll(io.LimitReader(file, validator.MaxBuildInputBytes+1))
	if err != nil {
		return "", secretFileError(err)
	}
	if len(data) == 0 {
		return "", errors.New("its file is empty")
	}
	return string(data), nil
}

func secretFileError(err error) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return errors.New("its file does not exist (a relative path starts at the current directory)")
	case errors.Is(err, os.ErrPermission):
		return errors.New("no permission to read its file")
	default:
		return errors.New("its file cannot be read; check that it is a file and not a directory")
	}
}
