/*
Package app contains the functionality that is related to the application layer.
This includes all code for the command line interface and the procedures to
interact with the runtime environment.
*/
package app

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	gotime "time"

	"github.com/jotaen/klog/klog"
	"github.com/jotaen/klog/klog/parser"
	"github.com/jotaen/klog/klog/parser/reconciling"
	"github.com/jotaen/klog/klog/parser/txt"
	"github.com/jotaen/klog/lib/shellcmd"
	tf "github.com/jotaen/klog/lib/terminalformat"
)

// FileOrBookmarkName is either a file name or a bookmark name
// as specified as argument on the command line.
type FileOrBookmarkName string

const (
	BOOKMARKS_FILE_NAME = "bookmarks.json"
	CONFIG_FILE_NAME    = "config.ini"
)

// Context is a representation of the runtime environment of klog.
// The commands carry out all side effects via this interface.
type Context interface {
	// Print prints to stdout.
	Print(string)

	// ReadLine reads user input from stdin.
	ReadLine() (string, Error)

	// KlogConfigFolder returns the path of the klog config folder.
	KlogConfigFolder() File

	// Meta returns miscellaneous meta information.
	Meta() Meta

	// ReadInputs retrieves all input from the given file or bookmark names.
	ReadInputs(...FileOrBookmarkName) ([]klog.Record, Error)

	// RetrieveTargetFile returns the desired file, requiring that there is exactly one.
	RetrieveTargetFile(fileArg FileOrBookmarkName) (FileWithContents, Error)

	// ReconcileFile applies one or more reconcile handlers to a file and saves it.
	ReconcileFile(FileOrBookmarkName, []reconciling.Creator, ...reconciling.Reconcile) (*reconciling.Result, Error)

	// Now returns the current timestamp.
	Now() gotime.Time

	// ReadBookmarks returns all configured bookmarks of the user.
	ReadBookmarks() (BookmarksCollection, Error)

	// ManipulateBookmarks saves a modified bookmark collection.
	ManipulateBookmarks(func(BookmarksCollection) Error) Error

	// Execute attempts to run a command on the system.
	Execute(shellcmd.Command) Error

	// ExecutePlugin runs a plugin executable with the given arguments. The plugin
	// is connected to stdin, stdout and stderr. If the plugin exits with a non-zero
	// code, the returned error is a PluginExitError.
	ExecutePlugin(Plugin, []string) Error

	// Editors returns commands to launch a text editor on the system.
	// - The string is a user-specified command, if specified.
	// - The command list is a prioritised list of predefined commands.
	Editors() (string, []shellcmd.Command)

	// FileExplorers returns commands to launch a file explorer on the system.
	FileExplorers() []shellcmd.Command

	// Serialise returns the current styler + serialiser according to the user’s
	// style preferences.
	Serialise() (tf.Styler, TextSerialiser)

	// ConfigureSerialisation changes serialisation properties.
	ConfigureSerialisation(func(tf.Styler, bool) (tf.Styler, bool))

	// Debug takes a void function that is only executed in debug mode.
	Debug(func())

	// Config returns the current preferences.
	Config() Config
}

// NewContext creates a new Context object.
func NewContext(klogFolder File, meta Meta, styler tf.Styler, cfg Config) Context {
	parserEngine := parser.NewSerialParser()
	if cfg.CpuKernels.Value() > 1 {
		parserEngine = parser.NewParallelParser(cfg.CpuKernels.Value())
	}
	return &context{
		klogFolder,
		parserEngine,
		styler,
		NewSerialiser(styler, false),
		meta,
		cfg,
	}
}

type context struct {
	klogFolder File
	parser     parser.Parser
	styler     tf.Styler
	serialiser TextSerialiser
	meta       Meta
	config     Config
}

func (ctx *context) Print(text string) {
	fmt.Print(text)
}

func (ctx *context) ReadLine() (string, Error) {
	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		input := scanner.Text()
		return input, nil
	}
	return "", NewErrorWithCode(
		IO_ERROR,
		"Cannot process input",
		"Reading from stdin failed",
		nil,
	)
}

func (ctx *context) KlogConfigFolder() File {
	return ctx.klogFolder
}

func (ctx *context) Meta() Meta {
	return ctx.meta
}

func (ctx *context) ReadInputs(fileArgs ...FileOrBookmarkName) ([]klog.Record, Error) {
	bc, bErr := ctx.ReadBookmarks()
	if bErr != nil {
		return nil, bErr
	}
	files, rErr := retrieveFirst([]Retriever{
		(&StdinRetriever{ReadStdin}).Retrieve,
		(&FileRetriever{ReadFile, bc}).Retrieve,
	}, fileArgs...)
	if rErr != nil {
		return nil, rErr
	}
	if len(files) == 0 {
		return nil, NewErrorWithCode(
			NO_INPUT_ERROR,
			"No input given",
			"Please do one of the following:\n"+
				"    a) specify one or multiple file names or bookmark names\n"+
				"    b) pipe file contents via stdin\n"+
				"    c) set a default bookmark to read from",
			nil,
		)
	}
	var allRecords []klog.Record
	var allErrors []txt.Error
	for _, f := range files {
		records, _, errs := ctx.parser.Parse(f.Contents())
		for _, e := range errs {
			allErrors = append(allErrors, e.SetOrigin(f.Path()))
		}
		allRecords = append(allRecords, records...)
	}
	if len(allErrors) > 0 {
		return nil, NewParserErrors(allErrors)
	}
	return allRecords, nil
}

func (ctx *context) RetrieveTargetFile(fileArg FileOrBookmarkName) (FileWithContents, Error) {
	bc, err := ctx.ReadBookmarks()
	if err != nil {
		return nil, err
	}
	inputs, err := (&FileRetriever{ReadFile, bc}).Retrieve(fileArg)
	if err != nil {
		return nil, err
	}
	if len(inputs) == 0 {
		return nil, NewErrorWithCode(
			NO_TARGET_FILE,
			"No file specified",
			"Either specify a file name or bookmark name, or set a default bookmark",
			nil,
		)
	}
	return inputs[0], nil
}

func (ctx *context) ReconcileFile(fileArg FileOrBookmarkName, creators []reconciling.Creator, reconcile ...reconciling.Reconcile) (*reconciling.Result, Error) {
	target, err := ctx.RetrieveTargetFile(fileArg)
	if err != nil {
		return nil, err
	}
	records, blocks, errs := ctx.parser.Parse(target.Contents())
	for i, e := range errs {
		errs[i] = e.SetOrigin(target.Path())
	}
	if errs != nil {
		return nil, NewParserErrors(errs)
	}
	result, aErr := ApplyReconciler(records, blocks, creators, reconcile...)
	if aErr != nil {
		return nil, aErr
	}
	wErr := WriteToFile(target, result.AllSerialised)
	if wErr != nil {
		return nil, wErr
	}
	return result, nil
}

func ApplyReconciler(records []klog.Record, blocks []txt.Block, creators []reconciling.Creator, reconcile ...reconciling.Reconcile) (*reconciling.Result, Error) {
	reconciler := func() *reconciling.Reconciler {
		for _, createReconciler := range creators {
			// Both the creator and the created reconciler might be nil,
			// to indicate it’s not eligible.
			if createReconciler == nil {
				continue
			}
			r := createReconciler(records, blocks)
			if r != nil {
				return r
			}
		}
		return nil
	}()
	if reconciler == nil {
		return nil, NewErrorWithCode(
			LOGICAL_ERROR,
			"No such record",
			"Please create or specify a record for this operation",
			nil,
		)
	}
	for _, r := range reconcile {
		err := r(reconciler)
		if err != nil {
			return nil, NewErrorWithCode(
				LOGICAL_ERROR,
				"Manipulation failed",
				err.Error(),
				err,
			)
		}
	}
	result, err := reconciler.MakeResult()
	if err != nil {
		return nil, NewErrorWithCode(
			LOGICAL_ERROR,
			"Manipulation failed",
			err.Error(),
			err,
		)
	}
	return result, nil
}

func (ctx *context) Now() gotime.Time {
	return gotime.Now()
}

func (ctx *context) initialiseKlogFolder() Error {
	klogFolder := ctx.KlogConfigFolder()
	err := os.MkdirAll(klogFolder.Path(), 0700)
	if err != nil {
		return NewError(
			"Unable to initialise klog config folder",
			"Please create a klog config folder manually",
			err,
		)
	}
	return nil
}

func (ctx *context) ReadBookmarks() (BookmarksCollection, Error) {
	bookmarksDatabase, err := ReadFile(ctx.bookmarkDatabasePath())
	if err != nil {
		if os.IsNotExist(err.Original()) {
			// An absent bookmarks file is equivalent to an empty one.
			return NewEmptyBookmarksCollection(), nil
		}
		return nil, err
	}
	return NewBookmarksCollectionFromJson(bookmarksDatabase)
}

func (ctx *context) ManipulateBookmarks(manipulate func(BookmarksCollection) Error) Error {
	bc, bErr := ctx.ReadBookmarks()
	if bErr != nil {
		return bErr
	}
	mErr := manipulate(bc)
	if mErr != nil {
		return mErr
	}
	iErr := ctx.initialiseKlogFolder()
	if iErr != nil {
		return iErr
	}
	return WriteToFile(ctx.bookmarkDatabasePath(), bc.ToJson())
}

func (ctx *context) bookmarkDatabasePath() File {
	return Join(ctx.KlogConfigFolder(), BOOKMARKS_FILE_NAME)
}

func (ctx *context) Execute(cmd shellcmd.Command) Error {
	c := exec.Command(cmd.Bin, cmd.Args...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	err := c.Run()
	if err == nil {
		return nil
	}
	return NewError(
		"Failed to run command",
		"The command exited with non-zero status",
		err,
	)
}

func (ctx *context) ExecutePlugin(plugin Plugin, args []string) Error {
	c := exec.Command(plugin.Path, args...)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Env = append(os.Environ(), ctx.pluginEnv()...)

	// On Ctrl-C, the terminal sends the interrupt signal to both klog and the
	// plugin. klog ignores it while the plugin runs, so that the plugin can handle
	// it as it sees fit, and klog can still forward the plugin’s exit code.
	// (Using `Notify` instead of `Ignore` matters: ignored signals would be
	// inherited by the plugin process.)
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	err := c.Run()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return NewPluginExitError(exitErr.ExitCode())
	}
	return NewError(
		"Failed to run plugin",
		"Plugin: "+plugin.Path,
		err,
	)
}

// pluginEnv returns environment variables that are passed to plugins.
func (ctx *context) pluginEnv() []string {
	env := []string{
		// Point to the resolved config folder, so that klog invocations from within
		// the plugin behave the same as the parent invocation.
		"KLOG_CONFIG_HOME=" + ctx.klogFolder.Path(),
		"KLOG_VERSION=" + ctx.meta.BuildInfo.Version,
	}
	if bin, err := os.Executable(); err == nil {
		env = append(env, "KLOG_BIN="+bin)
	}
	return env
}

func (ctx *context) Editors() (string, []shellcmd.Command) {
	configuredEditor := ""
	ctx.config.Editor.Unwrap(func(s string) {
		configuredEditor = s
	})
	return configuredEditor, POTENTIAL_EDITORS
}

func (ctx *context) FileExplorers() []shellcmd.Command {
	return POTENTIAL_FILE_EXLORERS
}

func (ctx *context) Serialise() (tf.Styler, TextSerialiser) {
	return ctx.styler, ctx.serialiser
}

func (ctx *context) ConfigureSerialisation(fn func(tf.Styler, bool) (tf.Styler, bool)) {
	styler, decimalDuration := fn(ctx.styler, ctx.serialiser.DecimalDuration)
	ctx.styler = styler
	ctx.serialiser = NewSerialiser(styler, decimalDuration)
}

func (ctx *context) Debug(task func()) {
	if ctx.config.IsDebug.Value() {
		task()
	}
}

func (ctx *context) Config() Config {
	return ctx.config
}
