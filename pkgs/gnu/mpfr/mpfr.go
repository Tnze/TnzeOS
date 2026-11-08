package mpfr

import "github.com/Tnze/TnzeOS/build"

const Version = "4.2.2"

// https://www.mpfr.org/mpfr-current/mpfr-4.2.2.tar.xz

func NewMPFRPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	gmp build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("mpfr", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddDeps(gmp)
	pkg.AddExtraConfigArgs("--prefix=/usr", "--with-sysroot=/sysroot")
	return pkg
}
