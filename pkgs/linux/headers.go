package linux

import (
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"iter"

	"github.com/Tnze/TnzeOS/build"
)

func NewLinuxHeaderPkg(
	host *build.HostBuilder,
	arch string,
	source build.Pkg,
	hostCC, hostMake, hostRsync build.Pkg,
) build.Pkg {
	return &headerPkg{
		host:     host,
		arch:     arch,
		source:   source,
		hostDeps: []build.Pkg{hostCC, hostMake, hostRsync},
	}
}

type headerPkg struct {
	host     *build.HostBuilder
	arch     string
	source   build.Pkg
	hostDeps []build.Pkg
}

func (h *headerPkg) Name() string { return "linux-headers" }

func (h *headerPkg) Path() string {
	hash := sha3.New256()
	h.Hash(hash)
	return "out/" + h.Name() + "-" + hex.EncodeToString(hash.Sum(nil))
}

func (h *headerPkg) Hash(hash hash.Hash) {
	binary.Write(hash, binary.BigEndian, len(h.arch))
	hash.Write([]byte(h.arch))
	h.source.Hash(hash)

	binary.Write(hash, binary.BigEndian, len(h.hostDeps))
	for _, dep := range h.hostDeps {
		dep.Hash(hash)
	}
}

func (h *headerPkg) Deps() []build.Pkg { return []build.Pkg{h.source} }
func (h *headerPkg) ExtraDeps() iter.Seq2[string, []build.Pkg] {
	return func(func(string, []build.Pkg) bool) {}
}
func (h *headerPkg) Dev() iter.Seq[string] { return func(func(string) bool) {} }
func (h *headerPkg) Rel() iter.Seq[string] { return func(func(string) bool) {} }
func (h *headerPkg) Task() build.BuildTask      { return h }

func (h *headerPkg) HostBuilder() *build.HostBuilder { return h.host }
func (h *headerPkg) HostDeps() []build.Pkg           { return h.hostDeps }
func (h *headerPkg) Source() build.Pkg               { return h.source }

func (h *headerPkg) Commands() [][]string {
	return [][]string{
		{
			"make",
			"-C", "/source",
			"ARCH=" + h.arch,
			"O=/build",
			"INSTALL_HDR_PATH=/output/usr",
			"headers_install",
		},
	}
}
