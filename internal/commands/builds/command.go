// Package builds defines the "1ctl builds" command tree for looking up cloud
// builds that "1ctl deploy" started, including ones without an app yet.
package builds

import (
	"context"

	"github.com/urfave/cli/v3"
)

const flagFollow = "follow"

// Command returns the root builds command tree.
func Command() *cli.Command {
	return &cli.Command{
		Name:    "builds",
		Aliases: []string{"build"},
		Usage:   "Inspect a queued, running or finished cloud build by ID",
		Description: "The build ID is printed by '1ctl deploy' as soon as the build is queued.\n" +
			"A build is visible only to the user and organization that started it.",
		Commands: []*cli.Command{
			buildsStatusCommand(),
			buildsLogsCommand(),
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
