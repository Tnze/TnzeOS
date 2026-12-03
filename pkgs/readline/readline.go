package readline

import (
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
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
	"--with-curses",
	"--with-shared-termcap-library",
}

// ReadlinePkg builds GNU readline.
type ReadlinePkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	// NCurses provides the termcap functions used by readline. It must be
	// reachable by the target compiler, so it is a runtime dep too: runtime deps
	// are mounted in /sysroot.
	NCurses build.Pkg `dep-type:"build,runtime" dep-name:"ncurses"`

	Target string
	Build  string
	Name   string
}

// Descriptor implements [build.Pkg].
func (r *ReadlinePkg) Descriptor() *build.PkgDesc {
	name := r.Name
	if name == "" {
		name = "readline"
	}
	desc := build.Descriptor(name, r.Source.Version, build.CategoryDefault, r)
	desc.Config = strings.Join(configureArgs, " ") + " " + r.Target + " " + r.Build
	return desc
}

// Evaluate implements [build.Pkg].
func (r *ReadlinePkg) Evaluate(ctx build.BuildContext) error {
	src, err := r.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("MAKEFLAGS", "--jobserver-auth=fifo:"+ctx.JobServer())

	args := append([]string{filepath.Join(src, "configure")}, configureArgs...)
	args = append(args, autoconf.CrossArgs(r.Target, r.Build)...)
	if err := ctx.Run(args...); err != nil {
		return err
	}
	if err := ctx.Run("make"); err != nil {
		return err
	}
	return ctx.Run("make", "install", "DESTDIR="+ctx.Output())
}

var _ build.Pkg = (*ReadlinePkg)(nil)
