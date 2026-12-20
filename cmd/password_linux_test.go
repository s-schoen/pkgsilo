package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"pkgsilo/test/databasetest"
)

// runMainEnv makes the test binary run pkgsilo instead of the tests, for tests that need a process of its own.
const runMainEnv = "PKGSILO_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) != "" {
		main()
	}
	m.Run()
}

// terminalSession is a pkgsilo process on a pseudo-terminal of its own, whose stdin and stderr are the terminal.
type terminalSession struct {
	t *testing.T
	// ptmx is the side of the person who types, and tty that of the process.
	ptmx, tty *os.File
	cmd       *exec.Cmd
	stdout    bytes.Buffer
	// screen is everything that the terminal showed so far.
	screen string
}

// startOnTerminal starts pkgsilo with args on a new pseudo-terminal, which delivers Ctrl-C as a signal.
func startOnTerminal(t *testing.T, args ...string) *terminalSession {
	t.Helper()

	// Non-blocking, so that reads have deadlines.
	ptmxFD, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	require.NoError(t, err)
	ptmx := os.NewFile(uintptr(ptmxFD), "/dev/ptmx")
	t.Cleanup(func() { _ = ptmx.Close() })
	require.NoError(t, unix.IoctlSetPointerInt(ptmxFD, unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(ptmxFD, unix.TIOCGPTN)
	require.NoError(t, err)
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tty.Close() })

	s := &terminalSession{t: t, ptmx: ptmx, tty: tty}
	s.cmd = exec.CommandContext(t.Context(), os.Args[0], args...)
	s.cmd.Env = append(os.Environ(), runMainEnv+"=1")
	s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = tty, &s.stdout, tty
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	require.NoError(t, s.cmd.Start())

	return s
}

// echoes reports whether the terminal shows what's typed.
func (s *terminalSession) echoes() bool {
	s.t.Helper()

	termios, err := unix.IoctlGetTermios(int(s.tty.Fd()), unix.TCGETS)
	require.NoError(s.t, err)

	return termios.Lflag&unix.ECHO != 0
}

// waitFor reads the screen until it ends with text.
func (s *terminalSession) waitFor(text string) {
	s.t.Helper()

	require.NoError(s.t, s.ptmx.SetReadDeadline(time.Now().Add(30*time.Second)))
	buf := make([]byte, 1024)
	for !strings.HasSuffix(s.screen, text) {
		n, err := s.ptmx.Read(buf)
		require.NoError(s.t, err, "waiting for %q on the screen %q", text, s.screen)
		s.screen += string(buf[:n])
	}
}

// answer waits for the prompt with the echo off and types input.
func (s *terminalSession) answer(prompt, input string) {
	s.t.Helper()

	s.waitFor(prompt)
	require.Eventually(s.t, func() bool { return !s.echoes() }, 10*time.Second, time.Millisecond)
	_, err := s.ptmx.WriteString(input)
	require.NoError(s.t, err)
}

// wait waits for the process to end and returns its exit code. The terminal must echo again.
func (s *terminalSession) wait() int {
	s.t.Helper()

	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case err := <-done:
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			require.NoError(s.t, err)
		}
	case <-time.After(30 * time.Second):
		_ = s.cmd.Process.Kill()
		require.FailNow(s.t, "the command doesn't end")
	}
	assert.True(s.t, s.echoes(), "the terminal must echo again")

	return s.cmd.ProcessState.ExitCode()
}

func TestRun_IdentityCreate_Prompt(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	s := startOnTerminal(t, "identity", "create", "ada")
	s.answer("Password: ", testPassword+"\n")
	s.answer("Repeat the password: ", testPassword+"\n")
	code := s.wait()

	assert.Equal(t, 0, code)
	assert.Equal(t, "Created the identity ada.\n", s.stdout.String())
	assert.Equal(t, "Password: \r\nRepeat the password: ", s.screen, "the password isn't echoed")
	assert.Equal(t, 1, count(t, dbURL, `SELECT count(*) FROM passwords`))
}

func TestRun_IdentityCreate_Prompt_Refusals(t *testing.T) {
	dbURL := databasetest.NewEmptyURL(t)
	t.Setenv("DATABASE_URL", dbURL)
	migrate(t, "up")

	tests := map[string]struct {
		// answers are typed at the two prompts, or only at the first.
		answers []string
		want    string
	}{
		"different": {answers: []string{"one\n", "two\n"}, want: "the passwords don't match\r\n"},
		"empty":     {answers: []string{"\n"}, want: "invalid password: cannot be blank\r\n"},
		// The terminal turns Ctrl-C into SIGINT.
		"Ctrl-C":                      {answers: []string{"par\x03"}, want: "interrupt signal received\r\n"},
		"Ctrl-C at the second prompt": {answers: []string{"one\n", "\x03"}, want: "interrupt signal received\r\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", dbURL)
			s := startOnTerminal(t, "identity", "create", "ada")
			prompts := []string{"Password: ", "Repeat the password: "}
			for i, answer := range tt.answers {
				s.answer(prompts[i], answer)
			}
			s.waitFor(tt.want)

			assert.Equal(t, 1, s.wait())
			assert.Empty(t, s.stdout.String())
			assert.Zero(t, count(t, dbURL, `SELECT count(*) FROM identities`))
		})
	}
}
