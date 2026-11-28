// Build a riscv64 cross toolchain and a minimal riscv64 target environment.
package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bash"
	"github.com/Tnze/TnzeOS/pkgs/gnu/coreutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const (
	targetTriplet = "riscv64-linux-gnu"
	kernelArch    = "riscv"
	buildTriplet  = "x86_64-pc-linux-gnu"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelInfo)

	prebuilts := prebuiltPkgs()
	providers := []any{&prebuilts}

	// Cross toolchain: binutils -> headers -> gcc-initial -> glibc -> gcc.
	toolchain, err := gcc.NewCrossToolchain(gcc.CrossToolchainOptions{
		Target:     targetTriplet,
		KernelArch: kernelArch,
		Build:      buildTriplet,
		Providers:  providers,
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

	// Build a few target programs with the cross compiler.
	coreutilsSrc := sourcePkg("coreutils", "9.12", "dl/coreutils-9.12.tar.xz")
	bashSrc := sourcePkg("bash", "5.3", "dl/bash-5.3.tar.gz")
	for _, src := range []*source.SourcePkg{coreutilsSrc, bashSrc} {
		if err := build.Fill(src, providers...); err != nil {
			slog.Error("Failed to fill source package", "name", src.Name, "err", err)
			os.Exit(1)
		}
	}

	targetCoreutils := &coreutils.CoreutilsPkg{
		Source:         coreutilsSrc,
		Target:         targetTriplet,
		Build:          buildTriplet,
		CC:             toolchain.GCC,
		TargetBinUtils: toolchain.Binutils,
		LibC:           toolchain.GLibC,
		KernelHeaders:  toolchain.Headers,
	}
	if err := build.Fill(targetCoreutils, providers...); err != nil {
		slog.Error("Failed to prepare coreutils package", "err", err)
		os.Exit(1)
	}

	targetBash := &bash.BashPkg{
		Source:         bashSrc,
		Target:         targetTriplet,
		Build:          buildTriplet,
		CC:             toolchain.GCC,
		TargetBinUtils: toolchain.Binutils,
		LibC:           toolchain.GLibC,
		KernelHeaders:  toolchain.Headers,
	}
	if err := build.Fill(targetBash, providers...); err != nil {
		slog.Error("Failed to prepare bash package", "err", err)
		os.Exit(1)
	}

	hello := &HelloPkg{
		Target:         targetTriplet,
		CC:             toolchain.GCC,
		TargetBinUtils: toolchain.Binutils,
		LibC:           toolchain.GLibC,
		KernelHeaders:  toolchain.Headers,
	}
	if err := build.Fill(hello, providers...); err != nil {
		slog.Error("Failed to prepare hello package", "err", err)
		os.Exit(1)
	}

	// Compose the built target packages into a single root filesystem.
	rootfs := &RootfsPkg{
		LibC:            toolchain.GLibC,
		TargetCoreUtils: targetCoreutils,
		TargetBash:      targetBash,
		Hello:           hello,
	}
	if err := build.Fill(rootfs, providers...); err != nil {
		slog.Error("Failed to prepare rootfs package", "err", err)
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

	slog.Info("Start building pkg", "name", rootfs.Descriptor().Name)
	if err := executor.Build(context.Background(), rootfs); err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}

// HelloPkg cross compiles a small test program for the target.
type HelloPkg struct {
	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	// HostMPC provides the host GMP/MPFR/MPC libraries needed by the cross
	// compiler's cc1 at runtime.
	HostMPC build.Pkg `dep-type:"build" dep-name:"mpc"`

	CC             build.Pkg `dep-type:"build"`
	TargetBinUtils build.Pkg `dep-type:"build"`
	// The target libc is needed for linking and at runtime.
	LibC build.Pkg `dep-type:"sysroot,runtime"`
	// Kernel headers are only needed to compile.
	KernelHeaders build.Pkg `dep-type:"sysroot"`

	Target string
}

// Descriptor implements [build.Pkg].
func (h *HelloPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("hello", "1.0.0", build.CategoryDefault, h)
	desc.Config = h.Target
	return desc
}

// Evaluate implements [build.Pkg].
func (h *HelloPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	script := `cat > /build/hello.c <<'EOF'
#include <stdio.h>

int main(void)
{
	puts("hello, riscv64!");
	return 0;
}
EOF
` + h.Target + `-gcc -O2 -o ` + filepath.Join(ctx.Output(), "hello") + ` /build/hello.c`
	return ctx.Run("bash", "-c", script)
}

var _ build.Pkg = (*HelloPkg)(nil)

// RootfsPkg merges the target runtime packages into one root directory.
type RootfsPkg struct {
	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`

	// These are the packages that make up the final target system.
	LibC            build.Pkg `dep-type:"runtime"`
	TargetCoreUtils build.Pkg `dep-type:"runtime"`
	TargetBash      build.Pkg `dep-type:"runtime"`
	Hello           build.Pkg `dep-type:"runtime"`
}

// Descriptor implements [build.Pkg].
func (r *RootfsPkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("riscv-helloworld", "1.0.0", build.CategoryDefault, r)
}

// Evaluate implements [build.Pkg].
func (r *RootfsPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	// The runtime dependencies are mounted at /sysroot.
	if err := ctx.Run("cp", "-a", "/sysroot/.", ctx.Output()); err != nil {
		return err
	}
	// Provide a POSIX shell for scripts.
	return ctx.Run("ln", "-sfn", "bash", filepath.Join(ctx.Output(), "usr", "bin", "sh"))
}

var _ build.Pkg = (*RootfsPkg)(nil)
