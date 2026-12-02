package main

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/common"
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

// newRISCVHelloWorld builds a riscv64 cross toolchain and a minimal riscv64
// target rootfs.
func newRISCVHelloWorld(prebuilts *common.HostPrebuiltPkgs) (build.Pkg, error) {
	providers := []any{prebuilts}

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
		return nil, err
	}

	// Build a few target programs with the cross compiler.
	coreutilsSrc := sourcePkg("coreutils", "9.12", "dl/coreutils-9.12.tar.xz")
	bashSrc := sourcePkg("bash", "5.3", "dl/bash-5.3.tar.gz")
	for _, src := range []*source.SourcePkg{coreutilsSrc, bashSrc} {
		if err := build.Fill(src, providers...); err != nil {
			return nil, err
		}
	}

	targetCoreutils := &coreutils.CoreutilsPkg{
		Source:         coreutilsSrc,
		Target:         targetTriplet,
		Build:          buildTriplet,
		CC:             toolchain.GCC,
		TargetBinUtils: toolchain.Binutils,
		BuildCC:        &prebuilts.GCC,
		LibC:           toolchain.LibC,
		KernelHeaders:  toolchain.Headers,
	}
	if err := build.Fill(targetCoreutils, providers...); err != nil {
		return nil, err
	}

	targetBash := &bash.BashPkg{
		Source:         bashSrc,
		Target:         targetTriplet,
		Build:          buildTriplet,
		CC:             toolchain.GCC,
		TargetBinUtils: toolchain.Binutils,
		BuildCC:        &prebuilts.GCC,
		LibC:           toolchain.LibC,
		KernelHeaders:  toolchain.Headers,
	}
	if err := build.Fill(targetBash, providers...); err != nil {
		return nil, err
	}

	hello := &HelloPkg{
		Target:         targetTriplet,
		CC:             toolchain.GCC,
		TargetBinUtils: toolchain.Binutils,
		LibC:           toolchain.LibC,
		KernelHeaders:  toolchain.Headers,
	}
	if err := build.Fill(hello, providers...); err != nil {
		return nil, err
	}

	rootfs := &RootfsPkg{
		LibC:            toolchain.LibC,
		TargetCoreUtils: targetCoreutils,
		TargetBash:      targetBash,
		Hello:           hello,
	}
	if err := build.Fill(rootfs, providers...); err != nil {
		return nil, err
	}
	return rootfs, nil
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}

// HelloPkg cross compiles a small test program for the target.
type HelloPkg struct {
	Base build.Pkg `dep-type:"build" dep-name:"base"`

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
	Base build.Pkg `dep-type:"build" dep-name:"base"`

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
