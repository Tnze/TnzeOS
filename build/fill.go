package build

import (
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"reflect"
	"regexp"
)

type PkgProvider interface {
	AllPkgs() iter.Seq[Pkg]
}

type SimpleProvider []Pkg

func (s SimpleProvider) AllPkgs() iter.Seq[Pkg] {
	return func(yield func(Pkg) bool) {
		for _, pkg := range s {
			if !yield(pkg) {
				break
			}
		}
	}
}

type MultiProvider []PkgProvider

func (m MultiProvider) AllPkgs() iter.Seq[Pkg] {
	return func(yield func(Pkg) bool) {
		for _, provider := range m {
			for pkg := range provider.AllPkgs() {
				if !yield(pkg) {
					return
				}
			}
		}
	}
}

var (
	errFillDepsInvalidTarget = errors.New("value must be a pointer to struct")
	errPkgNotFound           = errors.New("package not found")
)

func ErrPkgNotFound() error { return errPkgNotFound }

func FillDeps(hostPkgs, targetPkgs PkgProvider, v any) error {
	pkg := reflect.ValueOf(v)
	if pkg.Kind() != reflect.Pointer {
		return errFillDepsInvalidTarget
	}
	pkg = pkg.Elem()
	if pkg.Kind() != reflect.Struct {
		return errFillDepsInvalidTarget
	}

	for field, pkg := range pkg.Fields() {
		// Ignore fields not implement [Pkg]
		if !field.Type.ConvertibleTo(reflect.TypeFor[Pkg]()) {
			continue
		}

		// Ignore fields without dep-type tag
		typ, ok := field.Tag.Lookup("dep-type")
		if !ok {
			continue
		}

		// Struct dependencies (e.g. [Toolchain]) are filled manually by the
		// package's FromSource; [Descriptor] guards their zero values.
		if field.Type.Kind() == reflect.Struct {
			continue
		}

		// Skip fields that already filled
		if !pkg.IsNil() {
			continue
		}

		depType := parseDepType(typ)

		name, ok := field.Tag.Lookup("dep-name")
		if !ok {
			return fmt.Errorf("cannot fill dependency %s since there is no dep-name tag defined", field.Name)
		}

		r, err := regexp.Compile(`\A(?:` + name + `)\z`)
		if err != nil {
			return fmt.Errorf("invalid dep-name cannot run as regexp: %w", err)
		}

		var provider PkgProvider
		switch {
		case depType.has(depBuild):
			provider = hostPkgs
		case depType.has(depRuntime | depSysroot):
			provider = targetPkgs
		default:
			return fmt.Errorf("unsupported dep-type: %s", typ)
		}

		found := FindPkgByName(provider, r)
		if found == nil {
			if depType&depOptional != 0 {
				continue
			}

			var pkgList []string
			if provider != nil {
				for pkg := range provider.AllPkgs() {
					pkgList = append(pkgList, pkg.Descriptor().Name)
				}
			}
			slog.Error("Cannot found package", "want", name, "availiable", pkgList)
			return fmt.Errorf("cannot provide %s dependency %s: %w", typ, name, errPkgNotFound)
		}

		foundPkg := reflect.ValueOf(found)

		// It is most likely that the field is a [Pkg]
		if foundPkg.Type().AssignableTo(pkg.Type()) {
			pkg.Set(foundPkg)
			continue
		}

		// Or maybe the field need specific implement
		if elem := foundPkg.Elem(); elem.Type().AssignableTo(pkg.Type()) {
			pkg.Send(elem)
			continue
		}

		// Nothing we can do
		return fmt.Errorf("cannot fill %s: %v not assignable to %v", name, foundPkg.Type(), pkg.Type())
	}

	return nil
}

func FindPkgByName(provider PkgProvider, reg *regexp.Regexp) Pkg {
	if provider == nil {
		return nil
	}
	for pkg := range provider.AllPkgs() {
		if reg.MatchString(pkg.Descriptor().Name) {
			return pkg
		}
	}
	return nil
}
