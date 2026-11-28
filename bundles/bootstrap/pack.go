package main

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

// Item pairs a package built from source with the prebuilt identity it is
// published under.
type Item struct {
	Built build.Pkg
	As    build.Pkg
}

// PackPkg packs several built packages into one tarball. Each built tree is
// renamed to the full name of its prebuilt identity, so the archive has one
// top-level directory per prebuilt package.
//
// The built packages are "input" dependencies: the executor builds them first
// but does not mount them. Evaluate exposes each one explicitly with
// [build.BuildContext.Input].
type PackPkg struct {
	Shell build.Pkg `dep-type:"build" dep-name:"bash|sh"`
	Tar   build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip  build.Pkg `dep-type:"build" dep-name:"gzip"`

	// Packages are the items to pack, in archive order.
	Packages []Item
	// Name is the archive base name, without ".tar.gz".
	Name string
}

func (t *PackPkg) archiveName() string {
	if t.Name == "" {
		return "bootstrap"
	}
	return t.Name
}

// Descriptor implements [build.Pkg].
func (t *PackPkg) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(t.archiveName(), "1.0.0", build.CategoryDefault, t)

	var config strings.Builder
	for _, item := range t.Packages {
		desc.InputDeps = append(desc.InputDeps, item.Built)
		config.WriteString(build.FullName(item.Built))
		config.WriteByte(' ')
		config.WriteString(build.FullName(item.As))
		config.WriteByte('\n')
	}
	desc.Config = config.String()
	return desc
}

// Evaluate implements [build.Pkg].
func (t *PackPkg) Evaluate(ctx build.BuildContext) error {
	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	archive := filepath.Join(ctx.Output(), t.archiveName()+".tar.gz")
	args := []string{"czf", archive}
	inputs := make([]string, 0, len(t.Packages))
	for _, item := range t.Packages {
		src, err := ctx.Input(build.OutputPath(item.Built))
		if err != nil {
			return err
		}
		inputs = append(inputs, src)
		args = append(args,
			"--transform", "s,^"+regexp.QuoteMeta(src)+","+build.FullName(item.As)+",",
		)
	}

	args = append(args, "-C", "/build")
	args = append(args, inputs...)
	return ctx.Run(append([]string{"tar"}, args...)...)
}

var _ build.Pkg = (*PackPkg)(nil)
