package readline

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
)

const Version = "8.3"

// https://ftp.gnu.org/gnu/readline/readline-8.3.tar.gz

// configureArgs are the flags for ./configure.
//
// --with-curses makes configure use the ncurses library it finds on the system.
// --with-shared-termcap-library links libreadline.so itself against it; the
// upstream default is to leave the termcap symbols undefined, but CPython only
// links against -lreadline.
var configureArgs = []string{
	"--prefix=/usr",
	"--with-sysroot=/sysroot",
	"--with-curses",
	"--with-shared-termcap-library",
}

// ReadlinePkg builds GNU readline.
type ReadlinePkg struct {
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

	// NCurses provides the termcap functions used by readline.
	NCurses build.Pkg `dep-type:"build" dep-name:"ncurses"`

	CC   build.CCPkg `dep-type:"build" dep-name:"gcc|clang"`
	Make build.Pkg   `dep-type:"build" dep-name:"make"`

	LibC build.Pkg `dep-type:"runtime" dep-name:"glibc|musl"`
}

func FromSource(hostPkgs, targetPkgs build.PkgProvider, sourceManager *source.SourceManager) (*ReadlinePkg, error) {
	source, err := sourceManager.Fetch("readline")
	if err != nil {
		return nil, fmt.Errorf("failed to fetch source code for readline: %w", err)
	}

	var pkg ReadlinePkg
	pkg.Source = source

	if err := build.FillDeps(hostPkgs, targetPkgs, &pkg); err != nil {
		return nil, fmt.Errorf("failed to fill dependencies for readline: %w", err)
	}
	return &pkg, nil
}

// Descriptor implements [build.Pkg].
func (r *ReadlinePkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("readline", r.Source.Descriptor().Version, build.CategoryDefault, r)
	desc.Config = strings.Join(configureArgs, " ")
	return desc
}

// Evaluate implements [build.Pkg].
func (r *ReadlinePkg) Evaluate(ctx build.BuildContext) error {
	src, err := ctx.Input(build.OutputPath(r.Source))
	if err != nil {
		return err
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
	args = append(args, "CC="+r.CC.CC())
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ReadlinePkg)(nil)
