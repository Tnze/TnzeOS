// Build a Linux kernel with the prebuilt host toolchain.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/common"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	targetDir := flag.String("target", "target", "target directory")
	jobs := flag.Int("j", runtime.NumCPU(), "number of parallel build jobs")
	arch := flag.String("arch", "x86", "kernel architecture name")
	defconfig := flag.String("config", "tinyconfig", "kernel configuration target")
	modules := flag.Bool("modules", false, "build and install loadable modules")
	flag.Parse()
	if *jobs < 1 {
		slog.Error("-j must be at least 1", "j", *jobs)
		os.Exit(2)
	}

	kernel, err := newKernel(common.Prebuilt(), kernelOptions{
		Arch:      *arch,
		Defconfig: *defconfig,
		Modules:   *modules,
	})
	if err != nil {
		slog.Error("Failed to prepare kernel package", "err", err)
		os.Exit(1)
	}

	j, err := exec.NewJobServer()
	if err != nil {
		slog.Error("Failed to create job server", "err", err)
		os.Exit(1)
	}
	for i := 0; i < *jobs; i++ {
		j.Increase('+')
	}

	executor := exec.NewBubbleWrapExecutor(j, *targetDir)

	slog.Info("Start building pkg", "name", kernel.Descriptor().Name,
		"config", *defconfig, "arch", *arch)
	if err := executor.Build(context.Background(), kernel); err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
	slog.Info("Kernel built", "name", build.FullName(kernel),
		"path", build.OutputPath(kernel))
}
