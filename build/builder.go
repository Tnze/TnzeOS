package build

import (
	"crypto/sha3"
	"encoding/binary"
	"hash"
	"iter"
	"log/slog"
	"maps"
	"os"
	"slices"
)

type HostBuilder struct {
	pkgs     map[string]Pkg
	symlinks map[string]string
}

func NewHostBuilder() *HostBuilder {
	return &HostBuilder{
		pkgs:     make(map[string]Pkg),
		symlinks: make(map[string]string),
	}
}

func (h *HostBuilder) AddHostPkgs(pkgs ...Pkg) {
	hash := sha3.New256()
	for _, pkg := range pkgs {
		for _, dep := range pkg.Deps() {
			h.AddHostPkgs(dep)
		}

		pkgName := pkg.Name()
		if prv, ok := h.pkgs[pkgName]; ok {
			hash.Reset()
			prv.Hash(hash)
			h1 := [32]byte(hash.Sum(nil))

			hash.Reset()
			pkg.Hash(hash)
			h2 := [32]byte(hash.Sum(nil))

			if h1 != h2 {
				slog.Error(
					"Duplicate package with different hash",
					"name", pkgName, "prv", prv, "new", pkg,
				)
				os.Exit(1)
			}
		} else {
			h.pkgs[pkgName] = pkg
		}
	}
}

func (h *HostBuilder) AddSymlink(path, dst string) {
	h.symlinks[path] = dst
}

func (h *HostBuilder) Hash(hash hash.Hash) {
	binary.Write(hash, binary.BigEndian, len(h.pkgs))
	for _, name := range slices.Sorted(maps.Keys(h.pkgs)) {
		h.pkgs[name].Hash(hash)
	}

	binary.Write(hash, binary.BigEndian, len(h.symlinks))
	for _, name := range slices.Sorted(maps.Keys(h.symlinks)) {
		hash.Write([]byte(name))
		hash.Write([]byte(h.symlinks[name]))
	}
}

func (h *HostBuilder) Pkgs() iter.Seq[Pkg] {
	return maps.Values(h.pkgs)
}

func (h *HostBuilder) Symlinks() iter.Seq2[string, string] {
	return maps.All(h.symlinks)
}
