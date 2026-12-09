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
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
)

var (
	target = flag.String("target", "target", "The output path")
	arch   = flag.String("arch", runtime.GOARCH, "The target arch")
	jobs   = flag.Uint("j", uint(runtime.NumCPU()), "The concurrent jobs number")
	debug  = flag.Bool("debug", false, "Enable verbose log")

	fixPrebuilts = flag.Bool("fixprebuilts", false, "Rename unmached prebuilt packages")
)

func main() {
	flag.Parse()

	w := os.Stderr
	logLevel := slog.LevelInfo
	if *debug {
		slog.SetLogLoggerLevel(slog.LevelDebug)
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

	sourceManager := source.NewSourceManager(*target, prebuilts)
	targetPkg, err := bootstrap.FromSource(prebuilts, sourceManager, &bootstrap.BundleOptions{
		Arch: *arch,
	})
	if err != nil {
		slog.Error("Failed to create bootstrap bundle form source", "err", err)
		os.Exit(1)
	}

	tarball := targetPkg.Tarball(".tar.gz")
	if err := build.FillDeps(prebuilts, nil, tarball); err != nil {
		slog.Error("Failed to fill dependencies for tarball pkg", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	for {
		if err := run(ctx, tarball); err != nil {
			if !*fixPrebuilts {
				slog.Error("Failed to build bootstrap bundle", "err", err)
				os.Exit(1)
			}

			if err2, ok := errors.AsType[prebuilt.ErrNotBuilt](err); ok {
				pkg := err2.Pkg
				source := filepath.Join(*target, "prebuilts", pkg.Name+"-"+pkg.Version+"-"+pkg.Hash)
				target := filepath.Join(*target, build.OutputPath(pkg))

				if err := os.Rename(source, target); err != nil {
					slog.Error("Failed to rename prebuilt pkg", "source", source, "target", target, "err", err)
					os.Exit(1)
				}
				slog.Warn("Renamed prebuilt pkg", "source", source, "target", target)
				continue
			}
			os.Exit(1)
		}

		break
	}

	out := filepath.Join(*target, build.OutputPath(tarball))
	slog.Info("Build success", "out", out)
}

func run(ctx context.Context, targetPkg build.Pkg) error {
	jobServer, err := exec.NewJobServer()
	if err != nil {
		return fmt.Errorf("failed to create jobserver: %w", err)
	}

	for i := *jobs; i > 0; i-- {
		if err := jobServer.Increase('+'); err != nil {
			return fmt.Errorf("failed to put tokens into jobserver: %w", err)
		}
	}

	executor := exec.NewBubbleWrapExecutor(jobServer, *target)
	if err := executor.Build(ctx, targetPkg); err != nil {
		_ = jobServer.Close()
		return err
	}

	if err := jobServer.Close(); err != nil {
		return fmt.Errorf("failed to close jobserver: %w", err)
	}

	return nil
}
