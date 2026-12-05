package build

import (
	"errors"
	"fmt"
	"reflect"
)

type PkgProvider interface {
	Provide(name string) (Pkg, error)
}

type SimpleProvider []Pkg

func (s SimpleProvider) Provide(name string) (Pkg, error) {
	for _, pkg := range s {
		if pkg.Descriptor().Name == name {
			return pkg, nil
		}
	}
	return nil, errFillDepsInvalidTarget
}

type MultiProvider []PkgProvider

func (m MultiProvider) Provide(name string) (Pkg, error) {
	for _, provider := range m {
		pkg, err := provider.Provide(name)
		if errors.Is(err, errPkgNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return pkg, nil
	}
	return nil, errPkgNotFound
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
		// Ignore fields not implemnt [Pkg]
		if !field.Type.ConvertibleTo(reflect.TypeFor[Pkg]()) {
			continue
		}

		// Ignore fields without dep-type tag
		typ, ok := field.Tag.Lookup("dep-type")
		if !ok {
			continue
		}

		// Skip fields that already filled
		if !pkg.IsNil() {
			continue
		}

		name, ok := field.Tag.Lookup("dep-name")
		if !ok {
			return fmt.Errorf("cannot fill dependency %s since there is no dep-name tag defined", field.Name)
		}

		var found Pkg
		var err error
		switch typ {
		case "build":
			found, err = hostPkgs.Provide(name)
		case "sysroot", "runtime":
			found, err = targetPkgs.Provide(name)
		}

		if err != nil {
			return fmt.Errorf("cannot provide %s: %w", name, err)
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
		return fmt.Errorf("cannot fill %s: %v not assignable to %v", name, foundPkg, pkg)
	}

	return nil
}
