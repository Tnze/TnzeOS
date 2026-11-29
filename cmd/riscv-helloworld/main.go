// Build a riscv64 cross toolchain and a minimal riscv64 target environment.
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/common"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	pkg, err := newRISCVHelloWorld(common.Prebuilt())
	if err != nil {
		slog.Error("Failed to prepare riscv toolchain packages", "err", err)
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

	slog.Info("Start building pkg", "name", pkg.Descriptor().Name)
	if err := executor.Build(context.Background(), pkg); err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}
