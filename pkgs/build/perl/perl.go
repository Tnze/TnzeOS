package perl

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// https://www.cpan.org/src/5.0/perl-5.44.0.tar.gz

// PerlPkg builds Perl. It is needed to run OpenSSL's Configure script.
type PerlPkg struct {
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

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, _ build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*PerlPkg, error) {
	source, err := sourceManager.Fetch("perl")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for perl: %w", err)
	}
	source.SetLicenseHint("GPL-1.0-or-later OR Artistic-1.0-Perl", "Perl is dual licensed under GPLv1+ or the Artistic License; the root Copying only carries the GPLv1 text")

	var pkg PerlPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	// Perl runs on the build machine to configure OpenSSL, so use the build
	// toolchain.
	if err := build.SelectToolchain(&pkg.CC, hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for perl: %w", err)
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
	); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for perl: %w", err)
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (p *PerlPkg) Name() string { return "perl" }

// Version implements [build.Pkg].
func (p *PerlPkg) Version() string { return p.Source.Version() }

// Category implements [build.Pkg].
func (p *PerlPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (p *PerlPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(p.Bash)
	ctx.InstallBuild(p.BinUtils)
	ctx.InstallBuild(p.CoreUtils)
	ctx.InstallBuild(p.DiffUtils)
	ctx.InstallBuild(p.FindUtils)
	ctx.InstallBuild(p.UtilLinux)
	ctx.InstallBuild(p.GAwk)
	ctx.InstallBuild(p.Grep)
	ctx.InstallBuild(p.Sed)
	ctx.InstallBuild(p.CC)
	ctx.InstallBuild(p.Make)
	for _, dep := range p.CC.RuntimeDeps {
		ctx.InstallSysroot(dep)
	}

	src, err := ctx.WritableInputPkg(p.Source, "source")
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	// Invoke Configure through an absolute path: Configure locates its source
	// tree from $0 and writes build files into the source tree, so run both
	// steps from the writable source mount.
	if err := ctx.RunAt("configure", src, filepath.Join(src, "Configure"),
		"-des",
		"-Dprefix=/usr",
		"-Dsysroot=/sysroot",
		"-Dcc="+p.CC.CC,
	); err != nil {
		return err
	}
	return ctx.RunAt("make-install", src, "make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*PerlPkg)(nil)
