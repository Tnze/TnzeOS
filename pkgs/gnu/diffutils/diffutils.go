package diffutils

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/pkgs/gnu"
)

// https://ftp.gnu.org/gnu/diffutils/diffutils-3.12.tar.xz

// DiffutilsPkg builds GNU diffutils.
type DiffutilsPkg struct {
	Source build.Pkg `dep-type:"input"`

	Bash      build.Pkg `dep-type:"build" dep-name:"bash"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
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
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager, triplets gnu.PlatformTriplets) (*DiffutilsPkg, error) {
	source, err := sourceManager.Fetch("diffutils")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for diffutils: %w", err)
	}

	var pkg DiffutilsPkg
	pkg.Source = source
	pkg.PlatformTriplets = triplets

	if pkg.CC, err = build.SelectToolchain(hostPkgs, triplets.Host); err != nil {
		return nil, fmt.Errorf("failed to select C toolchain for diffutils: %w", err)
	}
	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for diffutils: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
//
// PlatformTriplets is a struct field, so [build.Descriptor] hashes it into the
// package identity automatically. The embedded config.site feeds configure
// decisions that affect the result but is only written out at evaluate time,
// so it is hashed manually.
func (p *DiffutilsPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("diffutils", p.Source.Descriptor().Version, build.CategoryDefault, p)
	build.HashString(desc.ExtraConfig, configSiteContent)
	return desc
}

//go:embed config.site
var configSiteContent string

// Evaluate implements [build.Pkg].
func (p *DiffutilsPkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(p.Source), "source")
	if err != nil {
		return err
	}

	// config.site answers the configure probes that cannot run test programs
	// while cross compiling; see the file for details.
	configSite, err := os.CreateTemp(os.TempDir(), "config.site-*")
	if err != nil {
		return fmt.Errorf("failed to create tmp file for config.site: %w", err)
	}
	defer os.Remove(configSite.Name())

	if _, err := configSite.WriteString(configSiteContent); err != nil {
		return fmt.Errorf("failed to write config.site: %w", err)
	}
	if err := configSite.Close(); err != nil {
		return fmt.Errorf("failed to close tmp file: %w", err)
	}
	config, err := ctx.Input(configSite.Name(), "config.site")
	if err != nil {
		return err
	}
	ctx.SetEnv("CONFIG_SITE", config)

	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	ctx.SetEnv("CC", p.CC.CC)
	ctx.SetEnv("CFLAGS", strings.Join(slices.Concat(p.CC.CFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("CXXFLAGS", strings.Join(slices.Concat(p.CC.CXXFLAGS, []string{"--sysroot=/sysroot"}), " "))
	ctx.SetEnv("LDFLAGS", strings.Join(slices.Concat(p.CC.LDFLAGS, []string{"--sysroot=/sysroot"}), " "))

	cmdline := []string{
		filepath.Join(src, "configure"),
		"--prefix=/usr",
		// "--with-sysroot=/sysroot",
		p.PlatformTriplets.BuildArg(),
		p.PlatformTriplets.HostArg(),
		"--disable-nls",
	}

	if err := ctx.Run(cmdline...); err != nil {
		return err
	}

	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*DiffutilsPkg)(nil)
