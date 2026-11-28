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

// depType is a bitmask of dependency roles, as declared by a `dep-type` tag.
// A field may have several roles at once, e.g. `dep-type:"sysroot,runtime"`.
type depType uint8

const (
	depSource depType = 1 << iota
	depBuild
	depRuntime
	depSysroot
)

func (t depType) has(other depType) bool { return t&other != 0 }

type PkgDesc struct {
	Name     string
	Version  string
	Category PkgCategory

	// Config distinguishes packages with the same name and version but a
	// different build configuration, such as the target triplet or the kernel
	// arch. It contributes to Hash, so packages with different Config are
	// different packages. It is empty when the output does not depend on such
	// settings.
	Config string

	Source      Pkg
	BuildDeps   []Pkg
	RuntimeDeps []Pkg
	// SysrootDeps are target packages that are only needed in /sysroot while
	// this package is built, such as kernel headers. Packages that are also
	// needed at runtime should use "runtime" instead: runtime deps are mounted
	// in the sysroot as well, and they are what a rootfs packager installs.
	SysrootDeps []Pkg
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
		for _, pkg := range p.SysrootDeps {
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

// Hash writes the full package identity. Every field that affects the output
// must be part of the descriptor, so two packages with the same hash are
// interchangeable.
func (p *PkgDesc) Hash(h hash.Hash) {
	hashString(h, p.Name)
	hashString(h, p.Version)
	binary.Write(h, binary.BigEndian, p.Category)
	if p.Config != "" {
		hashString(h, p.Config)
	}
	for dep := range p.Dependencies() {
		dep.Descriptor().Hash(h)
	}
}

func hashString(h hash.Hash, str string) {
	binary.Write(h, binary.BigEndian, len(str))
	h.Write([]byte(str))
}
