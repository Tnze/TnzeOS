package meson

import (
	"path/filepath"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const Version = "1.12.1"

// https://github.com/mesonbuild/meson/releases/download/1.12.1/meson-1.12.1.tar.gz

// MesonPkg installs Meson from its source tree. Meson is pure Python; the
// launcher is a small script that adds the installed module directory to
// sys.path, so setuptools/pip are not needed.
type MesonPkg struct {
	Source *source.SourcePkg `dep-type:"input"`

	Shell     build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	Python    build.Pkg `dep-type:"build" dep-name:"python"`

	Name string
}

// Descriptor implements [build.Pkg].
func (m *MesonPkg) Descriptor() *build.PkgDesc {
	name := m.Name
	if name == "" {
		name = "meson"
	}
	return build.Descriptor(name, m.Source.Version, build.CategoryDefault, m)
}

// Evaluate implements [build.Pkg].
func (m *MesonPkg) Evaluate(ctx build.BuildContext) error {
	src, err := m.Source.Input(ctx)
	if err != nil {
		return err
	}
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	const moduleDir = "/usr/lib/meson"
	out := ctx.Output()
	if err := ctx.Run("mkdir", "-p", filepath.Join(out, moduleDir), filepath.Join(out, "usr", "bin")); err != nil {
		return err
	}
	if err := ctx.Run("cp", "-a", filepath.Join(src, "mesonbuild"), filepath.Join(out, moduleDir)); err != nil {
		return err
	}

	launcher := filepath.Join(out, "usr", "bin", "meson")
	script := "cat > " + launcher + " <<'EOF'\n" +
		"#!/usr/bin/python3\n" +
		"import sys\n" +
		"sys.path.insert(0, \"" + moduleDir + "\")\n" +
		"from mesonbuild import mesonmain\n" +
		"sys.exit(mesonmain.main())\n" +
		"EOF\n" +
		"chmod +x " + launcher + "\n"
	return ctx.Run("bash", "-c", script)
}

var _ build.Pkg = (*MesonPkg)(nil)
