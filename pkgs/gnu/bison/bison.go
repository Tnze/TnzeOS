package bison

import "github.com/Tnze/TnzeOS/build"

// https://ftp.gnu.org/gnu/bison/bison-3.8.tar.xz

func NewBisonPkg(
	host *build.HostBuilder,
	hostCC, hostMake build.Pkg,
	source build.Pkg,
) build.Pkg {
	pkg := build.NewGNUPkg("bison", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddExtraConfigArgs("--prefix=/usr", "--with-sysroot=/sysroot")
	return pkg
}
