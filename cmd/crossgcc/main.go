// Build an aarch64 cross toolchain.
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/common"
)

const (
	crossTarget = "aarch64-linux-gnu"
	crossArch   = "arm64"
	crossBuild  = "x86_64-pc-linux-gnu"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	targetPkg, err := newCrossGCC(common.Prebuilt(), crossOptions{
		Target:     crossTarget,
		KernelArch: crossArch,
		Build:      crossBuild,
	})
	if err != nil {
		slog.Error("Failed to prepare cross toolchain packages", "err", err)
		os.Exit(1)
	}

	j, err := exec.NewJobServer()
	if err != nil {
		slog.Error("Failed to create job server", "err", err)
		os.Exit(1)
	}
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	executor := exec.NewBubbleWrapExecutor(j, "target")

	slog.Info("Start building pkg", "name", targetPkg.Descriptor().Name)
	if err := executor.Build(context.Background(), targetPkg); err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}
