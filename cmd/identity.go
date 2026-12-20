package main

import (
	"fmt"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/jmoiron/sqlx"
	"github.com/spf13/cobra"

	"pkgsilo/app"
	identityservice "pkgsilo/feature/identity/service"
)

// newIdentityCommand returns the command identity, which prints its usage, with its subcommands.
func newIdentityCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "identity",
		Short: "Manage the identities that log in to pkgsilo",
		Long: "Manages the identities in the database at DATABASE_URL, also while the server runs. " +
			"Of the other environment variables, only ENV and LOG_LEVEL are read.",
		Args: cobra.NoArgs,
		// Without it, cobra prints the usage for an unknown argument too, and succeeds.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newIdentityCreateCommand())

	return cmd
}

// newIdentityCreateCommand returns the command identity create, which creates an identity with a password.
func newIdentityCreateCommand() *cobra.Command {
	const displayNameFlag = "display-name"
	var (
		displayName   string
		passwordStdin bool
	)
	cmd := &cobra.Command{
		Use:   "create <username>",
		Short: "Create an identity with a password",
		Long:  "Creates an identity and asks for its password, or reads it from stdin with --" + passwordStdinFlag + ".",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := identityservice.IdentityInput{Username: args[0], DisplayName: displayName}
			if !cmd.Flags().Changed(displayNameFlag) {
				in.DisplayName = in.Username
			}

			return createIdentity(cmd, in, passwordStdin)
		},
	}
	cmd.Flags().StringVar(&displayName, displayNameFlag, "", "the human-readable `name` (default: the username)")
	addPasswordStdinFlag(cmd, &passwordStdin)

	return cmd
}

// createIdentity creates the identity in with the password that cmd reads, and prints that it did. Everything that can
// be checked without the password is checked before it's asked for.
func createIdentity(cmd *cobra.Command, in identityservice.IdentityInput, passwordStdin bool) error {
	if err := validation.Validate(in.Username, identityservice.UsernameRules...); err != nil {
		return fmt.Errorf("invalid username: %w", err)
	}
	if err := validation.Validate(in.DisplayName, identityservice.DisplayNameRules...); err != nil {
		return fmt.Errorf("invalid display name: %w", err)
	}

	return withMigratedDatabase(cmd, func(db *sqlx.DB) error {
		if err := app.CheckUsernameFree(cmd.Context(), db, in.Username); err != nil {
			return fmt.Errorf("create identity %s: %w", in.Username, err)
		}

		password, err := readNewPassword(cmd, passwordStdin)
		if err != nil {
			return err
		}
		if err := app.CreateIdentity(cmd.Context(), db, in, password); err != nil {
			return fmt.Errorf("create identity %s: %w", in.Username, err)
		}

		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Created the identity %s.\n", in.Username); err != nil {
			return fmt.Errorf("print the result: %w", err)
		}

		return nil
	})
}
