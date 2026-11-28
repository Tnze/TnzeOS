package main

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

type ToolchainPkgs struct {
	GMP, MPFR, MPC build.Pkg
	GCC            build.Pkg

	Python build.Pkg
}

// toolcahinPkgs builds the toolchain packages from source.
//
// The dependency fields of each package are filled by reflection, resolving
// the `dep-name` tags against the prebuilt host tools and the packages built
// earlier in the chain. Packages are created in dependency order so that, for
// example, MPFR can be filled with the GMP built just before it.
func toolcahinPkgs(prebuilts *HostPrebuiltPkgs) (pkgs ToolchainPkgs, err error) {
	providers := []any{prebuilts, &pkgs}

	pkgs.GMP = &gmp.GMPPkg{
		Source: sourcePkg("gmp", "6.3.0", "dl/gmp-6.3.0.tar.xz"),
	}
	if err := build.Fill(pkgs.GMP, providers...); err != nil {
		return pkgs, err
	}

	pkgs.MPFR = &mpfr.MPFRPkg{
		Source: sourcePkg("mpfr", "4.2.2", "dl/mpfr-4.2.2.tar.xz"),
	}
	if err := build.Fill(pkgs.MPFR, providers...); err != nil {
		return pkgs, err
	}

	pkgs.MPC = &mpc.MPCPkg{
		Source: sourcePkg("mpc", "1.4.0", "dl/mpc-1.4.0.tar.xz"),
	}
	if err := build.Fill(pkgs.MPC, providers...); err != nil {
		return pkgs, err
	}

	pkgs.GCC = &gcc.GCCPkg{
		Source: sourcePkg("gcc", "16.2.0", "dl/gcc-16.2.0.tar.xz"),
	}
	if err := build.Fill(pkgs.GCC, providers...); err != nil {
		return pkgs, err
	}

	return pkgs, nil
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}
