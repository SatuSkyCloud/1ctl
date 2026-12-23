package postgres

import (
	"reflect"
	"strings"
	"testing"

	"1ctl/internal/api"
)

// #158: installed, available but not enabled, and unavailable are three states.
func TestExtensionRowsSeparateTheStates(t *testing.T) {
	on := true
	db := api.PostgresDatabaseExtensions{
		Name:      "app",
		Installed: []api.PostgresExtension{{Name: "plpgsql", InstalledVersion: "1.0"}, {Name: "pg_trgm", InstalledVersion: "1.6"}},
		Allowed: []api.PostgresAllowedExtension{
			{Name: "vector", Available: true, DefaultVersion: "0.8.0"},
			{Name: "pending", Available: true, Desired: &on},
			{Name: "missing"},
		},
	}
	want := [][]string{
		{"app", "plpgsql", "installed", "1.0"},
		{"app", "pg_trgm", "installed", "1.6"},
		{"app", "vector", "available, not enabled", "0.8.0"},
		{"app", "pending", "enabling", ""},
		{"app", "missing", "not available in this Postgres image", ""},
		{"app", "citext", "available, run CREATE EXTENSION yourself", ""},
	}
	if got := extensionRows(db, []string{"pg_trgm", "citext"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %v\nwant   %v", got, want)
	}
}

func TestOnlyDatabaseNeverGuesses(t *testing.T) {
	if name, err := onlyDatabase([]api.PostgresDatabaseExtensions{{Name: "app"}}); err != nil || name != "app" {
		t.Fatalf("got %q, %v", name, err)
	}
	_, err := onlyDatabase([]api.PostgresDatabaseExtensions{{Name: "app"}, {Name: "jobs"}})
	if err == nil || !strings.Contains(err.Error(), "app, jobs") {
		t.Fatalf("error = %v, want both names", err)
	}
	if _, err := onlyDatabase(nil); err == nil {
		t.Fatal("no database must be an error")
	}
}
