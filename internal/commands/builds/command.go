// Package builds defines the "1ctl builds" command tree for looking up cloud
// builds that "1ctl deploy" started, including ones without an app yet.
package builds

import (
	"context"

	"github.com/urfave/cli/v3"
)

const (
	flagFollow = "follow"
	flagApp    = "app"
	flagLimit  = "limit"

	defaultListLimit = 20
	maxListLimit     = 100
)

// Command returns the root builds command tree.
func Command() *cli.Command {
	return &cli.Command{
		Name:    "builds",
		Aliases: []string{"build"},
		Usage:   "List cloud builds, or inspect one by ID",
		Description: "The build ID is printed by '1ctl deploy' as soon as the build is queued.\n" +
			"A build is visible only to the user and organization that started it.",
		Commands: []*cli.Command{
			buildsListCommand(),
			buildsStatusCommand(),
			buildsLogsCommand(),
		},
	}
}

func buildsListCommand() *cli.Command {
	var (
		app   string
		limit int
	)
	return &cli.Command{
		Name:  "list",
		Usage: "List your newest builds in the active organization",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagApp, Usage: "Only builds of this app", Destination: &app},
			&cli.IntFlag{Name: flagLimit, Usage: "Number of builds to show (1-100)", Value: defaultListLimit, Destination: &limit},
		},
		Action: func(_ context.Context, _ *cli.Command) error {
			return handleBuildList(app, limit)
		},
	}
}

func buildsStatusCommand() *cli.Command {
	return &cli.Command{
		Name:      "status",
		Usage:     "Show the state, image and error of a build",
		ArgsUsage: "<build-id>",
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 1 {
				return cli.ShowSubcommandHelp(cmd)
			}
			return handleBuildStatus(cmd.Args().First())
		},
	}
}

func buildsLogsCommand() *cli.Command {
	var follow bool
	return &cli.Command{
		Name:      "logs",
		Usage:     "Show the log of a build",
		ArgsUsage: "<build-id>",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:        flagFollow,
				Aliases:     []string{"f"},
				Usage:       "Keep printing new lines until the build ends; exits non-zero if it fails",
				Destination: &follow,
			},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 1 {
				return cli.ShowSubcommandHelp(cmd)
			}
			return handleBuildLogs(cmd.Args().First(), follow)
		},
	}
}
