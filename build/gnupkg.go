package build

import (
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"iter"
	"slices"
)

type GNUPkg struct {
	name string

	buildTask gnuPkgBuildTask

	devPaths, relPaths []string
}

func NewGNUPkg(name string, host *HostBuilder, source Pkg) *GNUPkg {
	return &GNUPkg{
		name: name,

		buildTask: gnuPkgBuildTask{
			name:    name,
			source:  source,
			builder: host,
		},
	}
}

func (g *GNUPkg) AddHostDeps(deps ...Pkg) {
	g.buildTask.hostDeps = append(g.buildTask.hostDeps, deps...)
}

func (g *GNUPkg) AddDeps(deps ...Pkg) {
	g.buildTask.deps = append(g.buildTask.deps, deps...)
}

func (g *GNUPkg) AddExtraConfigArgs(args ...string) {
	g.buildTask.extraConfigArgs = append(g.buildTask.extraConfigArgs, args...)
}

func (g *GNUPkg) Name() string { return g.name }

func (g *GNUPkg) Path() string {
	h := sha3.New256()
	g.buildTask.Hash(h)
	hash := h.Sum(nil)
	return "out/" + g.buildTask.Name() + "-" + hex.EncodeToString(hash)[:6]
}

func (g *GNUPkg) Task() Task { return &g.buildTask }

func (g *GNUPkg) Hash(h hash.Hash) {
	binary.Write(h, binary.BigEndian, len(g.name))
	h.Write([]byte(g.name))

	g.buildTask.Hash(h)

	for _, path := range g.devPaths {
		binary.Write(h, binary.BigEndian, len(path))
		h.Write([]byte(path))
	}
	for _, path := range g.relPaths {
		binary.Write(h, binary.BigEndian, len(path))
		h.Write([]byte(path))
	}
}

func (g *GNUPkg) Deps() []Pkg           { return g.buildTask.deps }
func (g *GNUPkg) Dev() iter.Seq[string] { return slices.Values(g.devPaths) }
func (g *GNUPkg) Rel() iter.Seq[string] { return slices.Values(g.relPaths) }

type gnuPkgBuildTask struct {
	name     string
	hostDeps []Pkg
	deps     []Pkg
	source   Pkg

	extraConfigArgs []string
	builder         *HostBuilder
}

func (g *gnuPkgBuildTask) Name() string { return g.name }
func (g *gnuPkgBuildTask) Hash(h hash.Hash) {
	binary.Write(h, binary.BigEndian, len(g.name))
	h.Write([]byte(g.name))

	binary.Write(h, binary.BigEndian, len(g.hostDeps))
	for _, dep := range g.hostDeps {
		dep.Hash(h)
	}

	binary.Write(h, binary.BigEndian, len(g.deps))
	for _, dep := range g.deps {
		dep.Hash(h)
	}

	g.source.Hash(h)

	binary.Write(h, binary.BigEndian, len(g.extraConfigArgs))
	for _, arg := range g.extraConfigArgs {
		binary.Write(h, binary.BigEndian, len(arg))
		h.Write([]byte(arg))
	}

	g.builder.Hash(h)
}
func (g *gnuPkgBuildTask) HostDeps() []Pkg           { return g.hostDeps }
func (g *gnuPkgBuildTask) Deps() []Pkg               { return g.deps }
func (g *gnuPkgBuildTask) Source() Pkg               { return g.source }
func (g *gnuPkgBuildTask) HostBuilder() *HostBuilder { return g.builder }

func (g *gnuPkgBuildTask) Commands() [][]string {
	return [][]string{
		append([]string{"/source/configure", "--prefix=/usr", "--with-sysroot=/sysroot"}, g.extraConfigArgs...),
		{"make"},
		{"make", "install", "DESTDIR=/output"},
	}
}
