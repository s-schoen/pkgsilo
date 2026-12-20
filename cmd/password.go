package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	passwordservice "pkgsilo/feature/password/service"
)

// passwordStdinFlag is the flag of the commands that set a password, to read it from stdin.
const passwordStdinFlag = "password-stdin"

// addPasswordStdinFlag adds the flag --password-stdin to cmd, which sets value.
func addPasswordStdinFlag(cmd *cobra.Command, value *bool) {
	cmd.Flags().BoolVar(value, passwordStdinFlag, false,
		"read the password from the first line of stdin instead of asking for it")
}

// readNewPassword returns the new password that the operator enters: the first line of cmd's stdin if fromStdin is
// true, and otherwise the answer to a prompt on stderr, which asks twice, without echo, and needs a terminal. It
// follows the rules of the password service. Its errors never hold the password. It returns as soon as cmd's context is
// canceled.
func readNewPassword(cmd *cobra.Command, fromStdin bool) (string, error) {
	if fromStdin {
		password, err := awaitRead(cmd.Context(), func() (string, error) { return readFirstLine(cmd.InOrStdin()) })
		if err != nil {
			return "", fmt.Errorf("read the password from stdin: %w", err)
		}

		return password, checkNewPassword(password)
	}

	terminal, ok := cmd.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(terminal.Fd())) {
		return "", errors.New("stdin is not a terminal to ask for the password on: pipe the password to stdin with --" +
			passwordStdinFlag)
	}

	password, err := promptPassword(cmd.Context(), terminal, cmd.ErrOrStderr(), "Password: ")
	if err != nil {
		return "", err
	}
	if err := checkNewPassword(password); err != nil {
		return "", err
	}
	repeated, err := promptPassword(cmd.Context(), terminal, cmd.ErrOrStderr(), "Repeat the password: ")
	if err != nil {
		return "", err
	}
	if repeated != password {
		return "", errors.New("the passwords don't match")
	}

	return password, nil
}

// checkNewPassword returns an error if the password breaks the rules of the password service, or isn't valid UTF-8:
// no login could send it, since JSON can't hold it.
func checkNewPassword(password string) error {
	if err := validation.Validate(password, passwordservice.NewPasswordRules...); err != nil {
		return fmt.Errorf("invalid password: %w", err)
	}
	if !utf8.ValidString(password) {
		return errors.New("invalid password: must be valid UTF-8")
	}

	return nil
}

// readFirstLine returns the first line of r without its line ending, \n or \r\n. The last line needs none.
func readFirstLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err //nolint:wrapcheck // Wrapped by the caller.
	}
	if line, ok := strings.CutSuffix(line, "\n"); ok {
		return strings.TrimSuffix(line, "\r"), nil
	}

	return line, nil
}

// promptPassword writes prompt to w and returns the line that's typed on the terminal, without echoing it. If ctx is
// canceled meanwhile, it turns the echo back on and returns an error at once.
func promptPassword(ctx context.Context, terminal *os.File, w io.Writer, prompt string) (string, error) {
	fd := int(terminal.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", fmt.Errorf("read the terminal's state: %w", err)
	}
	if _, err := fmt.Fprint(w, prompt); err != nil {
		return "", fmt.Errorf("ask for the password: %w", err)
	}

	password, err := awaitRead(ctx, func() (string, error) {
		line, err := term.ReadPassword(fd)
		return string(line), err
	})
	// The line break that ends the password isn't echoed either.
	_, _ = fmt.Fprintln(w)
	if ctx.Err() != nil {
		// The read still blocks, so that it can't restore the terminal itself.
		err = errors.Join(err, term.Restore(fd, state))
	}
	if err != nil {
		return "", fmt.Errorf("read the password: %w", err)
	}

	return password, nil
}

// awaitRead returns the result of read, or the cause of ctx's cancellation as soon as it's canceled. A signal cancels
// the context of a command but doesn't interrupt a blocked read, which is then left behind until the process exits.
func awaitRead(ctx context.Context, read func() (string, error)) (string, error) {
	type result struct {
		line string
		err  error
	}
	if ctx.Err() != nil {
		return "", context.Cause(ctx) //nolint:wrapcheck // Wrapped by the caller.
	}

	// Buffered, so that a read that's left behind can end.
	done := make(chan result, 1)
	go func() {
		line, err := read()
		done <- result{line: line, err: err}
	}()

	select {
	case res := <-done:
		return res.line, res.err
	case <-ctx.Done():
		return "", context.Cause(ctx) //nolint:wrapcheck // Wrapped by the caller.
	}
}
