// Build a basic bootstrap environment
package main

import (
	"context"
	"log/slog"
	"os"
	"runtime"

	"github.com/Tnze/TnzeOS/build/exec"
)

func main() {
	slog.SetLogLoggerLevel(slog.LevelDebug)

	prebuilts := prebuiltPkgs()
	toolchain, err := toolcahinPkgs(&prebuilts)
	if err != nil {
		slog.Error("Failed to prepare toolchain packages", "err", err)
		os.Exit(1)
	}

	j, _ := exec.NewJobServer()
	for i := 0; i < runtime.NumCPU(); i++ {
		j.Increase('+')
	}

	executor := exec.NewBubbleWrapExecutor(j, "target")
	targetPkg := toolchain.GCC

	slog.Info("Start building pkg", "name", targetPkg.Descriptor().Name)
	err = executor.Build(context.Background(), targetPkg)
	if err != nil {
		slog.Error("Failed to evaluate task", "err", err)
		os.Exit(1)
	}
}

/*
func rootPkg(prebuilts *HostPrebuiltPkgs) build.Pkg {
	hostGMP := gmp.GMPPkg{
		Source: source.SourcePkg{Name: "gmp", Version: "6.3.0", Path: "dl/gmp-6.3.0.tar.xz"},
		CC:     &prebuilts.GCC, Make: &prebuilts.Make,
		LibC: &prebuilts.GLibC,
	}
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
*/
