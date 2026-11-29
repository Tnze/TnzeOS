package systemd

import (
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "262.2"

// https://github.com/systemd/systemd/archive/refs/tags/v262.2.tar.gz

// mesonArgs are the meson configuration options.
//
//   - split-bin keeps everything under /usr; the bootstrap rootfs is usr-merged
//     and a real /bin directory would shadow the /bin -> usr/bin symlink.
//   - mode=release disables the developer-only checks and extra programs.
//   - translations only add build-time dependencies for messages nobody ships.
//   - libcrypt is disabled because glibc no longer ships libcrypt.
//
// Everything else is left at the upstream default.
var mesonArgs = []string{
	"-Dmode=release",
	"-Dsplit-bin=false",
	"-Dtranslations=false",
	"-Dtests=false",
	"-Dlibcrypt=disabled",
}

// SystemdPkg builds systemd for the host platform.
type SystemdPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	Awk       build.Pkg `dep-type:"build" dep-name:"gawk|awk"`
	M4        build.Pkg `dep-type:"build" dep-name:"m4"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	Tar       build.Pkg `dep-type:"build" dep-name:"tar"`

	CC       build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils build.Pkg `dep-type:"build" dep-name:"binutils"`
	Make     build.Pkg `dep-type:"build" dep-name:"make"`
	Python   build.Pkg `dep-type:"build" dep-name:"python"`
	// Gperf, Meson and Ninja are build tools that are not published.
	Gperf   build.Pkg `dep-type:"build" dep-name:"gperf"`
	Meson   build.Pkg `dep-type:"build" dep-name:"meson"`
	Ninja   build.Pkg `dep-type:"build" dep-name:"ninja"`
	PkgConf build.Pkg `dep-type:"build" dep-name:"pkgconf"`
	// Jinja2 is required by the build system; MarkupSafe comes with it.
	Jinja2 build.Pkg `dep-type:"build" dep-name:"jinja2"`

	LibC         build.Pkg `dep-type:"sysroot,runtime" dep-name:"glibc|musl"`
	LinuxHeaders build.Pkg `dep-type:"sysroot" dep-name:"linux-headers"`

	Name string
}

// Descriptor implements [build.Pkg].
func (s *SystemdPkg) Descriptor() *build.PkgDesc {
	name := s.Name
	if name == "" {
		name = "systemd"
	}
	desc := build.Descriptor(name, s.Source.Version, build.CategoryDefault, s)
	desc.Config = strings.Join(mesonArgs, " ")
	return desc
}

// Evaluate implements [build.Pkg].
func (s *SystemdPkg) Evaluate(ctx build.BuildContext) error {
	src, err := s.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("CC", "gcc")

	args := append([]string{"meson", "setup", "build", src}, mesonArgs...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("ninja", "-C", "build"); err != nil {
		return err
	}
	ctx.SetEnv("DESTDIR", ctx.Output())
	return ctx.Run("ninja", "-C", "build", "install")
}

var _ build.Pkg = (*SystemdPkg)(nil)
