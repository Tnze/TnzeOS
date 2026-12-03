package gzip

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.15"

// https://ftp.gnu.org/gnu/gzip/gzip-1.15.tar.xz

var configureArgs = []string{"--prefix=/usr", "--disable-nls"}

// GzipPkg builds GNU gzip.
type GzipPkg struct {
	Source  *source.SourcePkg `dep-type:"input"`
	Base    build.Pkg         `dep-type:"build" dep-name:"base"`
	Sysroot build.Pkg         `dep-type:"sysroot" dep-name:"sysroot"`

	Target string
	// Build is the GNU triplet of the build machine. Set it for a Canadian
	// cross build.
	Build string
}

func (p *GzipPkg) args() []string {
	args := append([]string{}, configureArgs...)
	if p.Target != "" {
		// gzip.h defines an internal `head` macro. Some Linux UAPI headers have
		// a struct member with that name, notably aarch64's <asm/sigcontext.h>
		// (`struct _aarch64_ctx head;`), so the macro turns the declaration into
		// a syntax error. MAXSEG_64K selects gzip's two-array tab_prefix layout,
		// which names the macro `tab_prefix1` instead. The name is historical;
		// on a 64-bit target it only changes the internal storage layout.
		args = append(args, "CPPFLAGS=-DMAXSEG_64K")
	}
	return append(args, autoconf.CrossArgs(p.Target, p.Build)...)
}

// Descriptor implements [build.Pkg].
func (p *GzipPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("gzip", p.Source.Version, build.CategoryDefault, p)
	desc.Config = autoconf.Config(p.args(), nil)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *GzipPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, p.args(), nil)
}

var _ build.Pkg = (*GzipPkg)(nil)
