package linux

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/build/gnu"
)

// HeaderPkg installs the userspace view of the kernel headers, e.g. for glibc.
type HeaderPkg struct {
	Source build.Pkg

	Bash build.Pkg
	GAwk build.Pkg
	Grep build.Pkg
	Sed  build.Pkg

	BinUtils  build.Pkg
	CoreUtils build.Pkg
	DiffUtils build.Pkg
	FindUtils build.Pkg
	Rsync     build.Pkg
	Make      build.Pkg

	HostCC build.Toolchain

	Arch string
}

func HeadersFromSource(hostPkgs build.PkgProvider, sourceManager *source.SourceManager) (*HeaderPkg, error) {
	var pkg HeaderPkg
	source, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch linux source code: %w", err)
	}
	pkg.Source = source

	if err := build.SelectToolchain(&pkg.HostCC, hostPkgs, gnu.TargetTriplet(runtime.GOARCH)); err != nil {
		return nil, fmt.Errorf("failed to select host toolchain for linux-headers: %w", err)
	}

	if err := errors.Join(
		build.Assign(&pkg.Bash, hostPkgs, "bash"),
		build.Assign(&pkg.GAwk, hostPkgs, "gawk"),
		build.Assign(&pkg.Grep, hostPkgs, "grep"),
		build.Assign(&pkg.Sed, hostPkgs, "sed"),
		build.Assign(&pkg.BinUtils, hostPkgs, "binutils"),
		build.Assign(&pkg.CoreUtils, hostPkgs, "coreutils"),
		build.Assign(&pkg.DiffUtils, hostPkgs, "diffutils"),
		build.Assign(&pkg.FindUtils, hostPkgs, "findutils"),
		build.Assign(&pkg.Rsync, hostPkgs, "rsync"),
		build.Assign(&pkg.Make, hostPkgs, "make"),
	); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// Name implements [build.Pkg].
func (h *HeaderPkg) Name() string { return "linux-headers" }

// Version implements [build.Pkg].
func (h *HeaderPkg) Version() string { return h.Source.Version() }

// Category implements [build.Pkg].
func (h *HeaderPkg) Category() build.PkgCategory { return build.CategoryDefault }

// Evaluate implements [build.Pkg].
func (h *HeaderPkg) Evaluate(ctx build.BuildContext) error {
	ctx.InstallBuild(h.Bash)
	ctx.InstallBuild(h.GAwk)
	ctx.InstallBuild(h.Grep)
	ctx.InstallBuild(h.Sed)
	ctx.InstallBuild(h.BinUtils)
	ctx.InstallBuild(h.CoreUtils)
	ctx.InstallBuild(h.DiffUtils)
	ctx.InstallBuild(h.FindUtils)
	ctx.InstallBuild(h.Rsync)
	ctx.InstallBuild(h.Make)
	ctx.InstallBuild(h.HostCC)

	src, err := ctx.InputPkg(h.Source, "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	return ctx.Run(
		"headers-install",
		"make",
		"-C", src,
		"ARCH="+ArchName(h.Arch),
		"O=/build",
		"INSTALL_HDR_PATH="+filepath.Join(ctx.Output(), "usr"),
		"HOSTCC="+h.HostCC.CC+" -isystem /usr/include",
		"HOSTCXX="+h.HostCC.CXX+" -isystem /usr/include",
		"headers_install",
	)
}

var _ build.Pkg = (*HeaderPkg)(nil)
