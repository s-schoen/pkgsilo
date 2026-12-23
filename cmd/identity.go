package main

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode"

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
	cmd.AddCommand(newIdentityCreateCommand(), newIdentitySetPasswordCommand(),
		newIdentityDisableCommand(), newIdentityEnableCommand())

	return cmd
}

// replacePolicyFlag is the flag of identity create that lets --admin replace an edited policy.
const replacePolicyFlag = "replace-policy"

// adminOptions are the flags of identity create that make the identity an administrator.
type adminOptions struct {
	admin bool
	// replacePolicy lets admin replace the policy administrators if it was edited.
	replacePolicy bool
}

// newIdentityCreateCommand returns the command identity create, which creates an identity with a password.
func newIdentityCreateCommand() *cobra.Command {
	const displayNameFlag = "display-name"
	var (
		displayName   string
		admin         bool
		replacePolicy bool
		passwordStdin bool
	)
	cmd := &cobra.Command{
		Use:   "create <username>",
		Short: "Create an identity with a password",
		Long: "Creates an identity and asks for its password, or reads it from stdin with --" + passwordStdinFlag + ". " +
			"With --admin, the identity joins the group that the policy administrators grants everything. The group and " +
			"the policy are created if they are missing. If the policy was edited, the command fails, unless --" +
			replacePolicyFlag + " lets it replace the policy, which may take rights from others.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := identityservice.IdentityInput{Username: args[0], DisplayName: displayName}
			if !cmd.Flags().Changed(displayNameFlag) {
				in.DisplayName = in.Username
			}
			if replacePolicy && !admin {
				return errors.New("--" + replacePolicyFlag + " needs --admin")
			}

			return createIdentity(cmd, in, adminOptions{admin: admin, replacePolicy: replacePolicy}, passwordStdin)
		},
	}
	cmd.Flags().StringVar(&displayName, displayNameFlag, "", "the human-readable `name` (default: the username)")
	cmd.Flags().BoolVar(&admin, "admin", false, "make the identity an administrator, who may do everything")
	cmd.Flags().BoolVar(&replacePolicy, replacePolicyFlag, false,
		"with --admin, replace the policy administrators if it was edited, and print its old source")
	addPasswordStdinFlag(cmd, &passwordStdin)

	return cmd
}

// createIdentity creates the identity in with the password that cmd reads, as an administrator if opts says so, and
// prints that it did. Everything that can be checked without the password is checked before it's asked for.
func createIdentity(cmd *cobra.Command, in identityservice.IdentityInput, opts adminOptions, passwordStdin bool) error {
	if err := validation.Validate(in.Username, identityservice.UsernameRules...); err != nil {
		return fmt.Errorf("invalid username: %w", err)
	}
	if err := validation.Validate(in.DisplayName, identityservice.DisplayNameRules...); err != nil {
		return fmt.Errorf("invalid display name: %w", err)
	}

	return withMigratedDatabase(cmd, func(db *sqlx.DB, log *slog.Logger) error {
		if err := checkCreatable(cmd, db, in.Username, opts); err != nil {
			return err
		}

		password, err := readNewPassword(cmd, passwordStdin)
		if err != nil {
			return err
		}
		if opts.admin {
			return createAdministrator(cmd, db, in, password, opts.replacePolicy, log)
		}
		if err := app.CreateIdentity(cmd.Context(), db, in, password, log); err != nil {
			return fmt.Errorf("create identity %s: %w", in.Username, err)
		}

		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Created the identity %s.\n", in.Username); err != nil {
			return fmt.Errorf("print the result: %w", err)
		}

		return nil
	})
}

// checkCreatable returns an error if the username is taken, or if opts may not replace the policy administrators, which
// was edited, so that the operator doesn't type a password in vain.
func checkCreatable(cmd *cobra.Command, db *sqlx.DB, username string, opts adminOptions) error {
	if err := app.CheckUsernameFree(cmd.Context(), db, username); err != nil {
		return fmt.Errorf("create identity %s: %w", username, err)
	}
	if !opts.admin || opts.replacePolicy {
		return nil
	}
	if err := app.CheckAdministratorsPolicy(cmd.Context(), db); err != nil {
		return createAdministratorError(username, err)
	}

	return nil
}

// createAdministrator creates the identity in with the password as an administrator, and prints that it did. If that
// replaced the policy administrators, which an edited one needs replacePolicy for, it prints the old source to stderr,
// since policies have no history.
func createAdministrator(
	cmd *cobra.Command, db *sqlx.DB, in identityservice.IdentityInput, password string, replacePolicy bool,
	log *slog.Logger,
) error {
	created, err := app.CreateAdministrator(cmd.Context(), db, in, password, replacePolicy, log)
	if err != nil {
		return createAdministratorError(in.Username, err)
	}

	// Before the result, so that a closed stdout can't lose the old source.
	if created.ReplacedSource != nil {
		var lost string
		if len(created.ReplacedGroups) > 0 {
			lost = fmt.Sprintf("This may have taken rights from the members of %s. ", app.QuoteNames(created.ReplacedGroups))
		}
		_, err := fmt.Fprintf(cmd.ErrOrStderr(),
			"Replaced the policy administrators, which was edited or whose group is gone. %sIts old source was:\n\n%s\n",
			lost, escapeSource(*created.ReplacedSource))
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

// createAdministratorError returns the error for err, which kept the command from creating the administrator. For an
// edited policy, it says how to go on.
func createAdministratorError(username string, err error) error {
	if _, ok := errors.AsType[*app.EditedPolicyError](err); ok {
		return fmt.Errorf("create administrator %s: %w: add --%s to replace it, or create the identity without --admin "+
			"and add it to a group that has the rights", username, err, replacePolicyFlag)
	}

	return fmt.Errorf("create administrator %s: %w", username, err)
}

// escapeSource returns the source of a policy with every character that a terminal could interpret or hide, other than
// tabs and line breaks, as a Cedar escape such as \u{1b}: whoever may edit the policy could otherwise control the
// operator's terminal, or hide a part of the source. In a string literal, the escape means the same character.
func escapeSource(source string) string {
	var escaped strings.Builder
	for i, r := range source {
		switch {
		case unicode.IsGraphic(r), r == '\t', r == '\n', strings.HasPrefix(source[i:], "\r\n"):
			escaped.WriteRune(r)
		default:
			fmt.Fprintf(&escaped, `\u{%x}`, r)
		}
	}

	return escaped.String()
}

// newIdentitySetPasswordCommand returns the command identity set-password, which sets the password of an identity.
func newIdentitySetPasswordCommand() *cobra.Command {
	var passwordStdin bool
	cmd := &cobra.Command{
		Use:   "set-password <username>",
		Short: "Set the password of an identity and end its sessions",
		Long: "Asks for a new password of an identity, or reads it from stdin with --" + passwordStdinFlag + ". " +
			"It doesn't need the current password. Every session of the identity ends, but its API keys stay valid. " +
			"A disabled identity stays disabled.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return setPassword(cmd, args[0], passwordStdin)
		},
	}
	addPasswordStdinFlag(cmd, &passwordStdin)

	return cmd
}

// setPassword sets the password of the identity with the username to the one that cmd reads, and prints that it did.
// It looks up the identity before it asks for the password. If the identity is disabled, it warns on stderr that the
// password doesn't log in yet.
func setPassword(cmd *cobra.Command, username string, passwordStdin bool) error {
	return withMigratedDatabase(cmd, func(db *sqlx.DB, log *slog.Logger) error {
		identityID, err := app.FindIdentity(cmd.Context(), db, username)
		if err != nil {
			return fmt.Errorf("set password of identity %s: %w", username, err)
		}

		password, err := readNewPassword(cmd, passwordStdin)
		if err != nil {
			return err
		}
		disabled, err := app.SetPassword(cmd.Context(), db, identityID, password, log)
		if err != nil {
			return fmt.Errorf("set password of identity %s: %w", username, err)
		}

		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Set the password of the identity %s.\n", username); err != nil {
			return fmt.Errorf("print the result: %w", err)
		}
		if !disabled {
			return nil
		}
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "Warning: the identity %s is disabled, so it can't log in until you "+
			"enable it with `pkgsilo identity enable %s`.\n", username, username)
		if err != nil {
			return fmt.Errorf("print the warning: %w", err)
		}

		return nil
	})
}

// newIdentityDisableCommand returns the command identity disable, which disables an identity.
func newIdentityDisableCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "disable <username>",
		Short: "Disable an identity and end its sessions",
		Long: "Disables an identity, so that it can't authenticate in any way, and ends its sessions. Its password, API " +
			"keys and groups stay, and work again once it's enabled. It succeeds if the identity already is disabled.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return disableIdentity(cmd, args[0])
		},
	}
}

// disableIdentity disables the identity with the username, and prints that it did or that there was nothing to do.
func disableIdentity(cmd *cobra.Command, username string) error {
	return withMigratedDatabase(cmd, func(db *sqlx.DB, log *slog.Logger) error {
		changed, err := app.SetDisabled(cmd.Context(), db, username, true, log)
		if err != nil {
			return fmt.Errorf("disable identity %s: %w", username, err)
		}

		result := "Disabled the identity %s and ended its sessions.\n"
		if !changed {
			result = "The identity %s is already disabled.\n"
		}
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), result, username); err != nil {
			return fmt.Errorf("print the result: %w", err)
		}

		return nil
	})
}

// newIdentityEnableCommand returns the command identity enable, which enables a disabled identity.
func newIdentityEnableCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "enable <username>",
		Short: "Enable a disabled identity",
		Long: "Enables a disabled identity, whose password, API keys and groups work again. The sessions that ended when " +
			"it was disabled stay ended. It succeeds if the identity already is enabled.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return enableIdentity(cmd, args[0])
		},
	}
}

// enableIdentity enables the identity with the username, and prints that it did or that there was nothing to do.
func enableIdentity(cmd *cobra.Command, username string) error {
	return withMigratedDatabase(cmd, func(db *sqlx.DB, log *slog.Logger) error {
		changed, err := app.SetDisabled(cmd.Context(), db, username, false, log)
		if err != nil {
			return fmt.Errorf("enable identity %s: %w", username, err)
		}

		result := "Enabled the identity %s.\n"
		if !changed {
			result = "The identity %s is already enabled.\n"
		}
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), result, username); err != nil {
			return fmt.Errorf("print the result: %w", err)
		}

		return nil
	})
}
