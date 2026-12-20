package klog

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/jotaen/klog/klog/app"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func skipOnWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Plugin tests rely on shell scripts")
	}
}

func TestRunsPluginWithPassthroughArgs(t *testing.T) {
	skipOnWindows(t)
	t.Setenv("PATH", "")
	(&Env{
		plugins: map[string]string{
			"klog-hello": "#!/bin/sh\necho \"args: $*\"\necho \"version: $KLOG_VERSION\"\necho \"bin set: ${KLOG_BIN:+yes}\"\n",
		},
	}).execute(t,
		invocation{
			args: []string{"hello", "--foobar", "-x", "baz", "--help"},
			test: func(t *testing.T, code int, out string) {
				assert.Equal(t, 0, code)
				assert.Contains(t, out, "args: --foobar -x baz --help")
				assert.Contains(t, out, "version: v0.0")
				assert.Contains(t, out, "bin set: yes")
			}},
		invocation{
			args: []string{"hello"},
			test: func(t *testing.T, code int, out string) {
				assert.Equal(t, 0, code)
				assert.Contains(t, out, "args: \n")
			}},
	)
}

func TestPassesConfigFolderToPlugin(t *testing.T) {
	skipOnWindows(t)
	t.Setenv("PATH", "")
	(&Env{
		plugins: map[string]string{
			// Only shell builtins are available, since PATH is empty.
			"klog-where": "#!/bin/sh\n[ -d \"$KLOG_CONFIG_HOME/plugins\" ] && echo found\n",
		},
	}).execute(t,
		invocation{
			args: []string{"where"},
			test: func(t *testing.T, code int, out string) {
				assert.Equal(t, 0, code)
				assert.Contains(t, out, "found")
			}},
	)
}

func TestForwardsPluginExitCode(t *testing.T) {
	skipOnWindows(t)
	t.Setenv("PATH", "")
	(&Env{
		plugins: map[string]string{
			"klog-fail": "#!/bin/sh\nexit 42\n",
		},
	}).execute(t,
		invocation{
			args: []string{"fail"},
			test: func(t *testing.T, code int, out string) {
				assert.Equal(t, 42, code)
				assert.Equal(t, "", out)
			}},
	)
}

func TestListsPluginsInHelp(t *testing.T) {
	// `--help` would terminate the process when invoked via `Run`, so this
	// test sets up kong directly. (The built-in commands are irrelevant here.)
	out := bytes.Buffer{}
	k, err := kong.New(
		&struct{}{},
		pluginCommands([]app.Plugin{{Name: "hello", Path: "/some/dir/klog-hello"}}),
		kong.Writers(&out, &out),
		kong.Exit(func(int) {}),
	)
	require.NoError(t, err)
	_, _ = k.Parse([]string{"--help"})

	assert.Contains(t, out.String(), "Plugins")
	assert.Contains(t, out.String(), "hello")
	assert.Contains(t, out.String(), "/some/dir/klog-hello")
}

func TestBuiltinCommandsTakePrecedenceOverPlugins(t *testing.T) {
	skipOnWindows(t)
	t.Setenv("PATH", "")
	(&Env{
		files: map[string]string{
			"test.klg": "2020-01-01\n\t1h\n",
		},
		plugins: map[string]string{
			"klog-print": "#!/bin/sh\necho PLUGIN\n",
			"klog-in":    "#!/bin/sh\necho PLUGIN\n",
		},
	}).execute(t,
		invocation{
			args: []string{"print", "test.klg"},
			test: func(t *testing.T, code int, out string) {
				assert.Equal(t, 0, code)
				assert.False(t, strings.Contains(out, "PLUGIN"), out)
				assert.Contains(t, out, "2020-01-01")
			}},
	)
}

func TestUnknownCommandStillFails(t *testing.T) {
	t.Setenv("PATH", "")
	(&Env{}).execute(t,
		invocation{
			args: []string{"doesnotexist"},
			test: func(t *testing.T, code int, out string) {
				assert.Equal(t, 1, code)
				assert.Contains(t, out, "Invocation error")
			}},
	)
}
