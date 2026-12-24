package config

import (
	"fmt"
	"strconv"
	"strings"
)

// maxVolumeGroup is the largest group id the platform accepts.
const maxVolumeGroup = 1<<31 - 1

// VolumeGroup is the [app].volume_group setting: the group that owns the app's
// volumes. Empty or "auto" lets the platform use the group the app runs as,
// "off" leaves the volumes alone, and a number names the group.
type VolumeGroup string

// UnmarshalTOML accepts a number as well as a string, so that both
// volume_group = 1000 and volume_group = "off" work.
func (g *VolumeGroup) UnmarshalTOML(value any) error {
	switch typed := value.(type) {
	case string:
		*g = VolumeGroup(typed)
	case int64:
		*g = VolumeGroup(strconv.FormatInt(typed, 10))
	default:
		return fmt.Errorf("volume_group must be \"auto\", \"off\" or a group id")
	}
	return nil
}

// ValidateVolumeGroup rejects a value the platform would refuse, before a build
// starts. Group 0 is the root group, which already owns a new volume.
func ValidateVolumeGroup(value string) error {
	switch strings.TrimSpace(value) {
	case "", "auto", "off":
		return nil
	}
	group, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || group <= 0 || group > maxVolumeGroup {
		return fmt.Errorf("volume group must be \"auto\", \"off\" or a group id from 1 to %d (got %q)", maxVolumeGroup, value)
	}
	return nil
}
