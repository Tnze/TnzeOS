package sqlite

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

// SQLitePkg builds SQLite.
type SQLitePkg struct {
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

	CC     build.Toolchain
	HostCC build.Toolchain
	Make   build.Pkg

	LibC build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*SQLitePkg, error) {
	source, err := sourceManager.Fetch("sqlite")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for sqlite: %w", err)
	}

	var pkg SQLitePkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for sqlite: %w", err)
	}
	if pkg.HostCC, err = build.SelectToolchain(hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for sqlite: %w", err)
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
		build.Assign(&pkg.Make, hostPkgs, "make"),
		build.Assign(&pkg.LibC, targetPkgs, "glibc|musl"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for sqlite: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (s *SQLitePkg) Name() string { return "sqlite" }

// Version implements [build.Pkg].
func (s *SQLitePkg) Version() string { return s.Source.Version() }

// Category implements [build.Pkg].
func (s *SQLitePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (s *SQLitePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(s.Bash)
	ctx.InstallBuild(s.BinUtils)
	ctx.InstallBuild(s.CoreUtils)
	ctx.InstallBuild(s.DiffUtils)
	ctx.InstallBuild(s.FindUtils)
	ctx.InstallBuild(s.UtilLinux)
	ctx.InstallBuild(s.GAwk)
	ctx.InstallBuild(s.Grep)
	ctx.InstallBuild(s.Sed)
	if s.CC.ToolchainBundle != nil {
		ctx.InstallBuild(s.CC)
	}
	if s.HostCC.ToolchainBundle != nil {
		ctx.InstallBuild(s.HostCC)
	}
	ctx.InstallBuild(s.Make)
	ctx.InstallSysroot(s.LibC)
	if s.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(s.LibC)
	}

	src, err := ctx.InputPkg(s.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(s.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(s.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(s.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	if fb := strings.Join(s.HostCC.CFLAGS, " "); fb != "" {
		ctx.SetEnv("CFLAGS_FOR_BUILD", fb)
	}
	if fb := strings.Join(s.HostCC.LDFLAGS, " "); fb != "" {
		ctx.SetEnv("LDFLAGS_FOR_BUILD", fb)
	}

	ctx.SetEnv("HOSTCC", s.HostCC.CC)

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		s.PlatformTriplets.BuildArg(),
		s.PlatformTriplets.HostArg(),
		"CC=" + s.CC.CC,
	}

	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*SQLitePkg)(nil)
