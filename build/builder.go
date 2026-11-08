package build

import (
	"crypto/sha3"
	"encoding/binary"
	"hash"
	"iter"
	"log/slog"
	"os"

	"github.com/Tnze/TnzeOS/build/ds"
)

type HostBuilder struct {
	pkgs     *ds.BTreeMap[string, Pkg]
	symlinks *ds.BTreeMap[string, string]
}

func NewHostBuilder() *HostBuilder {
	return &HostBuilder{
		pkgs:     ds.NewBTreeMap[string, Pkg](),
		symlinks: ds.NewBTreeMap[string, string](),
	}
}

func (h *HostBuilder) AddHostPkgs(pkgs ...Pkg) {
	hash := sha3.New256()
	for _, pkg := range pkgs {
		for _, dep := range pkg.Deps() {
			h.AddHostPkgs(dep)
		}

		pkgName := pkg.Name()
		if prv, ok := h.pkgs.Get(pkgName); ok {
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
			h.pkgs.Put(pkgName, pkg)
		}
	}
}

func (h *HostBuilder) AddSymlink(path, dst string) {
	h.symlinks.Put(path, dst)
}

func (h *HostBuilder) Hash(hash hash.Hash) {
	binary.Write(hash, binary.BigEndian, h.pkgs.Len())
	for _, pkg := range h.pkgs.AscendAll() {
		pkg.Hash(hash)
	}

	binary.Write(hash, binary.BigEndian, h.symlinks.Len())
	for path, dst := range h.symlinks.AscendAll() {
		binary.Write(hash, binary.BigEndian, len(path))
		hash.Write([]byte(path))
		binary.Write(hash, binary.BigEndian, len(dst))
		hash.Write([]byte(dst))
	}
}

func (h *HostBuilder) Pkgs() iter.Seq[Pkg] {
	return h.pkgs.AscendValues()
}

func (h *HostBuilder) Symlinks() iter.Seq2[string, string] {
	return h.symlinks.AscendAll()
}
