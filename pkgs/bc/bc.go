package bc

import (
	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.08.2"

// https://ftp.gnu.org/gnu/bc/bc-1.08.2.tar.gz

var (
	configureArgs = []string{"--prefix=/usr"}
	// The out-of-tree build wants to regenerate the pre-built .info files,
	// which needs makeinfo and writes to the read-only source tree. Leave the
	// shipped .info files alone.
	makeArgs = []string{"MAKEINFO=true"}
)

// BcPkg builds GNU bc for the host platform.
type BcPkg struct {
	Source *source.SourcePkg `dep-type:"input"`
	Base   build.Pkg         `dep-type:"build" dep-name:"base"`
}

// Descriptor implements [build.Pkg].
func (p *BcPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor("bc", p.Source.Version, build.CategoryDefault, p)
	autoconf.Config(desc.ExtraConfig, configureArgs, makeArgs)
	return desc
}

// Evaluate implements [build.Pkg].
func (p *BcPkg) Evaluate(ctx build.BuildContext) error {
	return autoconf.Build(ctx, p.Source, configureArgs, makeArgs)
}

var _ build.Pkg = (*BcPkg)(nil)
