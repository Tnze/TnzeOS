package linux

import (
	"fmt"
	"path/filepath"
	"runtime"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// HeaderPkg installs the userspace view of the kernel headers, e.g. for glibc.
type HeaderPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Rsync     build.Pkg `dep-type:"build" dep-name:"rsync"`
	Make      build.Pkg `dep-type:"build" dep-name:"make"`

	HostCC build.Toolchain `dep-type:"build"`

	Arch string
}

func FromSource(hostPkgs build.PkgProvider, sourceManager *source.SourceManager) (*HeaderPkg, error) {
	var pkg HeaderPkg
	source, err := sourceManager.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch linux source code: %w", err)
	}
	pkg.Source = source

	if pkg.HostCC, err = build.SelectToolchain(hostPkgs, gnu.TargetTriplet(runtime.GOARCH)); err != nil {
		return nil, fmt.Errorf("failed to select host toolchain for linux-headers: %w", err)
	}

	if err := build.FillDeps(hostPkgs, nil, &pkg); err != nil {
		return nil, err
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (h *HeaderPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("linux-headers", h.Source.Descriptor().Version, build.CategoryDefault, h)
	// The reflection hashes the raw Arch field, but the build uses ArchName,
	// which defaults an empty arch to the host's. Hash the effective name too.
	build.HashString(desc.ExtraConfig, ArchName(h.Arch))
	return desc
}

// Evaluate implements [build.Pkg].
func (h *HeaderPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(h.Source), "source")
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	return ctx.Run(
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
