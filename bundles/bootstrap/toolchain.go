package main

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

type ToolchainPkgs struct {
	GMP, MPFR, MPC build.Pkg
	GCC            build.Pkg

	Python build.Pkg
}

func toolcahinPkgs(prebuilts *HostPrebuiltPkgs) (pkgs ToolchainPkgs) {
	pkgs.GMP = &gmp.GMPPkg{
		Source:    sourcePkg("gmp", "6.3.0", "dl/gmp-6.3.0.tar.xz"),
		Shell:     &prebuilts.Bash,
		CoreUtils: &prebuilts.CoreUtils,
		Sed:       &prebuilts.Sed,
		Grep:      &prebuilts.Grep,
		Awk:       &prebuilts.Awk,
		M4:        &prebuilts.M4,
		CC:        &prebuilts.GCC,
		BinUtils:  &prebuilts.BinUtils,
		Make:      &prebuilts.Make,
		LibC:      &prebuilts.GLibC,
	}
	return
}

func sourcePkg(name, version, path string) *source.SourcePkg {
	return &source.SourcePkg{
		Name: name, Version: version, Path: path,
	}
}
