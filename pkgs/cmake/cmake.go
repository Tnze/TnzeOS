package cmake

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://github.com/Kitware/CMake/releases/download/v4.5.1/cmake-4.5.1.tar.gz

// CMakePkg builds CMake.
//
// CMake does not use autotools: its ./bootstrap script configures out of
// source, using the current working directory as the binary dir and the
// script's own directory as the source dir. The executor runs every command
// with the working directory fixed at the work dir, so the read-only
// extracted sources can be configured directly without copying them.
//
// This is a native build tool: it is compiled with the host toolchain and
// runs on the build machine.
type CMakePkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC   build.Toolchain `dep-type:"build"`
	Make build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets

	ExtraBootstrapArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*CMakePkg, error) {
	source, err := sourceManager.Fetch("cmake")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for cmake: %w", err)
	}

	var pkg CMakePkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for cmake: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for cmake: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (p *CMakePkg) Descriptor() *build.PkgDesc {
	return build.Descriptor("cmake", p.Source.Descriptor().Version, build.CategoryDefault, p)
}

// Evaluate implements [build.Pkg].
func (p *CMakePkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source), "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Layer the toolchain's own flags with the sandbox sysroot, which is
	// provided even for a native build so cmake links against the in-tree C
	// library rather than the build machine's. The bootstrap honors
	// $CC/$CXX/$CFLAGS/$CXXFLAGS. Do NOT set $AR: let CMake discover ar from
	// PATH, which avoids depending on the toolchain's tool-name prefix.
	const sysroot = "--sysroot=/sysroot"
	ctx.SetEnv("CC", p.CC.CC)
	ctx.SetEnv("CXX", p.CC.CXX)
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{sysroot}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{sysroot}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{sysroot}), " "))

	// ./bootstrap configures out-of-source (CWD is the binary dir). Everything
	// after `--` is passed to the real cmake configure step.
	bootstrap := []string{
		filepath.Join(src, "bootstrap"),
		"--prefix=/usr",
		"--no-system-libs",
		"--no-qt-gui",
		"--",
		"-DCMAKE_BUILD_TYPE=Release",
		"-DBUILD_TESTING=OFF",
		"-DBUILD_CursesDialog=OFF", // ccmake would need ncurses, which we don't have
		// --no-system-libs builds the bundled curl, which by default wants
		// OpenSSL; there is none in the sandbox, so drop TLS support.
		"-DCMAKE_USE_OPENSSL=OFF",
	}
	bootstrap = append(bootstrap, p.ExtraBootstrapArgs...)

	if err := ctx.Run(bootstrap...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*CMakePkg)(nil)
