// Package bundle provides a package type that flattens several packages into
// one output directory.
package bundle

import (
	"crypto/sha3"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

// Bundle merges the outputs of several packages, and their runtime
// dependencies, into a single package output.
//
// The executor mounts a runtime dependency and its whole runtime closure as
// one overlay layer per package. That is exactly what a Bundle emulates, but
// it materializes the merged tree while it is built, so consumers mount a
// single layer instead of one for every transitive dependency. This is useful
// when a package such as systemd would otherwise exceed the kernel limit on
// overlay layers.
//
// The members are chosen by hand. Nothing is bundled automatically, and a
// bundle should only be introduced where the layer count is a problem, because
// it hides the individual members from consumers and makes rebuilds coarser.
//
// A Bundle behaves like a package that runtime-depends on its members:
//
//   - Each member is built before the bundle, but the executor does not mount
//     it while building the bundle; [Bundle.Evaluate] copies the member outputs
//     into the bundle output itself.
//   - Members are merged in the order of [Bundle.Packages]. A package is
//     merged after its runtime dependencies, matching overlay precedence, so
//     later members override files from earlier ones.
//   - The bundle has no runtime dependencies of its own. Consumers therefore
//     see just the bundle, which already contains the merged runtime closure.
//
// A Bundle must have its CoreUtils field filled with a package that provides
// cp, usually by passing it to [build.Fill].
type Bundle struct {
	// Name is the package name used in the output path. It defaults to
	// "bundle".
	Name string
	// Version is the package version used in the output path. It defaults to
	// "1".
	Version string
	// Packages are the packages to merge, in overlay order.
	Packages []build.Pkg

	// Remove lists paths, relative to the output root, to delete after the
	// members are merged. A nested bundle applies its own Remove list before
	// its parent merges later members, so it can strip development files from
	// a toolchain that a later libc member replaces.
	Remove []string

	// CoreUtils provides cp inside the build container.
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
}

// Provide implements [build.Provider]. It resolves a name to one of the
// bundle's members, or to the bundle itself when the name matches. Nested
// bundles are searched recursively, so a bundle can embed another environment
// and still expose its packages.
func (b *Bundle) Provide(name string) (build.Pkg, bool) {
	if b.name() == name {
		return b, true
	}
	for _, pkg := range b.Packages {
		if pkg == nil {
			continue
		}
		if pkg.Descriptor().Name == name {
			return pkg, true
		}
		if provider, ok := pkg.(build.Provider); ok {
			if found, ok := provider.Provide(name); ok {
				return found, true
			}
		}
	}
	return nil, false
}

// Descriptor implements [build.Pkg].
func (b *Bundle) Descriptor() *build.PkgDesc {
	desc := build.Descriptor(b.name(), b.version(), build.CategoryDefault, b)
	// Members are input deps: the executor builds them first, but does not
	// mount them. Evaluate merges their outputs explicitly.
	for _, pkg := range b.Packages {
		if pkg != nil {
			desc.InputDeps = append(desc.InputDeps, pkg)
		}
	}
	if len(b.Remove) > 0 {
		desc.Config = strings.Join(b.Remove, "\x00")
	}
	return desc
}

// Evaluate implements [build.Pkg].
func (b *Bundle) Evaluate(ctx build.BuildContext) error {
	merged := b.mergedPackages()
	if len(merged) == 0 {
		return nil
	}
	if b.CoreUtils == nil {
		return errors.New("bundle: CoreUtils is not set; fill the bundle with build.Fill")
	}

	ctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	ctx.SetEnv("LD_LIBRARY_PATH", "/usr/lib64:/usr/lib")

	// `cp -a SRC/. DST/` merges the tree at SRC into DST without nesting it
	// under DST/SRC. Passing several sources at once applies them in order, so
	// a later layer overwrites files from an earlier one, as bwrap overlays do.
	args := make([]string, 0, len(merged)+1)
	args = append(args, "-a")
	for _, pkg := range merged {
		src, err := ctx.Input(build.OutputPath(pkg))
		if err != nil {
			return fmt.Errorf("bundle %q: expose %s: %w", b.name(), build.FullName(pkg), err)
		}
		args = append(args, src+"/.")
	}
	args = append(args, ctx.Output())

	if err := ctx.Run(append([]string{"cp"}, args...)...); err != nil {
		return fmt.Errorf("bundle %q: merge packages: %w", b.name(), err)
	}
	for _, path := range b.Remove {
		rel := filepath.Clean(path)
		if rel == "." || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("bundle %q: invalid remove path %q", b.name(), path)
		}
		if err := ctx.Run("rm", "-rf", filepath.Join(ctx.Output(), rel)); err != nil {
			return fmt.Errorf("bundle %q: remove %s: %w", b.name(), path, err)
		}
	}
	return nil
}

// mergedPackages returns the outputs to merge, in overlay order.
//
// It mirrors the executor's runtime walk: for every member it emits the
// member's runtime closure first and then the member itself, and it drops
// duplicates. Ordering a dependency before its dependent makes the dependent
// override its dependency's files, just as the executor's per-package overlay
// layers do.
func (b *Bundle) mergedPackages() []build.Pkg {
	var (
		out     []build.Pkg
		added   = make(map[[32]byte]struct{})
		visited = make(map[[32]byte]struct{})
	)

	add := func(pkg build.Pkg) {
		hash := hashOf(pkg)
		if _, ok := added[hash]; ok {
			return
		}
		added[hash] = struct{}{}
		out = append(out, pkg)
	}

	var walk func(desc *build.PkgDesc)
	walk = func(desc *build.PkgDesc) {
		hash := hashOfDesc(desc)
		if _, ok := visited[hash]; ok {
			return
		}
		visited[hash] = struct{}{}
		for _, dep := range desc.RuntimeDeps {
			walk(dep.Descriptor())
			add(dep)
		}
	}

	for _, pkg := range b.Packages {
		if pkg == nil {
			continue
		}
		walk(pkg.Descriptor())
		add(pkg)
	}
	return out
}

func (b *Bundle) name() string {
	if b.Name == "" {
		return "bundle"
	}
	return b.Name
}

func (b *Bundle) version() string {
	if b.Version == "" {
		return "1"
	}
	return b.Version
}

func hashOf(pkg build.Pkg) [32]byte {
	return hashOfDesc(pkg.Descriptor())
}

func hashOfDesc(desc *build.PkgDesc) [32]byte {
	h := sha3.New256()
	desc.Hash(h)
	var sum [32]byte
	h.Sum(sum[:0])
	return sum
}

var _ build.Pkg = (*Bundle)(nil)
