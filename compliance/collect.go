package compliance

import (
	"errors"
	"fmt"
	"sort"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/license"
	pkgsource "github.com/Tnze/TnzeOS/pkgs/source"
)

// CollectSourcePackages walks the package graph and returns all source
// packages referenced through Evaluate dependencies.
func CollectSourcePackages(roots ...build.Pkg) ([]*pkgsource.SourcePkg, error) {
	sources := make(map[*pkgsource.SourcePkg]struct{})
	visited := make(map[build.Pkg]bool)
	visiting := make(map[build.Pkg]bool)

	var walk func(build.Pkg) error
	walk = func(pkg build.Pkg) error {
		pkg = normalizePkg(pkg)
		if pkg == nil {
			return errors.New("nil package")
		}
		if src, ok := pkg.(*pkgsource.SourcePkg); ok {
			sources[src] = struct{}{}
			return nil
		}
		if visited[pkg] {
			return nil
		}
		if visiting[pkg] {
			return fmt.Errorf("dependency cycle at package %s-%s", pkg.Name(), pkg.Version())
		}
		visiting[pkg] = true
		defer delete(visiting, pkg)

		rc := newRecordContext(nil)
		if err := pkg.Evaluate(rc); err != nil {
			return fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
		}
		deps, err := rc.finish()
		if err != nil {
			return fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
		}
		for _, d := range deps {
			if err := walk(d.pkg); err != nil {
				return err
			}
		}
		visited[pkg] = true
		return nil
	}

	for _, root := range roots {
		if err := walk(root); err != nil {
			return nil, err
		}
	}
	out := make([]*pkgsource.SourcePkg, 0, len(sources))
	for src := range sources {
		out = append(out, src)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PkgName != out[j].PkgName {
			return out[i].PkgName < out[j].PkgName
		}
		return out[i].PkgVersion < out[j].PkgVersion
	})
	return out, nil
}

// CollectHints returns package-local license hints keyed by HintKey.
func CollectHints(roots ...build.Pkg) (map[string]*license.Hint, error) {
	sources, err := CollectSourcePackages(roots...)
	if err != nil {
		return nil, err
	}
	hints := make(map[string]*license.Hint)
	for _, src := range sources {
		hint, err := src.LicenseHint()
		if err != nil {
			return nil, err
		}
		if hint != nil {
			hints[HintKey(src.PkgName, src.PkgVersion)] = hint
		}
	}
	return hints, nil
}
