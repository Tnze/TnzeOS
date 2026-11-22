package python

import (
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"iter"

	"github.com/Tnze/TnzeOS/build"
)

// https://www.python.org/ftp/python/3.15.2/Python-3.15.2.tar.xz

type Options struct {
	Host             *build.HostBuilder
	HostCC, HostMake build.Pkg

	LibC       build.Pkg
	LibM, ZLib build.Pkg
	LibExpet   build.Pkg
}

func NewPythonPkg(name string, options Options, source build.Pkg) build.Pkg {
	return &PythonPkg{
		name: name,
		buildTask: pythonBuildTask{
			name: name,
			host: options.Host,
			hostDeps: []build.Pkg{
				options.HostCC, options.HostMake,
				options.LibC, options.LibM, options.ZLib, options.LibExpet,
			},
			deps: []build.Pkg{
				options.LibC, options.LibM, options.ZLib, options.LibExpet,
			},
		},
	}
}

type PythonPkg struct {
	name      string
	options   Options
	buildTask pythonBuildTask
}

func (p *PythonPkg) Name() string { return p.name }

func (p *PythonPkg) Path() string {
	h := sha3.New256()
	p.Hash(h)
	hash := h.Sum(nil)
	return "out/" + p.name + "-" + hex.EncodeToString(hash)
}

func (p *PythonPkg) Hash(h hash.Hash) {
	binary.Write(h, binary.BigEndian, len(p.name))
	h.Write([]byte(p.name))
	p.buildTask.Hash(h)
}

func (p *PythonPkg) Deps() []build.Pkg {
	return []build.Pkg{
		p.options.LibC,
		p.options.LibM,
		p.options.ZLib,
		p.options.LibExpet,
	}
}

func (p *PythonPkg) Dev() iter.Seq[string] { return func(func(string) bool) { /* TODO */ } }
func (p *PythonPkg) Rel() iter.Seq[string] { return func(func(string) bool) { /* TODO */ } }

func (p *PythonPkg) Task() build.BuildTask { return &p.buildTask }

type pythonBuildTask struct {
	name string
	host *build.HostBuilder

	hostDeps, deps []build.Pkg
	source         build.Pkg
}

func (p *pythonBuildTask) Name() string { return p.name }

func (p *pythonBuildTask) Hash(h hash.Hash) {
	binary.Write(h, binary.BigEndian, len(p.name))
	h.Write([]byte(p.name))

	binary.Write(h, binary.BigEndian, len(p.hostDeps))
	for _, deps := range p.hostDeps {
		deps.Hash(h)
	}

	binary.Write(h, binary.BigEndian, len(p.deps))
	for _, deps := range p.deps {
		deps.Hash(h)
	}

	panic("TODO")
}

func (p *pythonBuildTask) HostDeps() []build.Pkg { return p.hostDeps }
func (p *pythonBuildTask) Deps() []build.Pkg     { return p.deps }
func (p *pythonBuildTask) ExtraDeps() iter.Seq2[string, []build.Pkg] {
	return func(func(string, []build.Pkg) bool) {}
}
func (p *pythonBuildTask) Source() build.Pkg               { return p.source }
func (p *pythonBuildTask) HostBuilder() *build.HostBuilder { return p.host }

func (p *pythonBuildTask) Commands() [][]string {
	var cmds [][]string
	cmds = append(cmds, []string{"/src/configure", "--help"})
	cmds = append(cmds, []string{"/src/configure", "--prefix=/usr"})
	cmds = append(cmds, []string{"make"})
	cmds = append(cmds, []string{"make", "test"})
	cmds = append(cmds, []string{"make", "install"})
	return cmds
}
