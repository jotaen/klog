/*
Package klog is the entry point of the command line tool.
*/
package klog

import (
	"errors"
	"os"
	"reflect"

	"github.com/alecthomas/kong"
	"github.com/jotaen/klog/klog"
	"github.com/jotaen/klog/klog/app"
	"github.com/jotaen/klog/klog/app/cli"
	"github.com/jotaen/klog/klog/app/cli/prettify"
	"github.com/jotaen/klog/klog/service"
	"github.com/jotaen/klog/klog/service/filter"
	"github.com/jotaen/klog/klog/service/period"
	tf "github.com/jotaen/klog/lib/terminalformat"
	kongcompletion "github.com/jotaen/kong-completion"
)

func Run(homeDir app.File, meta app.Meta, config app.Config, args []string) (int, error) {
	plugins := app.DiscoverPlugins(
		app.PluginSearchDirs(homeDir, os.Getenv("PATH")),
		cli.BuiltinCommandNames(),
	)
	kongApp, nErr := kong.New(
		&cli.Cli{},
		pluginCommands(plugins),
		kong.Name("klog"),
		kong.Description((&cli.Default{}).Help()),
		func() kong.Option {
			datePrototype, _ := klog.NewDate(1, 1, 1)
			return kong.TypeMapper(reflect.TypeOf(&datePrototype).Elem(), dateDecoder())
		}(),
		func() kong.Option {
			timePrototype, _ := klog.NewTime(0, 0)
			return kong.TypeMapper(reflect.TypeOf(&timePrototype).Elem(), timeDecoder())
		}(),
		func() kong.Option {
			shouldTotalPrototype := klog.NewShouldTotal(0, 0)
			return kong.TypeMapper(reflect.TypeOf(&shouldTotalPrototype).Elem(), shouldTotalDecoder())
		}(),
		func() kong.Option {
			someSinceDate, _ := klog.NewDate(1, 1, 1)
			someUntilDate, _ := klog.NewDate(2, 2, 2)
			p := period.NewPeriod(someSinceDate, someUntilDate)
			return kong.TypeMapper(reflect.TypeOf(&p).Elem(), periodDecoder())
		}(),
		func() kong.Option {
			f, _ := service.NewRounding(30)
			return kong.TypeMapper(reflect.TypeOf(&f).Elem(), roundingDecoder())
		}(),
		func() kong.Option {
			t := klog.NewTagOrPanic("test", "")
			return kong.TypeMapper(reflect.TypeOf(&t).Elem(), tagDecoder())
		}(),
		func() kong.Option {
			s, _ := klog.NewRecordSummary("test")
			return kong.TypeMapper(reflect.TypeOf(&s).Elem(), recordSummaryDecoder())
		}(),
		func() kong.Option {
			s, _ := klog.NewEntrySummary("test")
			return kong.TypeMapper(reflect.TypeOf(&s).Elem(), entrySummaryDecoder())
		}(),
		kong.ConfigureHelp(kong.HelpOptions{
			Compact:             true,
			NoExpandSubcommands: true,
			WrapUpperBound:      prettify.LINE_LENGTH,
		}),
	)
	if nErr != nil {
		// This code branch is not expected to be invoked in practice. If it were to
		// happen, that most likely indicates a bug in the app setup.
		return app.GENERAL_ERROR.ToInt(), errors.New("Internal error: " + nErr.Error())
	}

	styler := tf.NewStyler(config.ColourScheme.Value())
	ctx := app.NewContext(
		homeDir,
		meta,
		styler,
		config,
	)

	// When klog is invoked by shell completion (specifically, when the
	// bash-specific COMP_LINE environment variable is set), the
	// kongplete.Complete function generates a list of possible completions,
	// prints them one per line to stdout, and then exits the program early.
	kongcompletion.Register(
		kongApp,
		kongcompletion.WithPredictors(CompletionPredictors(ctx)),
	)

	kongCtx, cErr := kongApp.Parse(args)
	if cErr != nil {
		return app.GENERAL_ERROR.ToInt(), errors.New("Invocation error: " + cErr.Error())
	}
	kongCtx.BindTo(ctx, (*app.Context)(nil))

	rErr := kongCtx.Run()
	if rErr == nil {
		return 0, nil
	}

	// A failing plugin has already reported its error itself, so the error is
	// returned as is, for the caller to only forward the exit code.
	var pluginExit app.PluginExitError
	if errors.As(rErr, &pluginExit) {
		return pluginExit.ExitCode(), pluginExit
	}

	appError := app.NewError("", "", nil)
	if errors.As(rErr, &appError) {
		parserErrors := app.NewParserErrors(nil)
		filterError := filter.NewParseError()
		switch {
		case errors.As(appError, &parserErrors):
			return parserErrors.Code().ToInt(), prettify.PrettifyParsingError(parserErrors, styler)
		case errors.As(appError.Original(), &filterError):
			return app.GENERAL_ERROR.ToInt(), prettify.PrettifyFilterError(filterError, styler)
		}
		return appError.Code().ToInt(), prettify.PrettifyAppError(appError, config.IsDebug.Value())
	}

	// This is just a fallback, which is not expected to occur in practice.
	return app.GENERAL_ERROR.ToInt(), errors.New("Error: " + rErr.Error())
}

// pluginCommands registers a command for each plugin.
func pluginCommands(plugins []app.Plugin) kong.Option {
	return kong.OptionFunc(func(k *kong.Kong) error {
		names := map[string]bool{}
		for _, p := range plugins {
			names[p.Name] = true
			opt := kong.DynamicCommand(p.Name, cli.PluginHelp(p), "Plugins", cli.NewPlugin(p))
			if err := opt.Apply(k); err != nil {
				return err
			}
		}
		// Make kong pass all arguments that follow the plugin name through to the
		// plugin, unparsed. That’s equivalent to the `passthrough` tag on a command,
		// which kong doesn’t accept for dynamic commands, though.
		return kong.PostBuild(func(k *kong.Kong) error {
			for _, node := range k.Model.Children {
				if names[node.Name] {
					node.Passthrough = true
				}
			}
			return nil
		}).Apply(k)
	})
}
