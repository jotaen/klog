package klog

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jotaen/klog/klog/app"
	tf "github.com/jotaen/klog/lib/terminalformat"
	"github.com/stretchr/testify/require"
)

type Env struct {
	files map[string]string

	// plugins are written as executables into the plugins folder.
	plugins map[string]string
}

type invocation struct {
	args []string
	test func(t *testing.T, code int, out string)
}

func (e *Env) execute(t *testing.T, is ...invocation) {
	// Create temp directory and change work dir to it.
	tmpDir, tErr := os.MkdirTemp("", "")
	assertNil(tErr)
	cErr := os.Chdir(tmpDir)
	assertNil(cErr)

	// Write out all files from `Env`.
	for name, contents := range e.files {
		err := os.WriteFile(name, []byte(contents), 0644)
		assertNil(err)
	}

	// Write out all plugins from `Env`.
	if len(e.plugins) > 0 {
		pluginsDir := filepath.Join(tmpDir, app.PLUGINS_FOLDER_NAME)
		assertNil(os.Mkdir(pluginsDir, 0755))
		for name, contents := range e.plugins {
			err := os.WriteFile(filepath.Join(pluginsDir, name), []byte(contents), 0755)
			assertNil(err)
		}
	}

	// Capture “old” stdout, so that we can restore later.
	oldStdout := os.Stdout

	// Run all commands one after the other.
	for _, invoke := range is {
		r, w, _ := os.Pipe()
		os.Stdout = w

		config := app.NewDefaultConfig(tf.COLOUR_THEME_NO_COLOUR)
		code, runErr := Run(app.NewFileOrPanic(tmpDir), app.Meta{
			Specification: "[Specification text]",
			License:       "[License text]",
			BuildInfo: app.BuildInfo{
				Version: "v0.0",
				SrcHash: "abc1234",
				Date:    "0001-01-01",
			},
		}, config, invoke.args)

		_ = w.Close()

		t.Run(strings.Join(invoke.args, "__"), func(t *testing.T) {
			out := func() string {
				var pluginExit app.PluginExitError
				if runErr != nil && !errors.As(runErr, &pluginExit) {
					require.NotEqual(t, 0, code, "App returned error, but exit code was 0")
					return runErr.Error()
				}
				buffer, _ := io.ReadAll(r)
				return string(buffer)
			}()
			invoke.test(t, code, tf.StripAllAnsiSequences(out))
		})
	}

	// Clean up temp dir.
	rErr := os.RemoveAll(tmpDir)
	assertNil(rErr)
	os.Stdout = oldStdout
}

func assertNil(e error) {
	if e != nil {
		panic(e)
	}
}
