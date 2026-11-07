package build

import (
	"encoding/binary"
	"hash"
	"iter"
)

type PreloadSourcePkg struct {
	name string
	path string
}

func NewPreloadSourcePkg(name, path string) *PreloadSourcePkg {
	return &PreloadSourcePkg{
		name: name,
		path: path,
	}
}

func (p *PreloadSourcePkg) Name() string { return p.name }
func (p *PreloadSourcePkg) Task() Task   { return nil }
func (p *PreloadSourcePkg) Path() string { return p.path }

func (p *PreloadSourcePkg) Hash(h hash.Hash) {
	binary.Write(h, binary.BigEndian, len(p.name))
	h.Write([]byte(p.name))
	binary.Write(h, binary.BigEndian, len(p.path))
	h.Write([]byte(p.path))
}

func (p *PreloadSourcePkg) Deps() []Pkg           { return nil }
func (p *PreloadSourcePkg) Dev() iter.Seq[string] { return func(func(string) bool) {} }
func (p *PreloadSourcePkg) Rel() iter.Seq[string] { return func(func(string) bool) {} }
