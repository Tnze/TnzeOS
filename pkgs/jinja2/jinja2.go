package jinja2

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.1.6"

// https://github.com/pallets/jinja/archive/refs/tags/3.1.6.tar.gz

// Jinja2Pkg installs the pure-Python Jinja2 package. systemd's meson build
// requires it to generate some of its sources.
type Jinja2Pkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Python    build.Pkg `dep-type:"build" dep-name:"python"`
	// MarkupSafe is imported by Jinja2 at runtime.
	MarkupSafe build.Pkg `dep-type:"build,runtime" dep-name:"markupsafe"`

	Name string
}

// Descriptor implements [build.Pkg].
func (j *Jinja2Pkg) Descriptor() *build.PkgDesc {
	name := j.Name
	if name == "" {
		name = "jinja2"
	}
	return build.Descriptor(name, j.Source.Version, build.CategoryDefault, j)
}

// Evaluate implements [build.Pkg].
func (j *Jinja2Pkg) Evaluate(ctx build.BuildContext) error {
	src, err := j.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	dest := filepath.Join(ctx.Output(), python.SitePackages)
	if err := ctx.Run("mkdir", "-p", dest); err != nil {
		return err
	}
	return ctx.Run("cp", "-a", filepath.Join(src, "src", "jinja2"), dest)
}

var _ build.Pkg = (*Jinja2Pkg)(nil)
