package postgres

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"1ctl/internal/api"
	"1ctl/internal/utils"

	"github.com/urfave/cli/v3"
)

func postgresExtensionsCommand() *cli.Command {
	return &cli.Command{
		Name:    "extensions",
		Aliases: []string{"ext"},
		Usage:   "Show, enable or disable Postgres extensions per database",
		Commands: []*cli.Command{
			postgresExtensionsListCommand(),
			postgresExtensionsSetCommand("enable", "Enable an allowed extension in one database", true),
			postgresExtensionsSetCommand("disable", "Disable an extension; it fails while tables still use it", false),
		},
	}
}

func postgresExtensionsListCommand() *cli.Command {
	var database string
	return &cli.Command{
		Name:      "list",
		Usage:     "List extensions per database",
		ArgsUsage: "<cluster>",
		Flags:     []cli.Flag{optionalStringFlag(flagDatabase, "Show only this database", &database, "")},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 1 {
				return cli.ShowSubcommandHelp(cmd)
			}
			return handlePostgresExtensionsList(cmd.Args().First(), database)
		},
	}
}

func postgresExtensionsSetCommand(name, usage string, enabled bool) *cli.Command {
	var database string
	return &cli.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "<cluster> <extension>",
		Flags:     []cli.Flag{optionalStringFlag(flagDatabase, "Database to change (needed when the cluster has more than one)", &database, "")},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 2 {
				return cli.ShowSubcommandHelp(cmd)
			}
			return handlePostgresExtensionSet(cmd.Args().Get(0), database, cmd.Args().Get(1), enabled)
		},
	}
}

func handlePostgresExtensionsList(cluster, database string) error {
	storageID, err := resolvePostgresStorageID(cluster)
	if err != nil {
		return err
	}
	view, err := api.GetPostgresExtensions(storageID)
	if err != nil {
		return fmt.Errorf("failed to list extensions: %w", err)
	}
	if database != "" {
		view.Databases = slices.DeleteFunc(view.Databases, func(db api.PostgresDatabaseExtensions) bool { return db.Name != database })
		if len(view.Databases) == 0 {
			return utils.NewError(fmt.Sprintf("database %q not found in this cluster", database), nil)
		}
	}
	if utils.TryPrintJSON(view) {
		return nil
	}
	rows := make([][]string, 0)
	for _, db := range view.Databases {
		rows = append(rows, extensionRows(db, view.SelfService)...)
	}
	utils.PrintTable([]string{"DATABASE", "EXTENSION", "STATUS", "VERSION"}, rows)
	for _, db := range view.Databases {
		if db.Error != "" {
			utils.PrintWarning("%s: could not read the extensions: %s", db.Name, db.Error)
		}
		if db.Object != nil && db.Object.Message != "" {
			utils.PrintWarning("%s: last change is %s: %s", db.Name, db.Object.State, db.Object.Message)
		}
	}
	if view.Truncated {
		utils.PrintWarning("The cluster has more databases than are shown here.")
	}
	utils.PrintInfo("Extensions that are not listed are not supported on this cluster.")
	return nil
}

// extensionRows lists the installed extensions first, then what can be added.
func extensionRows(db api.PostgresDatabaseExtensions, selfService []string) [][]string {
	rows, installed := [][]string{}, map[string]bool{}
	for _, extension := range db.Installed {
		installed[extension.Name] = true
		rows = append(rows, []string{db.Name, extension.Name, "installed", extension.InstalledVersion})
	}
	for _, extension := range db.Allowed {
		if installed[extension.Name] {
			continue
		}
		installed[extension.Name] = true
		status := "available, not enabled"
		switch {
		case !extension.Available:
			status = "not available in this Postgres image"
		case extension.Desired != nil && *extension.Desired:
			status = "enabling"
		}
		rows = append(rows, []string{db.Name, extension.Name, status, extension.DefaultVersion})
	}
	for _, name := range selfService {
		if !installed[name] {
			rows = append(rows, []string{db.Name, name, "available, run CREATE EXTENSION yourself", ""})
		}
	}
	return rows
}

func handlePostgresExtensionSet(cluster, database, name string, enabled bool) error {
	storageID, err := resolvePostgresStorageID(cluster)
	if err != nil {
		return err
	}
	if database == "" {
		view, viewErr := api.GetPostgresExtensions(storageID)
		if viewErr != nil {
			return fmt.Errorf("failed to list databases: %w", viewErr)
		}
		if database, err = onlyDatabase(view.Databases); err != nil {
			return err
		}
	}
	change, err := api.SetPostgresExtension(storageID, api.SetPostgresExtensionRequest{Database: database, Name: name, Enabled: enabled})
	if err != nil {
		return fmt.Errorf("failed to change extension %s: %w", name, err)
	}
	if utils.TryPrintJSON(change) {
		return nil
	}
	state := "on"
	if !enabled {
		state = "off"
	}
	if !change.Changed {
		utils.PrintInfo("Extension %s was already set to %s in database %s", name, state, database)
	} else {
		utils.PrintSuccess("Extension %s is set to %s in database %s. The platform applies it shortly, without a restart.", name, state, database)
	}
	utils.PrintInfo("Check the result: 1ctl postgres extensions list %s --database %s", cluster, database)
	return nil
}

// onlyDatabase returns the single database of a cluster. It never guesses
// between several, because the change is made in the database it names.
func onlyDatabase(databases []api.PostgresDatabaseExtensions) (string, error) {
	if len(databases) == 1 {
		return databases[0].Name, nil
	}
	names := make([]string, 0, len(databases))
	for _, db := range databases {
		names = append(names, db.Name)
	}
	return "", utils.NewError(fmt.Sprintf("pass --database, this cluster has %d databases: %s", len(names), strings.Join(names, ", ")), nil)
}
