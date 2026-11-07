package build

import (
	"encoding/binary"
	"hash"
	"iter"
	"slices"
)

type PrebuiltPkg struct {
	name string
	deps []Pkg

	path     string
	devPaths []string
	relPaths []string
}

func NewPrebuiltPkg(name, path string) *PrebuiltPkg {
	return &PrebuiltPkg{
		name: name,
		path: path,
	}
}

func (p *PrebuiltPkg) AddDeps(deps ...Pkg) {
	p.deps = append(p.deps, deps...)
}

func (p *PrebuiltPkg) WithDevPaths(path ...string) {
	p.devPaths = append(p.devPaths, path...)
}

func (p *PrebuiltPkg) WithRelPaths(path ...string) {
	p.relPaths = append(p.relPaths, path...)
}

func (p *PrebuiltPkg) Name() string { return p.name }
func (p *PrebuiltPkg) Path() string { return p.path }
func (p *PrebuiltPkg) Task() Task   { return nil }

func (p *PrebuiltPkg) Hash(h hash.Hash) {
	binary.Write(h, binary.BigEndian, len(p.name))
	h.Write([]byte(p.name))

	binary.Write(h, binary.BigEndian, len(p.deps))
	for _, dep := range p.deps {
		dep.Hash(h)
	}
}

func (p *PrebuiltPkg) Deps() []Pkg           { return p.deps }
func (p *PrebuiltPkg) Dev() iter.Seq[string] { return slices.Values(p.devPaths) }
func (p *PrebuiltPkg) Rel() iter.Seq[string] { return slices.Values(p.relPaths) }
