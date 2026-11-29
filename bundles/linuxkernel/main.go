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
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/source"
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

	prebuilts := prebuiltPkgs()
	providers := []any{&prebuilts}

	// flex and bc are not part of the prebuilt set, so build them from source
	// with the prebuilt compiler before the kernel needs them.
	flex := &gnu.AutoconfPkg{
		Source:        sourcePkg("flex", "2.6.4", "dl/flex-2.6.4.tar.lz"),
		ConfigureArgs: []string{"--prefix=/usr"},
	}
	bc := &gnu.AutoconfPkg{
		Source:        sourcePkg("bc", "1.08.2", "dl/bc-1.08.2.tar.gz"),
		ConfigureArgs: []string{"--prefix=/usr"},
		// The out-of-tree build wants to regenerate the pre-built .info files,
		// which needs makeinfo and writes to the read-only source tree. Leave
		// the shipped .info files alone.
		MakeArgs: []string{"MAKEINFO=true"},
	}
	kernel := &linux.KernelPkg{
		Source:    sourcePkg("linux", linux.Version, "dl/linux-7.3.1.tar.xz"),
		Arch:      *arch,
		Defconfig: *defconfig,
		NoModules: !*modules,
		Flex:      flex,
		BC:        bc,
	}

	for _, src := range []*source.SourcePkg{flex.Source, bc.Source, kernel.Source} {
		if err := build.Fill(src, providers...); err != nil {
			slog.Error("Failed to prepare source package", "name", src.Name, "err", err)
			os.Exit(1)
		}
	}
	for _, pkg := range []build.Pkg{flex, bc} {
		if err := build.Fill(pkg, providers...); err != nil {
			slog.Error("Failed to prepare build tool", "name", pkg.Descriptor().Name, "err", err)
			os.Exit(1)
		}
	}
	if err := build.Fill(kernel, providers...); err != nil {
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

	slog.Info("Start building pkg", "name", kernel.Descriptor().Name, "config", *defconfig, "arch", *arch)
	if err := executor.Build(context.Background(), kernel); err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
	slog.Info("Kernel built", "name", build.FullName(kernel),
		"path", build.OutputPath(kernel))
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}
