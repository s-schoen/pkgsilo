package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"pkgsilo/core/config"
)

// newRootCommand returns the command pkgsilo, which starts the server, with its subcommands. It leaves printing the
// error to its caller.
func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:               "pkgsilo",
		Short:             "Self-hosted APT and DNF repositories",
		Long:              "Starts the pkgsilo server, which is configured by environment variables.",
		Version:           version,
		Args:              cobra.NoArgs,
		SilenceErrors:     true,
		SilenceUsage:      true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			return runServer(cmd.Context(), cfg, cmd.ErrOrStderr())
		},
	}
	cmd.AddCommand(newIdentityCommand(), newMigrateCommand())

	return cmd
}
