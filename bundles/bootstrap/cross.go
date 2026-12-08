package bootstrap

import (
	"fmt"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu/binutils"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
)

func crossGCC(
	prebuilts *Bundle,
	targetLinuxHeaders build.Pkg,
	sourceManager *source.SourceManager,
	arch string,
) (*gcc.GCCPkg, error) {
	host := gcc.TargetTriplet(runtime.GOARCH)
	target := gcc.TargetTriplet(arch)

	// cross binutils
	crossBinUtilsPkg, err := binutils.FromSource(prebuilts, prebuilts, sourceManager)
	if err != nil {
		return nil, fmt.Errorf("failed to create cross binutils: %w", err)
	}
	crossBinUtilsPkg.Target = target

	// cross-gcc-initial
	gccInitialPkg, err := gcc.FromSource(
		prebuilts,
		prebuilts,
		build.SimpleProvider{targetLinuxHeaders},
		sourceManager,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create gcc-initial pkg: %w", err)
	}
	// BinUtils is used while building this GCC; CrossBinUtils is what the
	// finished compiler invokes. Keep the native BinUtils as the tool for
	// host programs and add the cross binutils for target libraries.
	gccInitialPkg.CrossBinUtils = crossBinUtilsPkg
	gccInitialPkg.Build = host
	gccInitialPkg.Host = host
	gccInitialPkg.Target = target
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

	// glibc-initial
	glibcInitial, err := glibc.FromSource(
		prebuilts,
		build.SimpleProvider{targetLinuxHeaders},
		sourceManager,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create glibc-initial pkg: %w", err)
	}
	glibcInitial.CC = gccInitialPkg
	glibcInitial.BinUtils = crossBinUtilsPkg
	glibcInitial.ExtraConfigureArgs = []string{
		"--build=" + host,
		"--host=" + target,
	}

	// gcc
	crossGCCPkg, err := gcc.FromSource(
		prebuilts,
		prebuilts,
		build.SimpleProvider{targetLinuxHeaders, glibcInitial},
		sourceManager,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create final cross gcc pkg: %w", err)
	}
	crossGCCPkg.CrossBinUtils = crossBinUtilsPkg
	crossGCCPkg.Build = host
	crossGCCPkg.Host = host
	crossGCCPkg.Target = target
	crossGCCPkg.ExtraConfigureArgs = []string{
		"--with-sysroot=/sysroot",
	}

	gccInitialPkg.Name = "gcc-init"
	glibcInitial.Name = "glibc-init"
	return crossGCCPkg, nil
}
