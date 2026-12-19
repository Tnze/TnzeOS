package binutils

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

type BinutilsPkg struct {
	Source build.Pkg `dep-type:"input"`

	// ProgramPrefix is the prefix binutils installs its tools with. It is the
	// target triplet plus "-" when building a cross toolchain (the installed
	// tools get the triplet prefix, e.g. "x86_64-pc-linux-gnu-ar"), and empty
	// for a native toolchain, where the tools are installed unprefixed.
	ProgramPrefix string

	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	// An already-built binutils (the prebuilts', or the cross binutils created
	// before this one) used to build binutils itself. The provider resolves
	// this by first match, so the rebuilt binutils must not be in it.
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	CC     build.Toolchain `dep-type:"build"`
	HostCC build.Toolchain `dep-type:"build"`
	Make   build.Pkg       `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`

	PlatformTriplets gnu.PlatformTriplets
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*BinutilsPkg, error) {
	source, err := sourceManager.Fetch("binutils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for binutils: %w", err)
	}

	var pkg BinutilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for binutils: %w", err)
	}
	if pkg.HostCC, err = build.SelectToolchain(hostPkgs, triplets.Build); err != nil {
		return nil, fmt.Errorf("failed to select build toolchain for binutils: %w", err)
	}

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for binutils: %w", err)
	}

	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (b *BinutilsPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("binutils", b.Source.Descriptor().Version, build.CategoryDefault, b)
	return desc
}

// Evaluate implements [build.Pkg].
func (b *BinutilsPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(b.Source))
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(b.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(b.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(b.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))
	if s := strings.Join(b.HostCC.CFLAGS, " "); s != "" {
		ctx.SetEnv("CFLAGS_FOR_BUILD", s)
	}
	if s := strings.Join(b.HostCC.LDFLAGS, " "); s != "" {
		ctx.SetEnv("LDFLAGS_FOR_BUILD", s)
	}

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		"--with-sysroot=/sysroot",
		b.PlatformTriplets.BuildArg(),
		b.PlatformTriplets.HostArg(),
		b.PlatformTriplets.TargetArg(),
		"--disable-multilib",
		"--disable-nls",
		"--disable-werror",
	}
	cmdline = append(cmdline, "CC="+b.CC.CC)
	cmdline = append(cmdline, "CC_FOR_BUILD="+b.HostCC.CC)
	if err := ctx.Run(cmdline...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

// Target implements [build.BinUtilsPkg]
func (b *BinutilsPkg) Target() string {
	return b.PlatformTriplets.Target
}

// ToolPrefix implements [build.BinUtilsPkg]
func (b *BinutilsPkg) ToolPrefix() string {
	return b.ProgramPrefix
}

var _ build.Pkg = (*BinutilsPkg)(nil)
