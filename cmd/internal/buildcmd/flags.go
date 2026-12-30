// Package buildcmd implements the shared CLI driver for bundle build commands.
package buildcmd

import (
	"flag"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
)

// Options holds the common command line flags shared by all bundle commands.
type Options struct {
	Target    string
	Jobs      uint
	IndexFile string
	BundleDir string
	GenBundle string
	Debug     bool
}

// BindFlags registers the common flags on fs and returns the bound options.
func BindFlags(fs *flag.FlagSet) *Options {
	opts := &Options{}
	fs.StringVar(&opts.Target, "target", "target", "The output path")
	fs.UintVar(&opts.Jobs, "j", uint(runtime.NumCPU()), "The concurrent jobs number (ignored when an inherited JobServer is available)")
	fs.StringVar(&opts.IndexFile, "index", "", "Path of the index.json describing upstream packages (default <target>/index.json)")
	fs.StringVar(&opts.BundleDir, "bundle", "", "Use a sources bundle directory instead of the index")
	fs.StringVar(&opts.GenBundle, "gen-bundle", "", "Generate a sources bundle into this directory (empty to skip)")
	fs.BoolVar(&opts.Debug, "debug", false, "Enable verbose log")
	return opts
}

// SetupLogger configures the default slog logger.
func SetupLogger(debug bool) {
	w := os.Stderr
	logLevel := slog.LevelInfo
	if debug {
		logLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(
		tint.NewTextHandler(w, &tint.Options{
			Level:      logLevel,
			TimeFormat: time.Kitchen,
			NoColor:    !isatty.IsTerminal(w.Fd()),
		}),
	))
}
