// Build a target base environment: a host toolchain and a target sysroot.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	targetDir := flag.String("target", "target", "target directory")
	jobs := flag.Int("j", runtime.NumCPU(), "number of parallel build jobs")
	libc := flag.String("libc", "musl", "target C library: glibc or musl")
	triplet := flag.String("triplet", "x86_64-linux-musl", "GNU triplet of the target")
	arch := flag.String("arch", "x86", "kernel arch name used for headers")
	buildTriplet := flag.String("build", "x86_64-pc-linux-gnu", "GNU triplet of the build machine")
	flag.Parse()
	if *jobs < 1 {
		slog.Error("-j must be at least 1", "j", *jobs)
		os.Exit(2)
	}

	sources := base.Sources{
		Binutils: sourcePkg("binutils", "2.47", "dl/binutils-2.47.tar.lz"),
		GCC:      sourcePkg("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz"),
		Linux:    sourcePkg("linux", "7.3.1", "dl/linux-7.3.1.tar.xz"),
		Rsync:    sourcePkg("rsync", "3.5.2", "dl/rsync-3.5.2.tar.gz"),
	}
	switch base.Kind(*libc) {
	case base.GLibC:
		sources.LibC = sourcePkg("glibc", "2.44", "dl/glibc-2.44.tar.xz")
	case base.Musl:
		sources.LibC = sourcePkg("musl", "1.2.6", "dl/musl-1.2.6.tar.gz")
	default:
		slog.Error("unknown -libc", "libc", *libc)
		os.Exit(2)
	}

	baseEnv, err := base.New(common.Prebuilt(), base.Options{
		Kind:       base.Kind(*libc),
		Target:     *triplet,
		KernelArch: *arch,
		Build:      *buildTriplet,
		Sources:    sources,
	})
	if err != nil {
		slog.Error("Failed to prepare base packages", "err", err)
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

	// Building the host bundle builds the toolchain and the sysroot members;
	// building the sysroot explicitly materializes it as well.
	slog.Info("Building base host bundle", "libc", *libc, "triplet", *triplet)
	if err := executor.Build(context.Background(), baseEnv.Host); err != nil {
		slog.Error("Failed to build base host bundle", "err", err)
		os.Exit(1)
	}
	slog.Info("Building base sysroot bundle", "libc", *libc, "triplet", *triplet)
	if err := executor.Build(context.Background(), baseEnv.Sysroot); err != nil {
		slog.Error("Failed to build base sysroot bundle", "err", err)
		os.Exit(1)
	}
	slog.Info("Base environment built", "target", baseEnv.Target)
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{Name: name, Version: version, Path: path}
}
