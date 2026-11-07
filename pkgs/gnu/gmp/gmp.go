package gmp

import (
	"fmt"

	"github.com/Tnze/TnzeOS/build"
)

const Version = "6.3.0"

var download = fmt.Sprintf("https://gmplib.org/download/gmp/gmp-%s.tar.xz", Version)

func NewGMPPkg(host *build.HostBuilder, hostCC, hostMake build.Pkg, source build.Pkg) build.Pkg {
	pkg := build.NewGNUPkg("gmp", host, source)
	pkg.AddHostDeps(hostCC, hostMake)
	pkg.AddExtraConfigArgs("CFLAGS=-std=c17")
	return pkg
}
