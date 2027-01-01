package bootstrap

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/glibc"
)

func crossGCC(
	prebuilts *Bundle,
	hostPythonPkg build.Pkg,
	crossBinUtilsPkg build.BinUtilsPkg,
	linuxHeadersPkg build.Pkg,
	sourceManager *source.SourceManager,
	crossTriplets, triplets gnu.PlatformTriplets,
) (*gcc.GCCPkg, error) {
	hostTools := build.MultiProvider{
		build.SimpleProvider{hostPythonPkg},
		prebuilts,
	}

	// cross-gcc-initial
	gccInitialPkg, err := gcc.FromSourceInitial(
		prebuilts,
		build.MultiProvider{build.SimpleProvider{crossBinUtilsPkg}, hostTools},
		build.SimpleProvider{linuxHeadersPkg},
		sourceManager,
		crossTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gcc-initial pkg: %w", err)
	}
	asOnlyToolchain, _ := NewNativeToolchain(crossBinUtilsPkg, crossBinUtilsPkg.Target()).LookupToolchain(crossBinUtilsPkg.Target())
	gccInitialPkg.TargetCC = asOnlyToolchain

	// glibc-initial. gcc-initial is offered as the toolchain provider so
	// that glibc's FromSource selects it for the target triplet.
	glibcInitial, err := glibc.FromSource(
		build.MultiProvider{build.SimpleProvider{gccInitialPkg}, hostTools},
		build.SimpleProvider{linuxHeadersPkg},
		sourceManager,
		triplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create glibc-initial pkg: %w", err)
	}
	glibcInitial.BinUtils = crossBinUtilsPkg

	// cross-gcc
	crossGCCPkg, err := gcc.FromSource(
		prebuilts,
		build.MultiProvider{build.SimpleProvider{crossBinUtilsPkg}, hostTools},
		build.SimpleProvider{linuxHeadersPkg, glibcInitial},
		sourceManager,
		crossTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create final cross gcc pkg: %w", err)
	}
	crossGCCPkg.TargetCC = asOnlyToolchain
	crossGCCPkg.ExtraConfigureArgs = []string{
		// A cross gcc needs a "--with-sysroot" configure argument.
		// Otherwise it will not able to found header files in some case.
		"--with-sysroot=/sysroot",
	}

	gccInitialPkg.PkgName = "gcc-init"
	glibcInitial.PkgName = "glibc-init"
	return crossGCCPkg, nil
}
