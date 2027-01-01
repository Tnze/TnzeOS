// Package compliance implements license component graph analysis and source
// bundle licensing outside the build/exec core.
package compliance

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/license"
	pkgsource "github.com/Tnze/TnzeOS/pkgs/source"
)

// ComponentPkg declares license components carried by a package.
type ComponentPkg interface {
	Components() []license.Component
}

// PayloadPkg declares packages whose outputs are embedded in this package's
// artifact contents (for example filesystem images or initramfs).
type PayloadPkg interface {
	Payloads() []build.Pkg
}

// Options configures an Analyzer.
type Options struct {
	TargetDir string
	// BundleDir is the source bundle being consumed, if any.
	BundleDir string
	// IndexFile is the upstream index used to resolve source URLs in index
	// mode. It is ignored when BundleDir is set.
	IndexFile string
	// Cache overrides the default license cache under TargetDir/meta/licenses.
	Cache *license.Cache
}

// PackageInfo is the compliance view of a resolved package.
type PackageInfo struct {
	Name       string
	Version    string
	Components []license.Component
}

// Analyzer walks a package graph independently of build/exec, resolves source
// licenses, and validates artifact contents.
type Analyzer struct {
	targetDir  string
	cache      *license.Cache
	bundleDir  string
	bundleMeta *BundleMetadata
	index      *index.Index

	resolved       map[build.Pkg]*packageState
	resolving      map[build.Pkg]bool
	sourceResolved map[*pkgsource.SourcePkg]bool
}

type packageState struct {
	pkg       build.Pkg
	content   []license.Component
	installed []license.Component
}

type resolvedDep struct {
	role  depRole
	pkg   build.Pkg
	state *packageState
}

func NewAnalyzer(opts Options) (*Analyzer, error) {
	cache := opts.Cache
	if cache == nil {
		cache = license.NewCache(opts.TargetDir)
	}
	a := &Analyzer{
		targetDir:      opts.TargetDir,
		cache:          cache,
		bundleDir:      opts.BundleDir,
		resolved:       make(map[build.Pkg]*packageState),
		resolving:      make(map[build.Pkg]bool),
		sourceResolved: make(map[*pkgsource.SourcePkg]bool),
	}
	switch {
	case opts.BundleDir != "":
		meta, err := ReadBundleMetadata(opts.BundleDir)
		if err != nil {
			return nil, err
		}
		a.bundleMeta = meta
	case opts.IndexFile != "":
		idx, err := index.Load(opts.IndexFile)
		if err != nil {
			return nil, err
		}
		a.index = idx
	}
	return a, nil
}

func normalizePkg(pkg build.Pkg) build.Pkg {
	if pkg == nil {
		return nil
	}
	if tc, ok := pkg.(build.Toolchain); ok {
		if tc.ToolchainBundle == nil {
			return nil
		}
		return tc.ToolchainBundle
	}
	if tc, ok := pkg.(*build.Toolchain); ok {
		if tc == nil || tc.ToolchainBundle == nil {
			return nil
		}
		return tc.ToolchainBundle
	}
	return pkg
}

// Validate resolves the graph and validates that every root artifact only
// contains components with resolved licenses.
func (a *Analyzer) Validate(roots ...build.Pkg) error {
	for _, root := range roots {
		st, err := a.resolve(root)
		if err != nil {
			return err
		}
		if err := validateArtifactComponents(st); err != nil {
			return err
		}
	}
	return nil
}

// PackageInfo returns the component closure of pkg after validating that it is
// a valid artifact.
func (a *Analyzer) PackageInfo(pkg build.Pkg) (*PackageInfo, error) {
	st, err := a.resolve(pkg)
	if err != nil {
		return nil, err
	}
	if err := validateArtifactComponents(st); err != nil {
		return nil, err
	}
	return &PackageInfo{
		Name:       st.pkg.Name(),
		Version:    st.pkg.Version(),
		Components: append([]license.Component(nil), st.installed...),
	}, nil
}

func (a *Analyzer) checkDependency(pkg build.Pkg) error {
	if src, ok := pkg.(*pkgsource.SourcePkg); ok {
		if err := a.ensureSourceComponent(src); err != nil {
			return err
		}
	}
	if pkg.Category() == build.CategorySourceCode {
		return validateSourceDependency(pkg)
	}
	return nil
}

func (a *Analyzer) resolve(pkg build.Pkg) (*packageState, error) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		return nil, errors.New("nil package")
	}
	if st, ok := a.resolved[pkg]; ok {
		return st, nil
	}
	if a.resolving[pkg] {
		return nil, fmt.Errorf("dependency cycle at package %s-%s", pkg.Name(), pkg.Version())
	}
	a.resolving[pkg] = true
	defer delete(a.resolving, pkg)

	if src, ok := pkg.(*pkgsource.SourcePkg); ok {
		if err := a.ensureSourceComponent(src); err != nil {
			return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
		}
	}

	rc := newRecordContext(a.checkDependency)
	if err := pkg.Evaluate(rc); err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}
	deps, err := rc.finish()
	if err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}
	if err := validateExplicitComponents(pkg); err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}

	resolvedDeps := make([]resolvedDep, 0, len(deps))
	depByPkg := make(map[build.Pkg]*packageState, len(deps))
	for _, d := range deps {
		depPkg := normalizePkg(d.pkg)
		if depPkg == nil {
			return nil, fmt.Errorf("package %s-%s: nil dependency", pkg.Name(), pkg.Version())
		}
		depState, err := a.resolve(depPkg)
		if err != nil {
			return nil, err
		}
		resolvedDeps = append(resolvedDeps, resolvedDep{role: d.role, pkg: depPkg, state: depState})
		depByPkg[depPkg] = depState
	}

	closure, err := computeComponentClosure(pkg, resolvedDeps, depByPkg)
	if err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}
	if err := validateComponentClosure(pkg, closure); err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}

	st := &packageState{
		pkg:       pkg,
		content:   closure.content,
		installed: closure.installed,
	}
	a.resolved[pkg] = st
	return st, nil
}

func componentLabel(c license.Component) string {
	name := c.Name
	if name == "" {
		name = "unknown"
	}
	if c.Version == "" {
		return name
	}
	return name + "-" + c.Version
}

func validateLicenseComponent(c license.Component) error {
	if !c.Resolved() {
		reason := c.Reason
		if reason == "" {
			reason = "no license expression"
		}
		return fmt.Errorf("component %s has unresolved license: %s", componentLabel(c), reason)
	}
	if err := license.ValidateExpression(c.Expression); err != nil {
		return fmt.Errorf("component %s: %w", componentLabel(c), err)
	}
	return nil
}

func validateExplicitComponents(pkg build.Pkg) error {
	if pkg.Category() == build.CategoryPrebuilt {
		return nil
	}
	cp, ok := pkg.(ComponentPkg)
	if !ok {
		return nil
	}
	for _, c := range cp.Components() {
		if err := validateLicenseComponent(c); err != nil {
			return err
		}
	}
	return nil
}

func validateSourceDependency(pkg build.Pkg) error {
	cp, ok := pkg.(ComponentPkg)
	if !ok {
		return fmt.Errorf("source package %s-%s does not implement compliance.ComponentPkg", pkg.Name(), pkg.Version())
	}
	comps := cp.Components()
	if len(comps) == 0 {
		return fmt.Errorf("source package %s-%s has no license components", pkg.Name(), pkg.Version())
	}
	for _, c := range comps {
		if err := validateLicenseComponent(c); err != nil {
			return err
		}
	}
	return nil
}

type componentClosure struct {
	own       []license.Component
	content   []license.Component
	installed []license.Component
}

func computeComponentClosure(pkg build.Pkg, deps []resolvedDep, depByPkg map[build.Pkg]*packageState) (componentClosure, error) {
	var cl componentClosure

	explicit := []license.Component(nil)
	if cp, ok := pkg.(ComponentPkg); ok {
		explicit = append(explicit, cp.Components()...)
	}
	if pkg.Category() == build.CategoryPrebuilt && len(explicit) == 0 {
		// Unlicensed prebuilt packages are allowed as build tools; this
		// placeholder makes them fail when they enter artifact contents.
		explicit = append(explicit, license.Component{Name: pkg.Name(), Version: pkg.Version()})
	}

	own := append([]license.Component(nil), explicit...)
	for _, d := range deps {
		if d.role == depInput {
			own = append(own, d.state.content...)
		}
	}
	cl.own = normalizeComponents(own)

	cl.content = append([]license.Component(nil), cl.own...)
	if pp, ok := pkg.(PayloadPkg); ok {
		for _, q := range pp.Payloads() {
			q = normalizePkg(q)
			if q == nil {
				continue
			}
			st, ok := depByPkg[q]
			if !ok {
				return cl, fmt.Errorf("payload package %s-%s is not a dependency declared in Evaluate", q.Name(), q.Version())
			}
			cl.content = append(cl.content, st.installed...)
		}
	}
	cl.content = normalizeComponents(cl.content)

	cl.installed = append([]license.Component(nil), cl.content...)
	for _, d := range deps {
		if d.role == depSysroot {
			cl.installed = append(cl.installed, d.state.installed...)
		}
	}
	cl.installed = normalizeComponents(cl.installed)
	return cl, nil
}

func validateComponentClosure(pkg build.Pkg, cl componentClosure) error {
	_, isPayload := pkg.(PayloadPkg)
	// Explicit and source components are validated strictly elsewhere.
	// Unresolved components left here come from unlicensed prebuilt build
	// tools, which are allowed until they enter artifact contents.
	for _, c := range cl.own {
		if c.Resolved() {
			if err := validateLicenseComponent(c); err != nil {
				return err
			}
		}
	}
	if isPayload {
		for _, c := range cl.content {
			if err := validateLicenseComponent(c); err != nil {
				return err
			}
		}
	}

	switch pkg.Category() {
	case build.CategorySourceCode:
		if _, ok := pkg.(ComponentPkg); !ok || len(cl.own) == 0 {
			return fmt.Errorf("source package %s-%s has no license components", pkg.Name(), pkg.Version())
		}
	case build.CategoryDefault:
		if len(cl.own) == 0 && !isPayload {
			return fmt.Errorf("package %s-%s has no license components: implement compliance.ComponentPkg or compliance.PayloadPkg", pkg.Name(), pkg.Version())
		}
	}
	return nil
}

func validateArtifactComponents(st *packageState) error {
	for _, c := range st.installed {
		if err := validateLicenseComponent(c); err != nil {
			return fmt.Errorf("artifact %s-%s contains %w", st.pkg.Name(), st.pkg.Version(), err)
		}
	}
	return nil
}

func normalizeComponents(comps []license.Component) []license.Component {
	type componentKey struct {
		name, version, source, expr string
	}
	byKey := make(map[componentKey]license.Component, len(comps))
	for _, c := range comps {
		if c.Expression != "" {
			c.Expression = license.NormalizeExpression(c.Expression)
		}
		key := componentKey{c.Name, c.Version, c.Source.SHA3, c.Expression}
		if _, ok := byKey[key]; ok {
			continue
		}
		if len(c.Files) > 0 {
			c.Files = append([]license.File(nil), c.Files...)
			sort.Slice(c.Files, func(i, j int) bool {
				return c.Files[i].SourcePath < c.Files[j].SourcePath
			})
		}
		byKey[key] = c
	}
	out := make([]license.Component, 0, len(byKey))
	for _, c := range byKey {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Version != b.Version {
			return a.Version < b.Version
		}
		if a.Source.SHA3 != b.Source.SHA3 {
			return a.Source.SHA3 < b.Source.SHA3
		}
		return strings.Compare(a.Expression, b.Expression) < 0
	})
	return out
}
