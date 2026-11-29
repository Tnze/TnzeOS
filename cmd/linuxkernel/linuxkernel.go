package main

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/common"
	"github.com/Tnze/TnzeOS/pkgs/bc"
	"github.com/Tnze/TnzeOS/pkgs/flex"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// kernelOptions selects the kernel configuration and build mode.
type kernelOptions struct {
	// Arch is the kernel architecture name, e.g. "x86".
	Arch string
	// Defconfig is the configuration target, e.g. "tinyconfig".
	Defconfig string
	// Modules builds and installs loadable modules when true.
	Modules bool
}

// newKernel returns the Linux kernel package described by opts. It builds flex
// and bc from source first, because the kernel source tarball does not ship
// their generated files.
func newKernel(prebuilts *common.HostPrebuiltPkgs, opts kernelOptions) (build.Pkg, error) {
	flexPkg := &flex.FlexPkg{
		Source: sourcePkg("flex", flex.Version, "dl/flex-2.6.4.tar.lz"),
	}
	bcPkg := &bc.BcPkg{
		Source: sourcePkg("bc", bc.Version, "dl/bc-1.08.2.tar.gz"),
	}
	kernel := &linux.KernelPkg{
		Source:    sourcePkg("linux", linux.Version, "dl/linux-7.3.1.tar.xz"),
		Arch:      opts.Arch,
		Defconfig: opts.Defconfig,
		NoModules: !opts.Modules,
		Flex:      flexPkg,
		BC:        bcPkg,
	}

	for _, src := range []*source.SourcePkg{flexPkg.Source, bcPkg.Source, kernel.Source} {
		if err := build.Fill(src, prebuilts); err != nil {
			return nil, fmt.Errorf("fill source %s: %w", src.Name, err)
		}
	}
	for _, pkg := range []build.Pkg{flexPkg, bcPkg} {
		if err := build.Fill(pkg, prebuilts); err != nil {
			return nil, fmt.Errorf("fill %s: %w", pkg.Descriptor().Name, err)
		}
	}
	if err := build.Fill(kernel, prebuilts); err != nil {
		return nil, err
	}
	return kernel, nil
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}
