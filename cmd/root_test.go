package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRun_Version(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	code := run([]string{"--version"}, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 0, code)
	assert.Equal(t, "pkgsilo version "+version+"\n", stdout.String())
	assert.Empty(t, stderr.String())
}

func TestRun_InvalidArguments(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		args []string
		want string
	}{
		"unknown argument": {args: []string{"unknown"}, want: "unknown command \"unknown\" for \"pkgsilo\"\n"},
		"unknown flag":     {args: []string{"--unknown"}, want: "unknown flag: --unknown\n"},
		"unknown migrate argument": {
			args: []string{"migrate", "unknown"}, want: "unknown command \"unknown\" for \"pkgsilo migrate\"\n",
		},
		"migrate up argument": {
			args: []string{"migrate", "up", "1"}, want: "unknown command \"1\" for \"pkgsilo migrate up\"\n",
		},
		"migrate down without version": {
			args: []string{"migrate", "down"}, want: "required flag(s) \"to\" not set\n",
		},
		"migrate status argument": {
			args: []string{"migrate", "status", "1"}, want: "unknown command \"1\" for \"pkgsilo migrate status\"\n",
		},
		"unknown identity argument": {
			args: []string{"identity", "unknown"}, want: "unknown command \"unknown\" for \"pkgsilo identity\"\n",
		},
		"identity create without username": {
			args: []string{"identity", "create"}, want: "accepts 1 arg(s), received 0\n",
		},
		"identity set-password without username": {
			args: []string{"identity", "set-password"}, want: "accepts 1 arg(s), received 0\n",
		},
		"identity disable without username": {
			args: []string{"identity", "disable"}, want: "accepts 1 arg(s), received 0\n",
		},
		"identity enable without username": {
			args: []string{"identity", "enable"}, want: "accepts 1 arg(s), received 0\n",
		},
		"completion command": {args: []string{"completion"}, want: "unknown command \"completion\" for \"pkgsilo\"\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			code := run(tt.args, strings.NewReader(""), &stdout, &stderr)

			assert.Equal(t, 1, code)
			assert.Equal(t, tt.want, stderr.String())
			assert.Empty(t, stdout.String())
		})
	}
}

func TestRun_RuntimeError(t *testing.T) {
	// An invalid configuration stops the start before it opens anything.
	t.Setenv("DATABASE_URL", "")

	var stdout, stderr bytes.Buffer
	code := run(nil, strings.NewReader(""), &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Equal(t, 1, strings.Count(stderr.String(), "load config: "))
	assert.NotContains(t, stderr.String(), "Usage:")
	assert.Empty(t, stdout.String())
}
