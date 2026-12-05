// Package bootstrap provide bundle defines for prebuilt packages
package bootstrap

import (
	"fmt"
	"iter"
	"os"
	"reflect"
	"regexp"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/source"
	"github.com/Tnze/TnzeOS/bundles/base"
	"github.com/Tnze/TnzeOS/pkgs/gnu/glibc"
	"github.com/Tnze/TnzeOS/pkgs/linux"
	"github.com/Tnze/TnzeOS/pkgs/prebuilt"
)

type Bundle struct {
	LibC build.Pkg `dep-type:"build" dep-name:"glibc|musl"`

	BinUtils  build.Pkg `dep-type:"build" dep-name:"binutils"`
	CoreUtils build.Pkg `dep-type:"build" dep-name:"coreutils"`
	DiffUtils build.Pkg `dep-type:"build" dep-name:"diffutils"`
	FindUtils build.Pkg `dep-type:"build" dep-name:"findutils"`
	UtilLinux build.Pkg `dep-type:"build" dep-name:"util-linux"`

	Bash build.Pkg `dep-type:"build" dep-name:"bash"`
	GAwk build.Pkg `dep-type:"build" dep-name:"gawk"`
	Grep build.Pkg `dep-type:"build" dep-name:"grep"`
	Sed  build.Pkg `dep-type:"build" dep-name:"sed"`

	Bison build.Pkg `dep-type:"build" dep-name:"bison"`

	Tar  build.Pkg `dep-type:"build" dep-name:"tar"`
	GZip build.Pkg `dep-type:"build" dep-name:"gzip"`
	LZip build.Pkg `dep-type:"build" dep-name:"lzip"`
	Zstd build.Pkg `dep-type:"build" dep-name:"zstd"`
	XZ   build.Pkg `dep-type:"build" dep-name:"xz"`

	Make   build.Pkg `dep-type:"build" dep-name:"make"`
	M4     build.Pkg `dep-type:"build" dep-name:"m4"`
	Python build.Pkg `dep-type:"build" dep-name:"python"`
}

// Provide implements [build.PkgProvider].
func (b *Bundle) Provide(name string) (build.Pkg, error) {
	for _, pkg := range reflect.ValueOf(b).Elem().Fields() {
		v, ok := reflect.TypeAssert[build.Pkg](pkg)
		if !ok {
			continue
		}

		if v.Descriptor().Name == name {
			return v, nil
		}
	}
	return nil, build.ErrPkgNotFound()
}

var _ build.PkgProvider = (*Bundle)(nil)

func FromSource(prebuilts *Bundle, source *source.SourceManager) (*Bundle, error) {
	linuxSource, err := source.Fetch("linux")
	if err != nil {
		return nil, fmt.Errorf("linux source not found: %w", err)
	}

	linuxHeaders, err := linux.FromSource(prebuilts, linuxSource)
	if err != nil {
		return nil, fmt.Errorf("failed to create linux-header pkg: %w", err)
	}

	base, err := base.FromSource(prebuilts, source)
	if err != nil {
		return nil, fmt.Errorf("failed to create base bundle from prebuilts: %w", err)
	}

	glibcPkg := glibc.FromSource(
		build.MultiProvider{prebuilts, build.SimpleProvider{base}},
		build.SimpleProvider{linuxHeaders},
		source,
	)
	return &Bundle{
		LibC: glibcPkg,
	}, nil
}

func FromPrebuilts(prebuiltsDir string) (*Bundle, error) {
	// Read all prebuit packages
	entries, err := os.ReadDir(prebuiltsDir)
	if err != nil {
		return nil, fmt.Errorf("cannot read prebuilts dir: %w", err)
	}

	type pkg struct {
		name    string
		version string
		hash    string
	}
	prebuilts := make([]pkg, 0, len(entries))

	// directory names in prebuilts follow this format:
	// <name>-<version>-<sha3-256>
	r := regexp.MustCompile(`^(?P<name>[A-Za-z0-9_-]+)-(?P<version>\d+(?:\.\d+)*)-(?P<hash>[0-9A-Za-z]{64})$`)
	nameId := r.SubexpIndex("name")
	versionId := r.SubexpIndex("version")
	hashId := r.SubexpIndex("hash")
	for _, entry := range entries {
		entryName := entry.Name()
		submatches := r.FindStringSubmatch(entryName)
		if submatches == nil {
			continue
		}

		prebuilts = append(prebuilts, pkg{
			name:    submatches[nameId],
			version: submatches[versionId],
			hash:    submatches[hashId],
		})
	}

	// Fill bundle with prebuilt package
	var bundle Bundle
	v := reflect.ValueOf(&bundle).Elem()
FillPkgs:
	for field, pkg := range v.Fields() {
		if !reflect.TypeFor[prebuilt.PrebuiltPkg]().AssignableTo(field.Type) {
			continue
		}
		name, ok := field.Tag.Lookup("dep-name")
		if !ok {
			continue
		}

		r, err := regexp.Compile(`\A(?:` + name + `)\z`)
		if err != nil {
			return nil, fmt.Errorf("invalid dep-name cannot run as regexp: %w", err)
		}

		for _, v := range prebuilts {
			if r.MatchString(v.name) {
				pkg.Set(reflect.ValueOf(prebuilt.PrebuiltPkg{
					Name:    v.name,
					Version: v.version,
					// This bundle must use as a whole,
					// so there is no package wide depends
					RuntimeDeps: nil,
				}))
				continue FillPkgs
			}
		}
		return nil, fmt.Errorf("package %s not found", name)
	}

	return &bundle, nil
}

func (b *Bundle) All() iter.Seq[build.Pkg] {
	return func(yield func(build.Pkg) bool) {
		for _, pkg := range reflect.ValueOf(b).Elem().Fields() {
			pkg, ok := reflect.TypeAssert[build.Pkg](pkg)
			if !ok {
				continue
			}
			if !yield(pkg) {
				break
			}
		}
	}
}
