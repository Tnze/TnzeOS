package cmake

import (
	"errors"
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
	Source build.Pkg

	Bash      build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	CC   build.Toolchain
	Make build.Pkg

	LibC build.Pkg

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

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for cmake: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *CMakePkg) Name() string { return "cmake" }

// Version implements [build.Pkg].
func (p *CMakePkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *CMakePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *CMakePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	if p.CC.ToolchainBundle != nil {
		ctx.InstallBuild(p.CC)
	}
	ctx.InstallBuild(p.Make)
	ctx.InstallSysroot(p.LibC)
	if p.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(p.LibC)
	}

	src, err := ctx.InputPkg(p.Source, "source")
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

	if err := ctx.Run("bootstrap", bootstrap...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*CMakePkg)(nil)
