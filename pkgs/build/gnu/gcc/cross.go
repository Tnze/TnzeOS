package gcc

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu/glibc"
)

// CrossFromSource builds a cross GCC toolchain from source in three stages:
//
//  1. gcc-initial, a C-only GCC able to build the target C library;
//  2. glibc-initial, the target C library built with gcc-initial;
//  3. the complete cross GCC, built against glibc-initial.
//
// buildPkgs supplies the host compiler and build tools used to build the
// compilers themselves. hostPkgs provides the remaining host packages needed
// by the builds (for example Python for glibc). crossBinUtilsPkg is the
// binutils package targeting the cross target, and linuxHeadersPkg is mounted
// in the target sysroot.
//
// extraConfigureArgs is appended to the configure arguments of both the
// initial and the final GCC, for target options such as --with-arch.
//
// The returned GCCPkg is the complete cross compiler. Its target runtime
// packages are available through TargetLibGCC and TargetLibStdCXX.
func CrossFromSource(
	buildPkgs, hostPkgs build.PkgProvider,
	crossBinUtilsPkg build.BinUtilsPkg,
	linuxHeadersPkg build.Pkg,
	sourceManager *source.SourceManager,
	crossTriplets, triplets gnu.PlatformTriplets,
	extraConfigureArgs []string,
) (*GCCPkg, error) {
	crossHostPkgs := build.MultiProvider{
		build.SimpleProvider{crossBinUtilsPkg},
		hostPkgs,
	}

	// gcc-initial
	gccInitialPkg, err := FromSourceInitial(
		buildPkgs,
		crossHostPkgs,
		build.SimpleProvider{linuxHeadersPkg},
		sourceManager,
		crossTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gcc-initial pkg: %w", err)
	}
	gccInitialPkg.ExtraConfigureArgs = append(gccInitialPkg.ExtraConfigureArgs, extraConfigureArgs...)

	// glibc-initial. gcc-initial is offered as the toolchain provider so
	// that glibc's FromSource selects it for the target triplet, and the
	// cross binutils package is listed before the host packages so it is
	// selected as the target binutils.
	glibcInitial, err := glibc.FromSource(
		build.MultiProvider{
			build.SimpleProvider{gccInitialPkg, crossBinUtilsPkg},
			hostPkgs,
		},
		build.SimpleProvider{linuxHeadersPkg},
		sourceManager,
		triplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create glibc-initial pkg: %w", err)
	}

	// cross-gcc
	crossGCCPkg, err := FromSource(
		buildPkgs,
		crossHostPkgs,
		build.SimpleProvider{linuxHeadersPkg, glibcInitial},
		sourceManager,
		crossTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create final cross gcc pkg: %w", err)
	}
	crossGCCPkg.ExtraConfigureArgs = append(crossGCCPkg.ExtraConfigureArgs,
		// A cross gcc needs a "--with-sysroot" configure argument.
		// Otherwise it will not able to found header files in some case.
		"--with-sysroot=/sysroot",
	)
	crossGCCPkg.ExtraConfigureArgs = append(crossGCCPkg.ExtraConfigureArgs, extraConfigureArgs...)

	gccInitialPkg.PkgName = "gcc-init"
	glibcInitial.PkgName = "glibc-init"
	return crossGCCPkg, nil
}
