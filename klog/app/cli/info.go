package cli

import (
	"github.com/jotaen/klog/klog/app"
	"github.com/jotaen/klog/klog/app/cli/prettify"
)

type Info struct {
	Spec      bool `name:"spec" help:"Print the .klg file format specification."`
	License   bool `name:"license" help:"Print license / copyright information."`
	About     bool `name:"about" help:"Print meta information about klog."`
	Filtering bool `name:"filtering" help:"Print documentation for using filter expressions."`
	Plugins   bool `name:"plugins" help:"Print documentation for setting up and using plugins."`
}

func (opt *Info) Run(ctx app.Context) app.Error {
	text, err := func() (string, app.Error) {
		if opt.Spec {
			return ctx.Meta().Specification + "\n", nil
		} else if opt.License {
			return ctx.Meta().License + "\n", nil
		} else if opt.About {
			return INTRO_SUMMARY, nil
		} else if opt.Filtering {
			return `klog filter expressions are a generic way for filtering data for evaluation purposes. Use the --filter flag to specify a filter expression, e.g.:

    klog total --filter='2025-04 && #work' mytimes.klg

This would evaluate all records and entries in April 2025 that match the tag #work. Wrap the filter expression in single quotes to avoid undesired shell word splitting or substitution. Filter expressions consist of operands for matching the data that shall be included in the filter result. Operands can be combined via logical operators and grouped via parentheses.

Filters can match at record-level and/or at entry-level. It only keeps the data that satisfies the filter condition. For entry-level filters, this means that all non-matching entries are stripped from the record.

Examples:
    2025-04-20 || 2020-04-21
        All entries at either 2025-04-20 or 2020-04-21.
    2025-04 && !#work
        All entries in April 2025 that don’t match tag #work.
    (#gym || #run) && ...2025-05-30
        All entries until 2025-05-30 (inclusive), that match either tags #gym or #run.

Operators:
    (  )
        Group operands with parentheses. Example: (#foo || #bar) && 2020-04
    &&
    ||
        Combine operands logically, either as AND or OR. Note: you cannot mix different operators within the same group.
        Examples:
            #foo && 2020-04
            #foo && (2020-04 || 2020-05)
    !
        Negate operands to exclude data. Example: !2020-04 && !#foo

Operands:
    YYYY-MM-DD
        Entries at that date. Example: 2025-04-30
    YYYY-MM
        Entries in that month. Example: 2025-04
    YYYY-Wxx
        Entries in that week. Example: 2025-W34
    YYYY-Qx
        Entries in that quarter. Example: 2025-Q4
    YYYY
        Entries in that year. Example: 2025
    YYYY-MM-DD...YYYY-MM-DD
    YYYY-MM-DD...
    ...YYYY-MM-DD
        Entries within that date range (inclusive), or since / until a certain date (inclusive).
        Examples:
            2025-04-30...2025-05-14
            2025-06-19...
            ...2025-08-30
    #tag
    #tag=value
        Entries matching that a tag.
        Examples: #work || #project=467 || #project='#312'
    type:xxx
        Entries of that type, where xxx can be either:
        range, open-range, duration, duration-positive, duration-negative
        Example: type:duration
`, nil
		} else if opt.Plugins {
			return `Plugins allow you to extend klog with custom commands. A plugin is an executable file (e.g., a shell script or a compiled program) whose file name starts with '` + app.PLUGIN_PREFIX + `'. For example, a plugin named '` + app.PLUGIN_PREFIX + `hello' can be invoked as 'klog hello'.

Setup:
    klog looks for plugins in the following locations, in this order:
      1. The '` + app.PLUGINS_FOLDER_NAME + `' folder inside the klog config folder. (Run 'klog config --location' to print the path of the config folder.)
      2. All folders in your PATH environment variable. (Relative paths in PATH are ignored.)
    If multiple plugins with the same name exist, the first one found takes precedence.
    The plugin file must be executable. On Windows, it must have an executable file extension, such as .exe, .bat or .cmd (see the PATHEXT environment variable).
    The plugin name (i.e., the file name without the '` + app.PLUGIN_PREFIX + `' prefix) may only contain lowercase letters, digits, - and _.
    Plugins cannot override built-in commands: if a plugin has the same name as a built-in command or one of its aliases, it is ignored.
    Run 'klog --help' to see all available plugins.

Usage:
    All arguments that follow the plugin name are passed to the plugin as is, including flags such as --help. For example:
        klog hello --name=Alice
    The plugin receives its input and output streams from klog, so it can read from stdin and print to stdout and stderr directly. When the plugin exits, klog exits with the same exit code.

Environment variables:
    klog provides the following environment variables to the plugin:
    KLOG_BIN
        The path of the klog executable. Use this to invoke klog from within the plugin.
    KLOG_CONFIG_HOME
        The path of the klog config folder. This ensures that klog invocations from within the plugin use the same configuration.
    KLOG_VERSION
        The version of klog.

Example:
    Create a file named '` + app.PLUGIN_PREFIX + `today-total' with the following contents, put it in the plugins folder, and make it executable (e.g., via 'chmod +x ` + app.PLUGIN_PREFIX + `today-total'):
        #!/bin/sh
        "$KLOG_BIN" total --today "$@"
    You can then run it via:
        klog today-total mytimes.klg
`, nil
		}

		return "", app.NewErrorWithCode(
			app.GENERAL_ERROR,
			"No flag specified",
			"Run with `--help` for more info",
			nil,
		)
	}()

	if err != nil {
		return err
	}

	ctx.Print(prettify.Reflower.Reflow(text, ""))
	return nil
}
