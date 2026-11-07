// Build a basic bootstrap environment
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/exec"
	"github.com/Tnze/TnzeOS/pkgs/gnu/gmp"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	basicHostPkgs, hostCC, hostMake := hostPkgs()
	host := build.NewHostBuilder()
	host.AddHostPkgs(basicHostPkgs...)

	j, _ := exec.NewJobServer()
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	executor := exec.NewExecutor("target")
	targetPkg := rootPkg(host, hostCC, hostMake)

	slog.Info("Start building pkg", "name", targetPkg.Name())
	err := executor.Evaluate(context.Background(), j, targetPkg.Task())
	if err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}

func hostPkgs() (basics []build.Pkg, hostCC, hostMake build.Pkg) {
	hostLinuxHeaders := build.NewPrebuiltPkg("linux-7.3.1-headers", "out/linux-7.3.1-headers")
	hostLinuxHeaders.WithDevPaths("/usr/include")

	hostLibC := build.NewPrebuiltPkg("glibc-2.44", "out/glibc-2.44")
	hostLibC.WithDevPaths("/usr", "/etc", "/var")
	hostLibC.WithRelPaths("/usr/bin", "/usr/lib64", "/usr/libexec", "/usr/sbin", "/usr/share", "/etc", "/var")

	hostBash := build.NewPrebuiltPkg("bash-5.3", "out/bash-5.3")
	hostBash.AddDeps(hostLibC)
	hostBash.WithDevPaths("/usr")
	hostBash.WithRelPaths("/usr/bin", "/usr/lib", "/usr/share")

	hostCoreUtils := build.NewPrebuiltPkg("coreutils-9.12", "out/coreutils-9.12")
	hostCoreUtils.AddDeps(hostLibC)
	hostCoreUtils.WithDevPaths("/usr")
	hostCoreUtils.WithRelPaths("/usr")

	hostBinUtils := build.NewPrebuiltPkg("binutils-2.47", "out/binutils-2.47")
	hostBinUtils.AddDeps(hostLibC)
	hostBinUtils.WithRelPaths("/usr/bin", "/usr/lib", "/usr/x86_64-pc-linux-gnu/bin", "/usr/x86_64-pc-linux-gnu/lib")

	hostSed := build.NewPrebuiltPkg("sed-4.10", "out/sed-4.10")
	hostSed.AddDeps(hostLibC)
	hostSed.WithRelPaths("/usr/bin")

	hostAwk := build.NewPrebuiltPkg("gawk-5.4.1", "out/gawk-5.4.1")
	hostAwk.AddDeps(hostLibC)
	hostAwk.WithDevPaths("/usr/bin", "/usr/libexec", "/usr/lib", "/usr/include")
	hostAwk.WithRelPaths("/usr/bin", "/usr/libexec", "/usr/lib")

	hostGrep := build.NewPrebuiltPkg("grep-3.12", "out/grep-3.12")
	hostGrep.AddDeps(hostLibC)
	hostGrep.WithRelPaths("/usr/bin")

	hostM4 := build.NewPrebuiltPkg("m4-1.4.21", "out/m4-1.4.21")
	hostM4.AddDeps(hostLibC)

	basics = []build.Pkg{
		hostLinuxHeaders, hostBash,
		hostCoreUtils, hostBinUtils,
		hostSed, hostAwk, hostGrep, hostM4,
	}

	// GCC

	hostLibGMP := build.NewPrebuiltPkg("gmp-6.3.0", "out/gmp-6.3.0")
	hostLibGMP.AddDeps(hostLibC)
	hostLibGMP.WithRelPaths("/usr/lib")

	hostLibMPFR := build.NewPrebuiltPkg("mpfr-4.2.2", "out/mpfr-4.2.2")
	hostLibMPFR.AddDeps(hostLibC, hostLibGMP)
	hostLibMPFR.WithRelPaths("/usr/lib")

	hostLibMPC := build.NewPrebuiltPkg("mpc-1.4.0", "out/mpc-1.4.0")
	hostLibMPC.AddDeps(hostLibC, hostLibMPFR, hostLibGMP)
	hostLibMPC.WithRelPaths("/usr/lib")

	gcc := build.NewPrebuiltPkg("gcc-16.2.0", "out/gcc-16.2.0")
	gcc.AddDeps(hostLibC, hostLibMPC)
	hostSed.WithRelPaths("/usr/bin", "/usr/libexec", "/usr/lib64", "/usr/include")
	hostCC = gcc

	// GNU Make

	gnuMake := build.NewPrebuiltPkg("make-4.4.1", "out/make-4.4.1")
	gnuMake.AddDeps(hostLibC)
	hostMake = gnuMake

	return
}

func rootPkg(host *build.HostBuilder, hostCC, hostMake build.Pkg) build.Pkg {
	src := build.NewPreloadSourcePkg("gmp-6.3.0", "src/gmp-6.3.0")
	return gmp.NewGMPPkg(host, hostCC, hostMake, src)
}
