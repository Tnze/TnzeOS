package readline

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

// https://ftp.gnu.org/gnu/readline/readline-8.3.tar.gz

// ReadlinePkg builds GNU readline.
type ReadlinePkg struct {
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

	CC   build.Toolchain
	Make build.Pkg

	LibC build.Pkg

	// NCurses provides the termcap functions used by readline.
	NCurses build.Pkg

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*ReadlinePkg, error) {
	source, err := sourceManager.Fetch("readline")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for readline: %w", err)
	}

	var pkg ReadlinePkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets
	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for readline: %w", err)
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
		build.Assign(&pkg.NCurses, targetPkgs, "ncurses"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for readline: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (r *ReadlinePkg) Name() string { return "readline" }

// Version implements [build.Pkg].
func (r *ReadlinePkg) Version() string { return r.Source.Version() }

// Category implements [build.Pkg].
func (r *ReadlinePkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (r *ReadlinePkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(r.Bash)
	ctx.InstallBuild(r.BinUtils)
	ctx.InstallBuild(r.CoreUtils)
	ctx.InstallBuild(r.DiffUtils)
	ctx.InstallBuild(r.FindUtils)
	ctx.InstallBuild(r.UtilLinux)
	ctx.InstallBuild(r.GAwk)
	ctx.InstallBuild(r.Grep)
	ctx.InstallBuild(r.Sed)
	if r.CC.ToolchainBundle != nil {
		ctx.InstallBuild(r.CC)
	}
	ctx.InstallBuild(r.Make)
	ctx.InstallSysroot(r.LibC)
	ctx.InstallSysroot(r.NCurses)
	if r.PlatformTriplets.HostRunnable() {
		ctx.InstallBuild(r.LibC)
		ctx.InstallBuild(r.NCurses)
	}

	src, err := ctx.InputPkg(r.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(r.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(r.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(r.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		r.PlatformTriplets.BuildArg(),
		r.PlatformTriplets.HostArg(),
		"--with-curses",
		"--with-shared-termcap-library",
		"CC=" + r.CC.CC,
	}

	if err := ctx.Run("configure", cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make", "make"); err != nil {
		return err
	}
	return ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ReadlinePkg)(nil)
