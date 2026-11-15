package gcc

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/linux"
)

type Options struct {
	HostCC, HostMake                     build.Pkg
	HostFlex, HostBison, TargetBinUtils  build.Pkg
	HostM4, HostTar, HostRsync, HostGZip build.Pkg
	HostPython                           build.Pkg

	LibMPC build.Pkg
}

func NewGCCPkg(host *build.HostBuilder, source build.Pkg, options Options) build.Pkg {
	pkg := build.NewGNUPkg("gcc", host, source)
	pkg.AddHostDeps(
		options.HostCC,
		options.HostMake,
		options.HostFlex,
		options.HostBison,
		options.TargetBinUtils,
		options.HostM4,
		options.HostTar,
	)
	pkg.AddDeps(options.LibMPC)
	pkg.AddExtraConfigArgs(
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		"--disable-multilib",
	)
	pkg.AddPostInstallCommands([]string{"mkdir", "/sysroot/lib"})
	pkg.AddPostInstallCommands([]string{"ln", "-s", "/sysroot/lib/cpp", "/usr/bin/cpp"})
	return pkg
}

func NewGCCCrossPkg(
	host *build.HostBuilder,
	sourceGCC, sourceGLibC, sourceKernel build.Pkg,
	target string, options Options,
) build.Pkg {
	initialGCC := build.NewGNUPkg("gcc-initial", host, sourceGCC)
	initialGCC.AddHostDeps(
		options.HostCC,
		options.HostMake,
		options.HostFlex,
		options.HostBison,
		options.TargetBinUtils,
		options.HostM4,
		options.HostTar,
	)
	initialGCC.AddDeps(options.LibMPC, options.TargetBinUtils)
	initialGCC.AddExtraConfigArgs(
		"--prefix=/usr",
		"--with-build-sysroot=/sysroot",
		"--target="+target,

		"--with-newlib",
		"--without-headers",

		"--enable-languages=c",
		"--disable-bootstrap",
		"--disable-multilib",
		"--disable-nls",
		"--disable-shared",
		"--disable-threads",
		"--disable-libatomic",
		"--disable-libssp",
		"--disable-libmudflap",
		"--disable-libgomp",
		"--disable-libquadmath",
		"--disable-libcc1",
		"--disable-libsanitizer",
		"--disable-libstdcxx",
		"--disable-gcov",
	)
	initialGCC.AddPostInstallCommands([]string{"ln", "-s", "/usr/bin/" + target + "-as", "/output/usr/libexec/gcc/" + target + "/16.2.0/as"})

	targetLinuxHeaders := linux.NewLinuxHeaderPkg(
		host, "arm64", sourceKernel,
		options.HostCC, options.HostMake, options.HostRsync,
	)

	initialGLibC := build.NewGNUPkg("glibc-initial", host, sourceGLibC)
	initialGLibC.AddExtraConfigArgs(
		"--prefix=/usr",
		"--with-headers=/sysroot/usr/include",
		"--host="+target,
		"CC="+target+"-gcc",
	)
	initialGLibC.AddPostConfigureCommands(
		[]string{"bash", "-c", "echo -e 'slibdir=/usr/lib64\nrtlddir=/usr/lib64\nrootsbindir=/usr/bin' > configparms"},
	)
	initialGLibC.AddHostDeps(
		initialGCC,
		options.HostMake,
		options.HostBison,
		options.HostPython,
		options.HostGZip,
	)
	initialGLibC.AddDeps(
		targetLinuxHeaders,
	)
	initialGLibC.AddPostInstallCommands(
		[]string{"mkdir", "-p", "/output/usr/lib"},
		[]string{"ln", "-s", "./usr/bin", "/output/bin"},
		[]string{"ln", "-s", "./usr/sbin", "/output/sbin"},
		[]string{"ln", "-s", "./usr/lib", "/output/lib"},
		[]string{"ln", "-s", "./usr/lib64", "/output/lib64"},
	)

	crossGCC := build.NewGNUPkg("gcc", host, sourceGCC)
	crossGCC.AddHostDeps(
		options.HostCC,
		options.HostMake,
		options.HostFlex,
		options.HostBison,
		options.TargetBinUtils,
		options.HostM4,
		options.HostTar,
	)
	crossGCC.AddDeps(options.LibMPC, options.TargetBinUtils)
	crossGCC.AddExtraDep("/target-sysroot", targetLinuxHeaders, initialGLibC)
	crossGCC.AddExtraConfigArgs(
		"--prefix=/usr",
		"--with-build-sysroot=/target-sysroot",
		"--with-sysroot=/target-sysroot",
		"--with-gmp=/sysroot",
		"--with-mpfr=/sysroot",
		"--with-mpc=/sysroot",
		"--target="+target,

		"--disable-multilib",
	)
	return crossGCC
}
