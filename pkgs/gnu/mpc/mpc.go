package mpc

import "github.com/Tnze/TnzeOS/build"

const Version = "1.4.0"

// https://www.multiprecision.org/downloads/mpc-1.4.0.tar.xz

func NewMPCPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	mpfr build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("mpc", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddDeps(mpfr)
	pkg.AddExtraConfigArgs("--prefix=/usr", "--with-sysroot=/sysroot")
	return pkg
}
