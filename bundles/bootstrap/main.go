// Build a basic bootstrap environment
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/pkgs/flex"
	"github.com/Tnze/TnzeOS/pkgs/gnu/bison"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gcc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gzip"
	"github.com/Tnze/TnzeOS/pkgs/gnu/m4"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpc"
	"github.com/Tnze/TnzeOS/pkgs/gnu/mpfr"
	"github.com/Tnze/TnzeOS/pkgs/gnu/tar"
	"github.com/Tnze/TnzeOS/pkgs/rsync"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	host := build.NewHostBuilder()
	prebuilts := prebuiltPkgs()
	host.AddHostPkgs(prebuilts.Basics()...)

	j, _ := exec.NewJobServer()
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	executor := exec.NewExecutor("target")
	targetPkg := rootPkg(host, prebuilts.GLibC, prebuilts.GCC, prebuilts.Make, prebuilts.Python)

	slog.Info("Start building pkg", "name", targetPkg.Name())
	err := executor.Evaluate(context.Background(), j, targetPkg.Task())
	if err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}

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

func rootPkg(host *build.HostBuilder, hostLibC, hostCC, hostMake, hostPython build.Pkg) build.Pkg {
	hostGMP := gmp.NewGMPPkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("gmp-6.3.0", "src/gmp-6.3.0"), hostLibC)
	hostMPFR := mpfr.NewMPFRPkg(host, hostCC, hostMake, hostGMP, build.NewPreloadSourcePkg("mpfr-4.2.2", "src/mpfr-4.2.2"))
	hostMPC := mpc.NewMPCPkg(host, hostCC, hostMake, hostMPFR, build.NewPreloadSourcePkg("mpc-1.4.0", "src/mpc-1.4.0"))

	hostFlex := flex.NewFlexPkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("flex-2.6.4", "src/flex-2.6.4"))
	hostBison := bison.NewBisonPkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("bison-3.8", "src/bison-3.8"))
	hostM4 := m4.NewM4Pkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("m4-1.4.21", "src/m4-1.4.21"))
	hostTar := tar.NewTarPkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("tar-1.35", "src/tar-1.35"))
	hostGZip := gzip.NewGZipPkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("gzip-1.15", "src/gzip-1.15"))
	hostRsync := rsync.NewRsyncPkg(host, hostCC, hostMake, build.NewPreloadSourcePkg("rsync-3.5.2", "src/rsync-3.5.2"), rsync.Options{
		DisableOpenSSL: true,
		DisableXXHash:  true,
		DisableZSTD:    true,
		DisableLZ4:     true,
		DisableIDN:     true,
	})

	target := "aarch64-linux-gnu"
	crossBinUtils := build.NewGNUPkg("binutils", host, build.NewPreloadSourcePkg("binutils-2.47", "src/binutils-2.47"))
	crossBinUtils.AddHostDeps(hostCC, hostMake)
	crossBinUtils.AddDeps(hostLibC)
	crossBinUtils.AddExtraConfigArgs("--target="+target, "--prefix=/usr")

	gcc := gcc.NewGCCCrossPkg(
		host,
		build.NewPreloadSourcePkg("gcc-16.2.0", "src/gcc-16.2.0"),
		build.NewPreloadSourcePkg("glibc-2.44", "src/glibc-2.44"),
		build.NewPreloadSourcePkg("linux-7.3.1", "src/linux-7.3.1"),
		target,
		gcc.Options{
			HostCC: hostCC, HostMake: hostMake,
			HostFlex: hostFlex, HostBison: hostBison, TargetBinUtils: crossBinUtils,
			HostM4: hostM4, HostTar: hostTar, HostRsync: hostRsync, HostGZip: hostGZip,
			HostPython: hostPython,

			LibMPC: hostMPC,
		},
	)
	return gcc
}
