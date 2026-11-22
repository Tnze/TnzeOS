package build

import (
	"reflect"
)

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
		if field.Type != reflect.TypeFor[Pkg]() {
			continue
		}
		val := value.Interface().(Pkg)
		if typ, ok := field.Tag.Lookup("dep-type"); ok {
			switch typ {
			case "source":
				if desc.Source != nil {
					panic("only support single source")
				}
				desc.Source = val
			case "build":
				desc.BuildDeps = append(desc.BuildDeps, val)
			case "runtime":
				desc.RuntimeDeps = append(desc.RuntimeDeps, val)
			}
		}
	}

	return &desc
}
