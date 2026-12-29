package deploy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"1ctl/internal/config"
	"1ctl/internal/validator"

	"github.com/urfave/cli/v3"
)

const testSecretValue = "s3cret-value"

// parseBuildFlags runs the real flag parser, so the tests cover its handling
// of commas and repeated flags.
func parseBuildFlags(t *testing.T, flags ...string) mergedInput {
	t.Helper()
	var in DeployInput
	cmd := &cli.Command{
		Name:   "deploy",
		Flags:  deployFlags(&in),
		Action: func(context.Context, *cli.Command) error { return nil },
	}
	if err := cmd.Run(context.Background(), append([]string{"deploy"}, flags...)); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	return mergedInput{DeployInput: in}
}

func TestResolveBuildInputsMergesFlagsOverConfig(t *testing.T) {
	t.Setenv("BUILD_TEST_ARG", "from-env")
	t.Setenv("BUILD_TEST_TOKEN", testSecretValue)
	file := filepath.Join(t.TempDir(), "npmrc")
	if err := os.WriteFile(file, []byte("line1\nline2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.ProjectConfig{Build: config.BuildConfig{
		Args: map[string]string{"KEEP": "file", "OVERRIDE": "file"},
		Secrets: map[string]config.BuildSecretSource{
			"npmrc": {File: file},
			// Overridden by the flag, so it must not be read.
			"token": {Env: "BUILD_TEST_UNSET"},
		},
	}}

	args, secrets, err := resolveBuildInputs(parseBuildFlags(t,
		"--build-arg", "OVERRIDE=a=1,b=2", "--build-arg", "BUILD_TEST_ARG", "--build-arg", "EMPTY=",
		"--build-secret", "id=token,env=BUILD_TEST_TOKEN",
		"--build-secret", "src="+file+",id=copy",
	), cfg)
	if err != nil {
		t.Fatalf("resolveBuildInputs() error = %v", err)
	}
	wantArgs := map[string]string{"KEEP": "file", "OVERRIDE": "a=1,b=2", "BUILD_TEST_ARG": "from-env", "EMPTY": ""}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("args = %q, want %q", args, wantArgs)
	}
	wantSecrets := map[string]string{"npmrc": "line1\nline2\n", "copy": "line1\nline2\n", "token": testSecretValue}
	if !reflect.DeepEqual(secrets, wantSecrets) {
		t.Errorf("secrets = %q, want %q", secrets, wantSecrets)
	}
}

func TestResolveBuildInputsErrorsNeverHoldASecret(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, size int) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	empty, limit, large := write("empty", 0), write("limit", validator.MaxBuildInputBytes), write("large", validator.MaxBuildInputBytes+1)
	t.Setenv("BUILD_TEST_EMPTY", "")
	t.Setenv("BUILD_TEST_TOKEN", testSecretValue)

	secretFlags := func(count int, source string) []string {
		var flags []string
		for i := range count {
			flags = append(flags, "--build-secret", fmt.Sprintf("id=s%d,%s", i, source))
		}
		return flags
	}
	var manyArgs []string
	for i := range validator.MaxBuildArgs + 1 {
		manyArgs = append(manyArgs, "--build-arg", fmt.Sprintf("A%d=1", i))
	}

	for _, tt := range []struct {
		name  string
		flags []string
		want  string
	}{
		{"arg name", []string{"--build-arg", "MY-ARG=1"}, `invalid --build-arg name "MY-ARG"`},
		{"arg without name", []string{"--build-arg", "=1"}, "invalid --build-arg name"},
		{"arg not in environment", []string{"--build-arg", "BUILD_TEST_UNSET"}, "BUILD_TEST_UNSET is not set"},
		{"arg twice", []string{"--build-arg", "A=1", "--build-arg", "A=2"}, "A is given more than once"},
		{"arg too large", []string{"--build-arg", "A=" + strings.Repeat("x", validator.MaxBuildInputBytes+1)}, `build argument "A" is larger than 64 KiB`},
		{"too many args", manyArgs, "too many build arguments: 101"},
		{"literal secret", []string{"--build-secret", testSecretValue}, "--build-secret number 1 is invalid"},
		{"literal secret after id", []string{"--build-secret", "token=" + testSecretValue}, "--build-secret number 1 is invalid"},
		{"literal secret value key", []string{"--build-secret", "id=token,value=" + testSecretValue}, "--build-secret number 1 is invalid"},
		{"literal secret as variable", []string{"--build-secret", "id=token,env=" + testSecretValue}, `build secret "token": its environment variable is not set`},
		{"literal secret as file", []string{"--build-secret", "id=token,src=" + testSecretValue}, `build secret "token": its file does not exist`},
		{"no source", []string{"--build-secret", "id=token"}, "is invalid"},
		{"no id", []string{"--build-secret", "env=A,src=b"}, "is invalid"},
		{"both sources", []string{"--build-secret", "id=token,env=A,src=b"}, "is invalid"},
		{"secret id", []string{"--build-secret", "id=a/b,env=BUILD_TEST_TOKEN"}, "number 1 has an invalid id"},
		{"secret twice", []string{"--build-secret", "id=a,env=X", "--build-secret", "id=a,env=Y"}, `"a" is given more than once`},
		{"empty variable", []string{"--build-secret", "id=a,env=BUILD_TEST_EMPTY"}, "environment variable is empty"},
		{"empty file", []string{"--build-secret", "id=a,src=" + empty}, "file is empty"},
		{"directory", []string{"--build-secret", "id=a,src=" + dir}, "cannot be read"},
		{"secret too large", []string{"--build-secret", "id=a,src=" + large}, `build secret "a" is larger than 64 KiB`},
		{"too many secrets", secretFlags(validator.MaxBuildSecrets+1, "env=BUILD_TEST_TOKEN"), "too many build secrets: 21"},
		{"total too large", append(secretFlags(4, "src="+limit), "--build-arg", "A=1"), "larger than 256 KiB in total"},
		{"pre-built image", []string{"--image", "example/api:v1", "--build-secret", "id=a,env=BUILD_TEST_TOKEN"}, "no effect with a pre-built image"},
		{"pre-built image and arg", []string{"--image", "example/api:v1", "--build-arg", "A=1"}, "no effect with a pre-built image"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := resolveBuildInputs(parseBuildFlags(t, tt.flags...), nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
			if strings.Contains(err.Error(), testSecretValue) {
				t.Fatalf("the error contains the secret value: %v", err)
			}
		})
	}

	if _, _, err := resolveBuildInputs(parseBuildFlags(t, secretFlags(4, "src="+limit)...), nil); err != nil {
		t.Fatalf("values exactly at the limits must pass: %v", err)
	}
}

// Deploying a pre-built image with a satusky.toml that also describes the
// build is normal, so the file's settings are skipped rather than refused.
func TestResolveBuildInputsSkipsConfigForPrebuiltImage(t *testing.T) {
	cfg := &config.ProjectConfig{Build: config.BuildConfig{
		Args:    map[string]string{"A": "1"},
		Secrets: map[string]config.BuildSecretSource{"token": {Env: "BUILD_TEST_UNSET"}},
	}}
	args, secrets, err := resolveBuildInputs(parseBuildFlags(t, "--image", "example/api:v1"), cfg)
	if err != nil || len(args) != 0 || len(secrets) != 0 {
		t.Fatalf("got %v %v %v, want nothing", args, len(secrets), err)
	}
}

// The options are prepared before deploypkg.Deploy packages or uploads anything.
func TestPrepareDeploymentOptionsResolvesBuildInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("Dockerfile", []byte("FROM scratch\nCMD [\"/app\"]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("satusky.staging.toml", []byte("[app]\nname = \"demo\"\n[build.secrets]\ntoken = { env = \"BUILD_TEST_UNSET\" }\n"), 0600); err != nil {
		t.Fatal(err)
	}

	in := parseBuildFlags(t, "--config", "satusky.staging.toml").DeployInput
	cfg, err := config.FindConfig(in.Config)
	if err != nil {
		t.Fatal(err)
	}
	_, err = prepareDeploymentOptions(mergeConfig(in, cfg), cfg)
	if err == nil || !strings.Contains(err.Error(), `build secret "token"`) {
		t.Fatalf("error = %v, want the missing variable reported", err)
	}

	t.Setenv("BUILD_TEST_UNSET", testSecretValue)
	opts, err := prepareDeploymentOptions(mergeConfig(in, cfg), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if opts.BuildSecrets["token"] != testSecretValue {
		t.Fatal("the secret did not reach the deployment options")
	}
}
