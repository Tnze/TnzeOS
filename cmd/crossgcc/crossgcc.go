package main

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// crossOptions describes the cross toolchain to build.
type crossOptions struct {
	// Target is the GNU triplet of the produced toolchain, e.g.
	// "aarch64-linux-gnu".
	Target string
	// KernelArch is the kernel arch name used to install headers.
	KernelArch string
	// Build is the GNU triplet of the build machine.
	Build string
}

func newCrossGCC(prebuilts *common.HostPrebuiltPkgs, opts crossOptions) (build.Pkg, error) {
	toolchain, err := gcc.NewCrossToolchain(gcc.CrossToolchainOptions{
		Target:     opts.Target,
		KernelArch: opts.KernelArch,
		Build:      opts.Build,
		Providers:  []any{prebuilts},
		Binutils:   sourcePkg("binutils", "2.47", "dl/binutils-2.47.tar.lz"),
		GCC:        sourcePkg("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz"),
		GLibC:      sourcePkg("glibc", "2.44", "dl/glibc-2.44.tar.xz"),
		Linux:      sourcePkg("linux", "7.3.1", "dl/linux-7.3.1.tar.xz"),
		Rsync:      sourcePkg("rsync", "3.5.2", "dl/rsync-3.5.2.tar.gz"),
	})
	if err != nil {
		return nil, err
	}
	return toolchain.GCC, nil
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}
