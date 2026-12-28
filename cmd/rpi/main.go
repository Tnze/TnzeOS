// Command rpi builds the Raspberry Pi Zero W boot artifacts from bundles/rpi.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/bundles/rpi"
)

var (
	target    = flag.String("target", "target", "The output path")
	jobs      = flag.Uint("j", uint(runtime.NumCPU()), "The concurrent jobs number")
	indexFile = flag.String("index", filepath.Join("target", "index.json"), "Path of the index.json describing upstream packages")
	bundleDir = flag.String("bundle", "", "Use a sources bundle directory instead of the index")
	debug     = flag.Bool("debug", false, "Enable verbose log")
)

func main() {
	flag.Parse()

	w := os.Stderr
	logLevel := slog.LevelInfo
	if *debug {
		logLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(
		tint.NewTextHandler(w, &tint.Options{
			Level:      logLevel,
			TimeFormat: time.Kitchen,
			NoColor:    !isatty.IsTerminal(w.Fd()),
		}),
	))

	prebuilts, err := bootstrap.FromPrebuilts(filepath.Join(*target, "prebuilts"))
	if err != nil {
		slog.Error("Failed to read prebuilts bundle", "err", err)
		os.Exit(1)
	}

	opt := source.Option(source.WithIndex(*indexFile))
	if *bundleDir != "" {
		opt = source.WithBundle(*bundleDir)
	}

	sourceManager, err := source.NewSourceManager(*target, prebuilts, opt)
	if err != nil {
		slog.Error("Failed to create source manager", "err", err)
		os.Exit(1)
	}

	bundle, err := rpi.FromSource(prebuilts, sourceManager)
	if err != nil {
		slog.Error("Failed to resolve packages", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := sourceManager.Download(ctx); err != nil {
		slog.Error("Failed to download source packages", "err", err)
		os.Exit(1)
	}

	for _, pkg := range bundle.Images() {
		out, err := run(ctx, pkg)
		if err != nil {
			slog.Error("Failed to build filesystem image", "pkg", pkg.Name(), "err", err)
			os.Exit(1)
		}
		slog.Info("Build success", "pkg", pkg.Name(), "out", out)
	}
}

func run(ctx context.Context, pkg build.Pkg) (string, error) {
	jobServer, err := exec.NewJobServer()
	if err != nil {
		return "", fmt.Errorf("failed to create jobserver: %w", err)
	}

	for i := *jobs; i > 0; i-- {
		if err := jobServer.Increase('+'); err != nil {
			_ = jobServer.Close()
			return "", fmt.Errorf("failed to put tokens into jobserver: %w", err)
		}
	}

	executor := exec.NewBubbleWrapExecutor(jobServer, *target)
	if err := executor.Build(ctx, pkg); err != nil {
		_ = jobServer.Close()
		return "", err
	}

	if err := jobServer.Close(); err != nil {
		return "", fmt.Errorf("failed to close jobserver: %w", err)
	}

	out, err := executor.OutputPath(pkg)
	if err != nil {
		return "", fmt.Errorf("failed to resolve output path: %w", err)
	}
	return out, nil
}
