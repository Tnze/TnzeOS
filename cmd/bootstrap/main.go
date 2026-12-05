package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
)

var (
	target = flag.String("target", "target", "The output path")
	arch   = flag.String("arch", runtime.GOARCH, "The target arch")
	jobs   = flag.Uint("j", uint(runtime.NumCPU()), "The concurrent jobs number")
)

func main() {
	flag.Parse()
	slog.SetLogLoggerLevel(slog.LevelInfo)

	prebuilts, err := bootstrap.FromPrebuilts(filepath.Join(*target, "prebuilts"))
	if err != nil {
		slog.Error("Failed to read prebuilts bundle", "err", err)
		os.Exit(1)
	}

	sourceManager := source.NewSourceManager(*target)
	targetPkg, err := bootstrap.FromSource(prebuilts, sourceManager)
	if err != nil {
		slog.Error("Failed to create bootstrap bundle form source", "err", err)
		os.Exit(1)
	}

	tarball := targetPkg.Tarball(".tar.gz")
	if err := build.FillDeps(prebuilts, nil, tarball); err != nil {
		slog.Error("Failed to fill dependencies for tarball pkg", "err", err)
		os.Exit(1)
	}

	if err := run(tarball); err != nil {
		slog.Error("Failed to build bootstrap bundle", "err", err)
		os.Exit(1)
	}

	out := filepath.Join(*target, build.OutputPath(tarball))
	slog.Info("Build success", "out", out)
}

func run(targetPkg build.Pkg) error {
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
	if err := executor.Build(context.Background(), targetPkg); err != nil {
		_ = jobServer.Close()
		return err
	}

	if err := jobServer.Close(); err != nil {
		return fmt.Errorf("failed to close jobserver: %w", err)
	}

	return nil
}
