package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeExecutable(t *testing.T, dir string, name string, mode os.FileMode) string {
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, []byte("#!/bin/sh\n"), mode))
	return p
}

func TestDiscoverPlugins(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Relies on Unix file permissions")
	}
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	foo := writeExecutable(t, dir1, "klog-foo", 0755)
	writeExecutable(t, dir2, "klog-foo", 0755) // Shadowed by dir1.
	bar := writeExecutable(t, dir2, "klog-bar", 0755)
	writeExecutable(t, dir1, "klog-notexec", 0644)
	writeExecutable(t, dir1, "klog-Invalid", 0755)
	writeExecutable(t, dir1, "klog-", 0755)
	writeExecutable(t, dir1, "other-tool", 0755)
	writeExecutable(t, dir1, "klog-print", 0755) // Reserved.
	require.NoError(t, os.Mkdir(filepath.Join(dir1, "klog-somedir"), 0755))
	require.NoError(t, os.Symlink(bar, filepath.Join(dir1, "klog-linked")))

	plugins := DiscoverPlugins(
		[]string{dir1, filepath.Join(dir1, "does-not-exist"), dir2},
		map[string]bool{"print": true},
	)

	assert.Equal(t, []Plugin{
		{Name: "bar", Path: bar},
		{Name: "foo", Path: foo},
		{Name: "linked", Path: filepath.Join(dir1, "klog-linked")},
	}, plugins)
}

func TestPluginSearchDirs(t *testing.T) {
	klogFolder := NewFileOrPanic(filepath.Join(t.TempDir(), "klog"))
	abs1 := t.TempDir()
	abs2 := t.TempDir()
	pathEnv := abs1 + string(os.PathListSeparator) +
		"" + string(os.PathListSeparator) +
		"relative/dir" + string(os.PathListSeparator) +
		abs2

	assert.Equal(t, []string{
		filepath.Join(klogFolder.Path(), "plugins"),
		abs1,
		abs2,
	}, PluginSearchDirs(klogFolder, pathEnv))
}

func TestPluginExitErrorNormalisesCode(t *testing.T) {
	assert.Equal(t, 3, NewPluginExitError(3).ExitCode())
	assert.Equal(t, GENERAL_ERROR.ToInt(), NewPluginExitError(-1).ExitCode())
}
