package mpfr

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://www.mpfr.org/mpfr-current/mpfr-4.2.2.tar.xz

// MPFRPkg builds GNU MPFR.
type MPFRPkg struct {
	Source build.Pkg

	Bash      build.Pkg
	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	UtilLinux build.Pkg

	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	// GMP is mounted in the sysroot so the target compiler can find it in a
	// cross build. Native builds read it from the same place.
	GMP build.Pkg

	CC   build.Toolchain
	Make build.Pkg

	PlatformTriplets   gnu.PlatformTriplets
	ExtraConfigureArgs []string
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*MPFRPkg, error) {
	source, err := sourceManager.Fetch("mpfr")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for mpfr: %w", err)
	}
	source.SetLicenseHint("LGPL-3.0-or-later", "MPFR is LGPL-3.0-or-later; COPYING.LESSER is the applicable license and COPYING is the GPL text it supplements")

	var pkg MPFRPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for mpfr: %w", err)
	}
	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.UtilLinux, hostPkgs, "util-linux"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.GMP, targetPkgs, "gmp"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for mpfr: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (m *MPFRPkg) Name() string { return "mpfr" }

// Version implements [build.Pkg].
func (m *MPFRPkg) Version() string { return m.Source.Version() }

// Category implements [build.Pkg].
func (m *MPFRPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (m *MPFRPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(m.Bash)
	ctx.InstallBuild(m.BinUtils)
	ctx.InstallBuild(m.CoreUtils)
	ctx.InstallBuild(m.DiffUtils)
	ctx.InstallBuild(m.FindUtils)
	ctx.InstallBuild(m.UtilLinux)
	ctx.InstallBuild(m.GAwk)
	ctx.InstallBuild(m.Grep)
	ctx.InstallBuild(m.Sed)
	ctx.InstallSysroot(m.GMP)
	if m.CC.ToolchainBundle != nil {
		ctx.InstallBuild(m.CC)
	}
	ctx.InstallBuild(m.Make)

	src, err := ctx.InputPkg(m.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(m.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(m.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(m.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	args := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		m.PlatformTriplets.BuildArg(),
		m.PlatformTriplets.HostArg(),
	}
	args = append(args, m.ExtraConfigureArgs...)
	args = append(args, "CC="+m.CC.CC)

	if err := ctx.Run("configure", args...); err != nil {
		return err
	}

	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*MPFRPkg)(nil)
