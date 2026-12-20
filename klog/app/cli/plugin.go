package cli

import (
	"reflect"
	"strings"

	"github.com/jotaen/klog/klog/app"
)

// Plugin is the command handler for an external plugin executable. It's not
// part of `Cli`, but registered dynamically for every discovered plugin.
// All arguments following the command name are passed to the plugin as is
// (including flags such as `--help`).
type Plugin struct {
	Args []string `arg:"" optional:"" name:"args"`

	plugin app.Plugin `kong:"-"`
}

func NewPlugin(p app.Plugin) *Plugin {
	return &Plugin{plugin: p}
}

func PluginHelp(p app.Plugin) string {
	return "Run plugin '" + p.Path + "'."
}

func (opt *Plugin) Run(ctx app.Context) app.Error {
	return ctx.ExecutePlugin(opt.plugin, opt.Args)
}

// BuiltinCommandNames returns the names and aliases of all built-in commands.
// Built-in commands cannot be shadowed: plugins with any of these names are
// ignored.
func BuiltinCommandNames() map[string]bool {
	names := map[string]bool{}
	t := reflect.TypeOf(Cli{})
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if _, isCmd := f.Tag.Lookup("cmd"); !isCmd {
			continue
		}
		names[strings.ToLower(f.Name)] = true
		if name := f.Tag.Get("name"); name != "" {
			names[name] = true
		}
		for _, alias := range strings.Split(f.Tag.Get("aliases"), ",") {
			if alias != "" {
				names[alias] = true
			}
		}
	}
	return names
}
