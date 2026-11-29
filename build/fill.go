package build

import (
	"fmt"
	"reflect"
	"strings"
)

// Provider is implemented by values that resolve packages by name. [Provide]
// uses it before falling back to reflection, so a type such as
// [bundle.Bundle] can serve as a named package set.
type Provider interface {
	Provide(name string) (Pkg, bool)
}

// Provide looks up a package by name from a provider.
//
// A provider is either a value implementing [Provider], or a struct (or
// pointer to a struct) whose fields hold build.Pkg values, either as interface
// fields or as concrete types implementing Pkg on a pointer receiver. Provide
// matches name against each package's [PkgDesc.Name]. Zero-valued entries
// simply never match.
func Provide(provider any, name string) (Pkg, bool) {
	if p, ok := provider.(Provider); ok && p != nil {
		return p.Provide(name)
	}

	v := reflect.ValueOf(provider)
	if !v.IsValid() {
		return nil, false
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, false
	}

	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		pkg, ok := pkgOfField(v.Field(i))
		if !ok {
			continue
		}
		if pkg.Descriptor().Name == name {
			return pkg, true
		}
	}
	return nil, false
}

// Fill fills the dependency fields of target with packages from providers.
//
// target must be a pointer to a package struct. For every build.Pkg field
// that carries a `dep-name` tag, Fill resolves the tag against the providers
// and assigns the result. A `dep-name` may list multiple alternatives
// separated by '|', in which case the first one that can be resolved wins.
// Fields that already hold a value are left untouched.
//
// Each provider is a struct (or pointer to struct) holding packages; see
// [Provide].
func Fill(target any, providers ...any) error {
	v := reflect.ValueOf(target)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return fmt.Errorf("build.Fill: nil target")
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return fmt.Errorf("build.Fill: target must be a struct or a pointer to a struct")
	}

	pkgType := reflect.TypeFor[Pkg]()
	t := v.Type()

fields:
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)

		depType := field.Tag.Get("dep-type")
		if depType == "" || depType == "source" {
			continue
		}
		if field.Type != pkgType {
			continue
		}

		names := field.Tag.Get("dep-name")
		if names == "" {
			continue
		}

		val := v.Field(i)
		if !val.CanSet() || !val.IsNil() {
			continue
		}

		for name := range strings.SplitSeq(names, "|") {
			name = strings.TrimSpace(name)
			for _, provider := range providers {
				if pkg, ok := Provide(provider, name); ok {
					val.Set(reflect.ValueOf(pkg))
					continue fields
				}
			}
		}

		return fmt.Errorf("build.Fill: cannot resolve dependency %q for field %s", names, field.Name)
	}

	return nil
}

// pkgOfField extracts a build.Pkg from a struct field.
func pkgOfField(fv reflect.Value) (Pkg, bool) {
	// Interface fields (such as build.Pkg) hold the package directly.
	if fv.Kind() == reflect.Interface {
		if fv.IsNil() {
			return nil, false
		}
		pkg, ok := reflect.TypeAssert[Pkg](fv)
		if !ok || isNilPkg(pkg) {
			return nil, false
		}
		return pkg, true
	}

	// Concrete fields (such as prebuilt.PrebuiltPkg) usually implement Pkg
	// through a pointer receiver, so take the address of the field.
	if fv.CanAddr() {
		if pkg, ok := reflect.TypeAssert[Pkg](fv.Addr()); ok {
			return pkg, true
		}
	}

	// Concrete fields implementing Pkg directly. Nil pointers are skipped so a
	// provider with optional, unset fields does not panic on Descriptor.
	if fv.CanInterface() {
		if pkg, ok := reflect.TypeAssert[Pkg](fv); ok && !isNilPkg(pkg) {
			return pkg, true
		}
	}

	return nil, false
}

func isNilPkg(pkg Pkg) bool {
	v := reflect.ValueOf(pkg)
	return v.Kind() == reflect.Pointer && v.IsNil()
}
