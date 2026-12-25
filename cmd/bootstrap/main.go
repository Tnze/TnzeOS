package main

import (
	"context"
	"errors"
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
)

var (
	target    = flag.String("target", "target", "The output path")
	arch      = flag.String("arch", runtime.GOARCH, "The target arch")
	jobs      = flag.Uint("j", uint(runtime.NumCPU()), "The concurrent jobs number")
	indexFile = flag.String("index", filepath.Join("target", "index.json"), "Path of the index.json describing upstream packages")
	bundleDir = flag.String("bundle", "", "Use a sources bundle directory instead of the index")
	genBundle = flag.String("gen-bundle", "", "Generate a sources bundle into this directory (empty to skip)")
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

	targetPkg, err := bootstrap.FromSource(prebuilts, sourceManager, &bootstrap.BundleOptions{
		Arch: *arch,
	})
	if err != nil {
		slog.Error("Failed to create bootstrap bundle form source", "err", err)
		os.Exit(1)
	}

	tarball := &TarballPkg{
		filename: fmt.Sprintf("bootstrap-%s.tar.gz", *arch),
		bundle:   targetPkg,
	}
	if err := errors.Join(
		build.Assign(&tarball.Tar, prebuilts, "tar"),
		build.Assign(&tarball.Bash, prebuilts, "bash"),
		build.Assign(&tarball.GZip, prebuilts, "gzip"),
		build.Assign(&tarball.XZ, prebuilts, "xz"),
		build.Assign(&tarball.LZip, prebuilts, "clzip|lzip"),
		build.Assign(&tarball.ZSTD, prebuilts, "zstd"),
	); err != nil {
		slog.Error("Failed to fill dependencies for tarball pkg", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if *genBundle != "" {
		if err := sourceManager.GenerateBundle(ctx, *genBundle); err != nil {
			slog.Error("Failed to generate sources bundle", "err", err)
			os.Exit(1)
		}
	}

	if err := sourceManager.Download(ctx); err != nil {
		slog.Error("Failed to download source packages", "err", err)
		os.Exit(1)
	}

	if out, err := run(ctx, tarball); err != nil {
		slog.Error("Failed to build bootstrap bundle", "err", err)
		os.Exit(1)
	} else {
		slog.Info("Build success", "out", out)
	}
}

func run(ctx context.Context, targetPkg build.Pkg) (string, error) {
	jobServer, err := exec.NewJobServer()
	if err != nil {
		return "", fmt.Errorf("failed to create jobserver: %w", err)
	}

	for i := *jobs; i > 0; i-- {
		if err := jobServer.Increase('+'); err != nil {
			return "", fmt.Errorf("failed to put tokens into jobserver: %w", err)
		}
	}

	executor := exec.NewBubbleWrapExecutor(jobServer, *target)
	if err := executor.Build(ctx, targetPkg); err != nil {
		_ = jobServer.Close()
		return "", err
	}

	if err := jobServer.Close(); err != nil {
		return "", fmt.Errorf("failed to close jobserver: %w", err)
	}

	out, err := executor.OutputPath(targetPkg)
	if err != nil {
		return "", fmt.Errorf("failed to resolve output path: %w", err)
	}
	return out, nil
}
