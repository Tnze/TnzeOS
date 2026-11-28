// Build a basic bootstrap environment
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
)

const (
	crossTarget = "aarch64-linux-gnu"
	crossArch   = "arm64"
	crossBuild  = "x86_64-pc-linux-gnu"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	prebuilts := prebuiltPkgs()
	toolchain, err := gcc.NewCrossToolchain(gcc.CrossToolchainOptions{
		Target:     crossTarget,
		KernelArch: crossArch,
		Build:      crossBuild,
		Providers:  []any{&prebuilts},
		Binutils:   sourcePkg("binutils", "2.47", "dl/binutils-2.47.tar.lz"),
		GCC:        sourcePkg("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz"),
		GLibC:      sourcePkg("glibc", "2.44", "dl/glibc-2.44.tar.xz"),
		Linux:      sourcePkg("linux", "7.3.1", "dl/linux-7.3.1.tar.xz"),
		Rsync:      sourcePkg("rsync", "3.5.2", "dl/rsync-3.5.2.tar.gz"),
	})
	if err != nil {
		slog.Error("Failed to prepare cross toolchain packages", "err", err)
		os.Exit(1)
	}
	targetPkg := toolchain.GCC

	j, _ := exec.NewJobServer()
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	executor := exec.NewBubbleWrapExecutor(j, "target")

	slog.Info("Start building pkg", "name", targetPkg.Descriptor().Name)
	err = executor.Build(context.Background(), targetPkg)
	if err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}
