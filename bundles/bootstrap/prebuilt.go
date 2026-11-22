package main

import "github.com/Tnze/TnzeOS/build"

type HostPrebuiltPkgs struct {
	// Basics
	LinuxHeaders, GLibC, Bash                 build.Pkg
	CoreUtils, BinUtils, FindUtils, DiffUtils build.Pkg
	Sed, Awk, Grep, M4                        build.Pkg

	GCC, Make build.Pkg
	Python    build.Pkg
}

func (h *HostPrebuiltPkgs) Basics() []build.Pkg {
	return []build.Pkg{
		h.LinuxHeaders, h.GLibC, h.Bash,
		h.CoreUtils, h.BinUtils, h.FindUtils, h.DiffUtils,
		h.Sed, h.Awk, h.Grep, h.M4,
	}
}

func prebuiltPkgs() (pkgs HostPrebuiltPkgs) {
	hostLinuxHeaders := build.NewPrebuiltPkg("linux-7.3.1-headers", "prebuilts/linux-7.3.1-headers")
	hostLinuxHeaders.WithDevPaths("/usr/include")
	pkgs.LinuxHeaders = hostLinuxHeaders

	hostGLibC := build.NewPrebuiltPkg("glibc-2.44", "prebuilts/glibc-2.44")
	hostGLibC.AddDeps(hostLinuxHeaders)
	hostGLibC.WithDevPaths("/usr", "/etc", "/var")
	hostGLibC.WithRelPaths("/usr/bin", "/usr/lib64", "/usr/libexec", "/usr/sbin", "/usr/share", "/etc", "/var")
	pkgs.GLibC = hostGLibC

	hostBash := build.NewPrebuiltPkg("bash-5.3", "prebuilts/bash-5.3")
	hostBash.AddDeps(hostGLibC)
	hostBash.WithDevPaths("/usr")
	hostBash.WithRelPaths("/usr/bin", "/usr/lib", "/usr/share")
	pkgs.Bash = hostBash

	hostCoreUtils := build.NewPrebuiltPkg("coreutils-9.12", "prebuilts/coreutils-9.12")
	hostCoreUtils.AddDeps(hostGLibC)
	hostCoreUtils.WithDevPaths("/usr")
	hostCoreUtils.WithRelPaths("/usr")
	pkgs.CoreUtils = hostCoreUtils

	hostBinUtils := build.NewPrebuiltPkg("binutils-2.47", "prebuilts/binutils-2.47")
	hostBinUtils.AddDeps(hostGLibC)
	hostBinUtils.WithRelPaths("/usr/bin", "/usr/lib", "/usr/x86_64-pc-linux-gnu/bin", "/usr/x86_64-pc-linux-gnu/lib")
	pkgs.BinUtils = hostBinUtils

	hostFindUtils := build.NewPrebuiltPkg("findutils-4.11.0", "prebuilts/findutils-4.11.0")
	hostFindUtils.AddDeps(hostGLibC)
	hostFindUtils.WithRelPaths("/usr/bin", "/usr/libexec")
	pkgs.FindUtils = hostFindUtils

	hostDiffUtils := build.NewPrebuiltPkg("diffutils-3.12", "prebuilts/diffutils-3.12")
	hostDiffUtils.AddDeps(hostGLibC)
	hostDiffUtils.WithRelPaths("/usr/bin")
	pkgs.DiffUtils = hostDiffUtils

	hostSed := build.NewPrebuiltPkg("sed-4.10", "prebuilts/sed-4.10")
	hostSed.AddDeps(hostGLibC)
	hostSed.WithRelPaths("/usr/bin")
	pkgs.Sed = hostSed

	hostAwk := build.NewPrebuiltPkg("gawk-5.4.1", "prebuilts/gawk-5.4.1")
	hostAwk.AddDeps(hostGLibC)
	hostAwk.WithDevPaths("/usr/bin", "/usr/libexec", "/usr/lib", "/usr/include")
	hostAwk.WithRelPaths("/usr/bin", "/usr/libexec", "/usr/lib")
	pkgs.Awk = hostAwk

	hostGrep := build.NewPrebuiltPkg("grep-3.12", "prebuilts/grep-3.12")
	hostGrep.AddDeps(hostGLibC)
	hostGrep.WithRelPaths("/usr/bin")
	pkgs.Grep = hostGrep

	hostM4 := build.NewPrebuiltPkg("m4-1.4.21", "prebuilts/m4-1.4.21")
	hostM4.AddDeps(hostGLibC)
	pkgs.M4 = hostM4

	// GCC

	hostLibGMP := build.NewPrebuiltPkg("gmp-6.3.0", "prebuilts/gmp-6.3.0")
	hostLibGMP.AddDeps(hostGLibC)
	hostLibGMP.WithRelPaths("/usr/lib")

	hostLibMPFR := build.NewPrebuiltPkg("mpfr-4.2.2", "prebuilts/mpfr-4.2.2")
	hostLibMPFR.AddDeps(hostGLibC, hostLibGMP)
	hostLibMPFR.WithRelPaths("/usr/lib")

	hostLibMPC := build.NewPrebuiltPkg("mpc-1.4.0", "prebuilts/mpc-1.4.0")
	hostLibMPC.AddDeps(hostGLibC, hostLibMPFR, hostLibGMP)
	hostLibMPC.WithRelPaths("/usr/lib")

	hostGCC := build.NewPrebuiltPkg("gcc-16.2.0", "prebuilts/gcc-16.2.0")
	hostGCC.AddDeps(hostGLibC, hostLibMPC)
	hostSed.WithRelPaths("/usr/bin", "/usr/libexec", "/usr/lib64", "/usr/include")
	pkgs.GCC = hostGCC

	// GNU Make

	gnuMake := build.NewPrebuiltPkg("make-4.4.1", "prebuilts/make-4.4.1")
	gnuMake.AddDeps(hostGLibC)
	pkgs.Make = gnuMake

	// Python

	hostPython := build.NewPrebuiltPkg("python-3.15.2", "prebuilts/Python-3.15.2")
	hostPython.AddDeps(hostGLibC)
	pkgs.Python = hostPython
	return
}
