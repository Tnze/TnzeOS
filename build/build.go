package build

import (
	"context"
	"encoding/binary"
	"hash"
	"iter"
)

type Pkg interface {
	Descriptor() *PkgDesc
	Evaluate(ctx BuildContext) error
}

type BuildContext interface {
	context.Context

	// SetEnv sets environment variable for the building process.
	// This effects all commands executed later by [BuildContext.Run] method.
	SetEnv(name, value string)

	// Symlink create symlink within the container.
	Symlink(target, linkName string)

	// Input makes files or directories accessible
	// inside the building container.
	//
	// This method returns the path to access the file or directory
	// in the container.
	//
	// Multiple calls of [BuildContext.Input] on same path returns different paths
	// in the container.
	Input(path string) (string, error)

	// Source returns the path in the container to the source code of this package.
	// If this package has no source, return empty string.
	Source() string

	// Output returns the path in the container the package
	// should installed to.
	//
	// Example: ctx.Run("make", "install", "DESTDIR="+ctx.Output())
	Output() string

	// JobServer returns path inside the container to access
	// the fifo of the JobServer. Or return empty string if the
	// executor implement doesn't support the jobserver protocol.
	JobServer() string

	// Run executes commands inside the container.
	Run(command ...string) error
}

type PkgCategory int

const (
	CategoryDefault PkgCategory = iota
	CategorySourceCode
	CategoryPrebuilt
)

func (p PkgCategory) Name() string {
	switch p {
	case CategorySourceCode:
		return "src"
	case CategoryPrebuilt:
		return "prebuilts"
	default:
		return "out"
	}
}

type PkgDesc struct {
	Name     string
	Version  string
	Category PkgCategory

	Source      Pkg
	BuildDeps   []Pkg
	RuntimeDeps []Pkg
}

func (p *PkgDesc) Dependencies() iter.Seq[Pkg] {
	return func(yield func(pkg Pkg) bool) {
		if p.Source != nil {
			if !yield(p.Source) {
				return
			}
		}
		for _, pkg := range p.BuildDeps {
			if !yield(pkg) {
				return
			}
		}
		for _, pkg := range p.RuntimeDeps {
			if !yield(pkg) {
				return
			}
		}
	}
}

func (p *PkgDesc) Hash(h hash.Hash) {
	hashString(h, p.Name)
	hashString(h, p.Version)
	binary.Write(h, binary.BigEndian, p.Category)
	for dep := range p.Dependencies() {
		dep.Descriptor().Hash(h)
	}
}

func hashString(h hash.Hash, str string) {
	binary.Write(h, binary.BigEndian, len(str))
	h.Write([]byte(str))
}
