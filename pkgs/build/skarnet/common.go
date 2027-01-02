package skarnet

import (
	"errors"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// skarnetTools holds the common host build tools and target sysroot
// dependencies used by all skarnet.org recipes.
type skarnetTools struct {
	Bash      build.Pkg
	BinUtils  build.BinUtilsPkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	CC   build.Toolchain
	Make build.Pkg

	KernelHeaders build.Pkg
}

func loadSkarnetTools(hostPkgs, targetPkgs build.PkgProvider, triplets gnu.PlatformTriplets) (skarnetTools, error) {
	var t skarnetTools
	err := errors.Join(
		build.SelectToolchain(&t.CC, hostPkgs, triplets.Host),
		build.Assign(&t.Bash, hostPkgs, "bash"),
		build.Assign(&t.BinUtils, hostPkgs, "binutils"),
		build.Assign(&t.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&t.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&t.FindUtils, hostPkgs, "findutils"),
		build.Assign(&t.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&t.GAwk, hostPkgs, "gawk"),
		build.Assign(&t.Grep, hostPkgs, "grep"),
		build.Assign(&t.Sed, hostPkgs, "sed"),
		build.Assign(&t.Make, hostPkgs, "make"),
		build.Assign(&t.KernelHeaders, targetPkgs, "linux-headers"),
	)
	return t, err
}

func (t skarnetTools) installBuild(ctx build.BuildContext) {
	ctx.InstallBuild(t.Bash)
	ctx.InstallBuild(t.BinUtils)
	ctx.InstallBuild(t.CoreUtils)
	ctx.InstallBuild(t.DiffUtils)
	ctx.InstallBuild(t.FindUtils)
	ctx.InstallBuild(t.UtilLinux)
	ctx.InstallBuild(t.GAwk)
	ctx.InstallBuild(t.Grep)
	ctx.InstallBuild(t.Sed)
	ctx.InstallBuild(t.CC)
	ctx.InstallBuild(t.Make)
}

func (t skarnetTools) setEnv(ctx build.BuildContext) {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CC", t.CC.CC)
	if t.CC.AR != "" {
		ctx.SetEnv("AR", t.CC.AR)
	}
	if t.CC.RANLIB != "" {
		ctx.SetEnv("RANLIB", t.CC.RANLIB)
	}
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(t.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(t.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(t.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
}

// makeToolArgs returns make variable overrides for the archive tools when
// the toolchain commands are not the cross-prefixed defaults.
func (t skarnetTools) makeToolArgs() []string {
	var args []string
	if t.CC.AR != "" {
		args = append(args, "AR="+t.CC.AR)
	}
	if t.CC.RANLIB != "" {
		args = append(args, "RANLIB="+t.CC.RANLIB)
	}
	return args
}

func (t skarnetTools) installRuntime(ctx build.BuildContext) {
	for _, dep := range t.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}
	ctx.InstallSysroot(t.KernelHeaders)
}

// crossTarget returns the --host triplet for a recipe, or the empty string
// when the build is native.
func crossTarget(triplets gnu.PlatformTriplets) string {
	if triplets.Host == "" || triplets.Host == triplets.Build {
		return ""
	}
	return triplets.Host
}
