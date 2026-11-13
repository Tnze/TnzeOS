package gcc

import "github.com/Tnze/TnzeOS/build"

type Options struct {
	HostCC, HostMake                    build.Pkg
	HostFlex, HostBison, TargetBinUtils build.Pkg
	HostM4, HostTar                     build.Pkg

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
	sourceGCC, sourceGLibC build.Pkg,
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
		"--disable--bootstrap",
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
	// initialGCC.AddPostInstallCommands([]string{"mkdir", "-p", "/output/lib"})
	// initialGCC.AddPostInstallCommands([]string{"ln", "-s", "/usr/bin/cpp", "/output/lib/cpp"})
	initialGCC.AddPostInstallCommands([]string{"ln", "-s", "/usr/bin/" + target + "-as", "/output/usr/libexec/gcc/" + target + "/16.2.0/as"})

	initialGLibC := build.NewGNUPkg("glibc-initial", host, sourceGLibC)
	initialGLibC.AddExtraConfigArgs(
		"--prefix=/usr",
		"CC="+target+"-gcc",
	)
	initialGLibC.AddHostDeps(initialGCC, options.HostMake, options.HostBison)
	initialGLibC.AddPreConfigureCommands(
		[]string{"aarch64-linux-gnu-gcc", "-print-prog-name=as"},
	)

	return initialGLibC
}
