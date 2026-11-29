package ninja

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.13.2"

// https://github.com/ninja-build/ninja/archive/refs/tags/v1.13.2.tar.gz

// NinjaPkg builds the Ninja build tool with its own bootstrap script.
type NinjaPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Sed       build.Pkg `dep-type:"build" dep-name:"sed"`
	Grep      build.Pkg `dep-type:"build" dep-name:"grep"`
	CC        build.Pkg `dep-type:"build" dep-name:"gcc|cc"`
	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	Python    build.Pkg `dep-type:"build" dep-name:"python"`

	Name string
}

// Descriptor implements [build.Pkg].
func (n *NinjaPkg) Descriptor() *build.PkgDesc {
	name := n.Name
	if name == "" {
		name = "ninja"
	}
	return build.Descriptor(name, n.Source.Version, build.CategoryDefault, n)
}

// Evaluate implements [build.Pkg].
func (n *NinjaPkg) Evaluate(ctx build.BuildContext) error {
	src, err := n.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")
	ctx.SetEnv("CXX", "g++")

	// configure.py finds its sources relative to itself and writes the build
	// file and the resulting binary to the current (writable) directory.
	if err := ctx.Run("python3", filepath.Join(src, "configure.py"), "--bootstrap"); err != nil {
		return err
	}
	out := filepath.Join(ctx.Output(), "usr", "bin")
	if err := ctx.Run("mkdir", "-p", out); err != nil {
		return err
	}
	return ctx.Run("cp", "-a", "ninja", out)
}

var _ build.Pkg = (*NinjaPkg)(nil)
