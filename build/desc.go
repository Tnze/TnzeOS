package build

import (
	"crypto/sha3"
	"encoding/binary"
	"fmt"
	"hash"
	"reflect"
)

// Kind tags prefix the reflected values written into [PkgDesc.ExtraConfig] so
// that values of different types, or values at different positions, cannot
// collide.
const (
	kindString byte = iota + 1
	kindInt
	kindUint
	kindFloat
	kindBool
	kindSlice
	kindStruct
)

// Descriptor builds the default [PkgDesc] for a package by reflecting over
// its fields. The descriptor carries the package name, version, category and
// dependencies.
//
// Fields tagged with "dep-type" become dependencies. Every other field that
// holds build configuration — strings, numbers, bools, and slices, arrays or
// structs of those — is hashed into [PkgDesc.ExtraConfig] automatically, so
// changing such a field rebuilds the package. Packages whose configuration
// comes from package-level constants instead of fields can write to
// [PkgDesc.ExtraConfig] manually with [HashString].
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
	desc.ExtraConfig = sha3.New256()

	for field, value := range val.Fields() {
		if (value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer) && value.IsNil() {
			continue
		}

		tag, ok := field.Tag.Lookup("dep-type")
		if !ok {
			if v, skip := field.Tag.Lookup("hash"); skip && v == "-" {
				continue
			}
			hashConfigValue(desc.ExtraConfig, value)
			continue
		}

		pkg, ok := reflect.TypeAssert[Pkg](value)
		if !ok {
			continue
		}

		deps := parseDepType(tag)
		if deps.has(depOptional) {
			if pkg == nil {
				continue
			}
			if toolchain, ok := pkg.(Toolchain); ok && toolchain.ToolchainBundle == nil {
				continue
			}
		}

		if tc, isTC := pkg.(Toolchain); isTC && tc.ToolchainBundle == nil {
			panic(fmt.Sprintf("package %s: toolchain dependency %s not selected", name, field.Name))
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

// hashConfigValue writes a configuration value into h. The encoding includes a
// kind tag and length prefixes so that different values and types cannot
// collide. Values that do not affect the output in a reflectable way (maps,
// funcs, pointers, interfaces) are skipped.
func hashConfigValue(h hash.Hash, v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		h.Write([]byte{kindString})
		HashString(h, v.String())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		h.Write([]byte{kindInt})
		binary.Write(h, binary.BigEndian, v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		h.Write([]byte{kindUint})
		binary.Write(h, binary.BigEndian, v.Uint())
	case reflect.Float32, reflect.Float64:
		h.Write([]byte{kindFloat})
		binary.Write(h, binary.BigEndian, v.Float())
	case reflect.Bool:
		h.Write([]byte{kindBool})
		binary.Write(h, binary.BigEndian, v.Bool())
	case reflect.Slice, reflect.Array:
		h.Write([]byte{kindSlice})
		binary.Write(h, binary.BigEndian, v.Len())
		for i := range v.Len() {
			hashConfigValue(h, v.Index(i))
		}
	case reflect.Struct:
		h.Write([]byte{kindStruct})
		t := v.Type()
		for i := range v.NumField() {
			if !t.Field(i).IsExported() {
				continue
			}
			hashConfigValue(h, v.Field(i))
		}
	}
}
