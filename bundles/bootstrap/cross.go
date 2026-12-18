package bootstrap

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
)

func crossGCC(
	prebuilts *Bundle,
	crossBinUtilsPkg, linuxHeadersPkg build.Pkg,
	sourceManager *source.SourceManager,
	crossTriplets, triplets gnu.PlatformTriplets,
) (*gcc.GCCPkg, error) {
	// cross-gcc-initial
	gccInitialPkg, err := gcc.FromSource(
		prebuilts,
		prebuilts,
		build.SimpleProvider{linuxHeadersPkg},
		sourceManager,
		crossTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gcc-initial pkg: %w", err)
	}
	// BinUtils is used while building this GCC; CrossBinUtils is what the
	// finished compiler invokes. Keep the native BinUtils as the tool for
	// host programs and add the cross binutils for target libraries.
	gccInitialPkg.CrossBinUtils = crossBinUtilsPkg
	gccInitialPkg.Languages = "c"
	gccInitialPkg.ExtraConfigureArgs = []string{
		"--with-sysroot=/sysroot",
		"--without-headers",
		"--with-newlib",
		"--disable-bootstrap",
		"--disable-shared",
		"--disable-threads",
		"--disable-libatomic",
		"--disable-libssp",
		"--disable-libgomp",
		"--disable-libquadmath",
		"--disable-libcc1",
		"--disable-libsanitizer",
		"--disable-libstdcxx",
		"--disable-gcov",
	}

	// glibc-initial. gcc-initial is offered as the toolchain provider so
	// that glibc's FromSource selects it for the target triplet.
	glibcInitial, err := glibc.FromSource(
		build.MultiProvider{build.SimpleProvider{gccInitialPkg}, prebuilts},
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
		prebuilts,
		build.SimpleProvider{linuxHeadersPkg, glibcInitial},
		sourceManager,
		crossTriplets,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create final cross gcc pkg: %w", err)
	}
	crossGCCPkg.CrossBinUtils = crossBinUtilsPkg
	crossGCCPkg.ExtraConfigureArgs = []string{
		"--with-sysroot=/sysroot",
	}

	gccInitialPkg.Name = "gcc-init"
	glibcInitial.Name = "glibc-init"
	return crossGCCPkg, nil
}
