package config

import (
	"testing"

	"github.com/BurntSushi/toml"
)

func TestVolumeGroupDecodesNumberAndString(t *testing.T) {
	for source, want := range map[string]VolumeGroup{
		`volume_group = 1000`: "1000", `volume_group = "1000"`: "1000",
		`volume_group = "off"`: "off", `name = "api"`: "",
	} {
		var app AppConfig
		if _, err := toml.Decode(source, &app); err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if app.VolumeGroup != want {
			t.Errorf("%s: got %q, want %q", source, app.VolumeGroup, want)
		}
	}
	var app AppConfig
	if _, err := toml.Decode(`volume_group = true`, &app); err == nil {
		t.Error("a boolean must be refused")
	}
}

func TestValidateVolumeGroup(t *testing.T) {
	for _, value := range []string{"", "auto", "off", "1", "2147483647"} {
		if err := ValidateVolumeGroup(value); err != nil {
			t.Errorf("%q: %v", value, err)
		}
	}
	for _, value := range []string{"0", "-1", "node", "2147483648"} {
		if ValidateVolumeGroup(value) == nil {
			t.Errorf("%q must be refused", value)
		}
	}
}
