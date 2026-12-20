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
	cmd.AddCommand(newIdentityCreateCommand(), newIdentitySetPasswordCommand())

	return cmd
}

// newIdentityCreateCommand returns the command identity create, which creates an identity with a password.
func newIdentityCreateCommand() *cobra.Command {
	const displayNameFlag = "display-name"
	var (
		displayName   string
		admin         bool
		passwordStdin bool
	)
	cmd := &cobra.Command{
		Use:   "create <username>",
		Short: "Create an identity with a password",
		Long: "Creates an identity and asks for its password, or reads it from stdin with --" + passwordStdinFlag + ". " +
			"With --admin, the identity joins the group that the policy administrators grants everything. The group and " +
			"the policy are created if they are missing, and a policy that was edited is replaced.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := identityservice.IdentityInput{Username: args[0], DisplayName: displayName}
			if !cmd.Flags().Changed(displayNameFlag) {
				in.DisplayName = in.Username
			}

			return createIdentity(cmd, in, admin, passwordStdin)
		},
	}
	cmd.Flags().StringVar(&displayName, displayNameFlag, "", "the human-readable `name` (default: the username)")
	cmd.Flags().BoolVar(&admin, "admin", false, "make the identity an administrator, who may do everything")
	addPasswordStdinFlag(cmd, &passwordStdin)

	return cmd
}

// createIdentity creates the identity in with the password that cmd reads, as an administrator if admin is set, and
// prints that it did. Everything that can be checked without the password is checked before it's asked for.
func createIdentity(cmd *cobra.Command, in identityservice.IdentityInput, admin, passwordStdin bool) error {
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
		if admin {
			return createAdministrator(cmd, db, in, password)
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

// createAdministrator creates the identity in with the password as an administrator, and prints that it did. If that
// replaced the policy administrators, it prints the old source to stderr, since policies have no history.
func createAdministrator(cmd *cobra.Command, db *sqlx.DB, in identityservice.IdentityInput, password string) error {
	created, err := app.CreateAdministrator(cmd.Context(), db, in, password)
	if err != nil {
		return fmt.Errorf("create administrator %s: %w", in.Username, err)
	}

	// Before the result, so that a closed stdout can't lose the old source.
	if created.ReplacedSource != nil {
		_, err := fmt.Fprintf(cmd.ErrOrStderr(),
			"Replaced the policy administrators, which was edited or whose group is gone. Its old source was:\n\n%s\n",
			*created.ReplacedSource)
		if err != nil {
			return fmt.Errorf("print the replaced policy: %w", err)
		}
	}

	_, err = fmt.Fprintf(cmd.OutOrStdout(), "Created the identity %s in the group %q.\n", in.Username, created.GroupName)
	if err != nil {
		return fmt.Errorf("print the result: %w", err)
	}

	return nil
}

// newIdentitySetPasswordCommand returns the command identity set-password, which sets the password of an identity.
func newIdentitySetPasswordCommand() *cobra.Command {
	var passwordStdin bool
	cmd := &cobra.Command{
		Use:   "set-password <username>",
		Short: "Set the password of an identity and end its sessions",
		Long: "Asks for a new password of an identity, or reads it from stdin with --" + passwordStdinFlag + ". " +
			"It doesn't need the current password. Every session of the identity ends, but its API keys stay valid.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return setPassword(cmd, args[0], passwordStdin)
		},
	}
	addPasswordStdinFlag(cmd, &passwordStdin)

	return cmd
}

// setPassword sets the password of the identity with the username to the one that cmd reads, and prints that it did.
// It looks up the identity before it asks for the password.
func setPassword(cmd *cobra.Command, username string, passwordStdin bool) error {
	return withMigratedDatabase(cmd, func(db *sqlx.DB) error {
		identityID, err := app.FindIdentity(cmd.Context(), db, username)
		if err != nil {
			return fmt.Errorf("set password of identity %s: %w", username, err)
		}

		password, err := readNewPassword(cmd, passwordStdin)
		if err != nil {
			return err
		}
		if err := app.SetPassword(cmd.Context(), db, identityID, password); err != nil {
			return fmt.Errorf("set password of identity %s: %w", username, err)
		}

		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Set the password of the identity %s.\n", username); err != nil {
			return fmt.Errorf("print the result: %w", err)
		}

		return nil
	})
}
