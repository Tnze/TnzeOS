package build

import (
	"reflect"
)

// Descriptor builds the default [PkgDesc] for a package by reflecting over
// its fields. The descriptor carries the package name, version, category and
// dependencies. Packages whose output depends on build configuration set
// [PkgDesc.Config] after calling this function.
func Descriptor(name, version string, cate PkgCategory, v any) *PkgDesc {
	val := reflect.ValueOf(v)
	if val.Kind() == reflect.Pointer && !val.IsNil() {
		val = val.Elem()
	}

	if val.Kind() != reflect.Struct {
		panic("expect struct or pointer to struct")
	}

	var desc PkgDesc
	desc.Name = name
	desc.Version = version
	desc.Category = cate

	for field, value := range val.Fields() {
		if (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) && value.IsNil() {
			continue
		}
		pkg, ok := reflect.TypeAssert[Pkg](value)
		if !ok {
			continue
		}
		tag, ok := field.Tag.Lookup("dep-type")
		if !ok {
			continue
		}

		deps := parseDepType(tag)
		if deps.has(depOptional) && pkg == nil {
			continue
		}

		if deps.has(depInput) {
			desc.InputDeps = append(desc.InputDeps, pkg)
			continue
		}
		if deps.has(depBuild) {
			desc.BuildDeps = append(desc.BuildDeps, pkg)
		}
		if deps.has(depRuntime) {
			desc.RuntimeDeps = append(desc.RuntimeDeps, pkg)
		} else if deps.has(depSysroot) {
			desc.SysrootDeps = append(desc.SysrootDeps, pkg)
		}
	}

	return &desc
}
