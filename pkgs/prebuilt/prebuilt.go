package prebuilt

import (
	"errors"
	"fmt"

	"github.com/Tnze/TnzeOS/build"
)

var ErrNotBuilt = errors.New("Prebuilt package not built")

type PrebuiltPkg struct {
	Name, Version string
	RuntimeDeps   []build.Pkg
}

// Descriptor implements [build.Pkg].
func (p *PrebuiltPkg) Descriptor() *build.PkgDesc {
	return &build.PkgDesc{
		Name:        p.Name,
		Version:     p.Version,
		Category:    build.CategoryPrebuilt,
		RuntimeDeps: p.RuntimeDeps,
	}
}

// Evaluate implements [build.Pkg].
func (p *PrebuiltPkg) Evaluate(ctx build.BuildContext) error {
	return ErrNotBuilt
}

// PackPkg packages the output of Built into a tarball published under As.
//
// Built is an "input" dependency: the executor builds it first, but does not
// mount it. The pack step exposes its output explicitly with
// [build.BuildContext.Input], so only that one package ends up in the tarball.
//
// The archive's top-level directory is renamed to the prebuilt identity of As,
// bridging the gap between the source-build hash (whole build graph) and the
// prebuilt hash (prebuilt descriptor only).
type PackPkg struct {
	Built build.Pkg `dep-type:"input"`

	Shell build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	Tar   build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip  build.Pkg `dep-type:"build" dep-name:"gzip"`

	// As is the prebuilt identity to publish under.
	As build.Pkg
}

// Descriptor implements [build.Pkg].
func (t *PackPkg) Descriptor() *build.PkgDesc {
	as := t.As.Descriptor()
	desc := build.Descriptor("pack-"+as.Name, as.Version, build.CategoryDefault, t)
	desc.Config = build.FullName(t.As)
	return desc
}

// Evaluate implements [build.Pkg].
func (t *PackPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	src, err := ctx.Input(build.OutputPath(t.Built))
	if err != nil {
		return err
	}

	name := build.FullName(t.As)
	script := fmt.Sprintf(
		"tar czf /output/%s.tar.gz --transform 's,^\\.,%s,' -C %s .",
		name, name, src,
	)
	return ctx.Run("bash", "-c", script)
}

var _ build.Pkg = (*PrebuiltPkg)(nil)
var _ build.Pkg = (*PackPkg)(nil)
