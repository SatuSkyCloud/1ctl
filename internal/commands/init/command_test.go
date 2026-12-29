package init

import (
	"context"
	"os"
	"reflect"
	"testing"

	"1ctl/internal/config"

	"github.com/urfave/cli/v3"
)

func TestFlagsHaveDestination(t *testing.T) {
	walkCommands(Command(), func(cmd *cli.Command) {
		for _, f := range cmd.Flags {
			if !isRequired(f) {
				continue
			}
			if hasNilDestination(f) {
				t.Errorf("command %q: required flag %q has no Destination — value will be lost", cmd.Name, flagName(f))
			}
		}
	})
}

func TestValidateInitArgs(t *testing.T) {
	if err := validateInitArgs(0); err != nil {
		t.Fatal(err)
	}
	if err := validateInitArgs(1); err == nil {
		t.Fatal("expected positional argument rejection")
	}
}

func TestInitCarriesBuildInputsIntoANamedConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	source := `
[app]
name = "demo"
[build.args]
API_URL = "https://example.com/?a=1&b=\"2\""
[build.secrets]
"npm.token" = { env = "NPM_TOKEN" }
npmrc = { file = "../npmrc" }
`
	if err := os.WriteFile(config.DefaultConfigFile, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if err := handleInit(context.Background(), initInput{Config: "staging"}); err != nil {
		t.Fatalf("handleInit() error = %v", err)
	}
	base, err := config.LoadConfig("satusky.toml")
	if err != nil {
		t.Fatal(err)
	}
	staging, err := config.LoadConfig("staging")
	if err != nil {
		t.Fatalf("the generated file must load: %v", err)
	}
	if !reflect.DeepEqual(staging.Build.Args, base.Build.Args) || !reflect.DeepEqual(staging.Build.Secrets, base.Build.Secrets) {
		t.Fatalf("build inputs = %v %v, want %v %v", staging.Build.Args, staging.Build.Secrets, base.Build.Args, base.Build.Secrets)
	}
}

func TestInitWithoutBuildInputsWritesALoadableConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := handleInit(context.Background(), initInput{}); err != nil {
		t.Fatalf("handleInit() error = %v", err)
	}
	cfg, err := config.LoadConfig("")
	if err != nil {
		t.Fatalf("the generated file must load: %v", err)
	}
	if len(cfg.Build.Args) != 0 || len(cfg.Build.Secrets) != 0 {
		t.Fatalf("examples must stay commented out: %+v", cfg.Build)
	}
}

func walkCommands(cmd *cli.Command, fn func(*cli.Command)) {
	fn(cmd)
	for _, sub := range cmd.Commands {
		walkCommands(sub, fn)
	}
}

func isRequired(f cli.Flag) bool {
	return reflect.ValueOf(f).Elem().FieldByName("Required").Bool()
}

func hasNilDestination(f cli.Flag) bool {
	dest := reflect.ValueOf(f).Elem().FieldByName("Destination")
	if !dest.IsValid() {
		return true
	}
	return dest.IsNil()
}

func flagName(f cli.Flag) string {
	return reflect.ValueOf(f).Elem().FieldByName("Name").String()
}
