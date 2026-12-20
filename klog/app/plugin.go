package app

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// Plugin is an external executable that extends klog with a custom command.
// A plugin executable named `klog-foo` can be invoked as `klog foo`.
type Plugin struct {
	// Name is the command name under which the plugin is invoked.
	Name string

	// Path is the absolute path of the plugin executable.
	Path string
}

const (
	// PLUGIN_PREFIX is the file name prefix that identifies plugin executables.
	PLUGIN_PREFIX = "klog-"

	// PLUGINS_FOLDER_NAME is the folder inside the klog config folder where
	// plugin executables can be placed.
	PLUGINS_FOLDER_NAME = "plugins"
)

var pluginNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// PluginSearchDirs returns the directories to search for plugins, in order of
// precedence: the plugins folder inside the klog config folder first, then the
// entries of the given PATH value.
// Empty and relative PATH entries are skipped, so that klog never picks up
// executables from the current working directory by accident.
func PluginSearchDirs(klogFolder File, pathEnv string) []string {
	dirs := []string{Join(klogFolder, PLUGINS_FOLDER_NAME).Path()}
	for _, d := range filepath.SplitList(pathEnv) {
		if d == "" || !filepath.IsAbs(d) {
			continue
		}
		dirs = append(dirs, d)
	}
	return dirs
}

// DiscoverPlugins finds plugin executables in the given directories. If two
// directories contain a plugin of the same name, the earlier one wins. Plugins
// whose names appear in `reserved` (e.g., built-in commands) are skipped.
// Directories that don't exist or can't be read are ignored.
// The result is sorted by name.
func DiscoverPlugins(dirs []string, reserved map[string]bool) []Plugin {
	seen := map[string]bool{}
	plugins := make([]Plugin, 0)
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), PLUGIN_PREFIX) {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			// Use `Stat` (not the dir entry info) to follow symlinks.
			info, sErr := os.Stat(path)
			if sErr != nil {
				continue
			}
			name, ok := pluginName(entry.Name(), info)
			if !ok || reserved[name] || seen[name] {
				continue
			}
			seen[name] = true
			plugins = append(plugins, Plugin{Name: name, Path: path})
		}
	}
	sort.Slice(plugins, func(i, j int) bool {
		return plugins[i].Name < plugins[j].Name
	})
	return plugins
}

// pluginName derives the command name from the file name of a plugin
// executable. It returns false if the file is not a valid plugin.
func pluginName(fileName string, info fs.FileInfo) (string, bool) {
	if !info.Mode().IsRegular() {
		return "", false
	}
	name := strings.TrimPrefix(fileName, PLUGIN_PREFIX)
	if runtime.GOOS == "windows" {
		// On Windows, executability is determined by the file extension.
		ext := strings.ToLower(filepath.Ext(name))
		if ext == "" || !windowsExecutableExtensions()[ext] {
			return "", false
		}
		name = strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
	} else if info.Mode().Perm()&0111 == 0 {
		return "", false
	}
	if !pluginNamePattern.MatchString(name) {
		return "", false
	}
	return name, true
}

func windowsExecutableExtensions() map[string]bool {
	pathExt := os.Getenv("PATHEXT")
	if pathExt == "" {
		pathExt = ".com;.exe;.bat;.cmd"
	}
	exts := map[string]bool{}
	for _, e := range strings.Split(strings.ToLower(pathExt), ";") {
		if e != "" {
			exts[e] = true
		}
	}
	return exts
}

// PluginExitError indicates that a plugin terminated with a non-zero exit code.
// The plugin is responsible for reporting its own errors, so klog doesn’t print
// anything in this case, and only forwards the exit code.
type PluginExitError struct {
	exitCode int
}

func NewPluginExitError(exitCode int) PluginExitError {
	if exitCode <= 0 {
		// E.g., if the plugin was terminated by a signal.
		exitCode = GENERAL_ERROR.ToInt()
	}
	return PluginExitError{exitCode}
}

func (e PluginExitError) Error() string {
	return fmt.Sprintf("Plugin exited with code %d", e.exitCode)
}

func (e PluginExitError) Is(err error) bool {
	_, ok := err.(PluginExitError)
	return ok
}

func (e PluginExitError) Details() string { return "" }

func (e PluginExitError) Original() error { return nil }

func (e PluginExitError) Code() Code { return Code(e.exitCode) }

// ExitCode returns the exit code that klog should exit with.
func (e PluginExitError) ExitCode() int { return e.exitCode }
