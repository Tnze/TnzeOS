package markupsafe

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/python"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "3.0.4"

// https://github.com/pallets/markupsafe/archive/refs/tags/3.0.4.tar.gz

// MarkupSafePkg installs the pure-Python MarkupSafe package. It is a runtime
// dependency of Jinja2, which systemd's build system needs.
type MarkupSafePkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Python    build.Pkg `dep-type:"build" dep-name:"python"`

	Name string
}

// Descriptor implements [build.Pkg].
func (m *MarkupSafePkg) Descriptor() *build.PkgDesc {
	name := m.Name
	if name == "" {
		name = "markupsafe"
	}
	return build.Descriptor(name, m.Source.Version, build.CategoryDefault, m)
}

// Evaluate implements [build.Pkg].
func (m *MarkupSafePkg) Evaluate(ctx build.BuildContext) error {
	src, err := m.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	dest := filepath.Join(ctx.Output(), python.SitePackages)
	if err := ctx.Run("mkdir", "-p", dest); err != nil {
		return err
	}
	return ctx.Run("cp", "-a", filepath.Join(src, "src", "markupsafe"), dest)
}

var _ build.Pkg = (*MarkupSafePkg)(nil)
