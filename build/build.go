package build

import (
	"context"
	"crypto/sha3"
	"encoding/binary"
	"fmt"
	"hash"
	"iter"
	"path/filepath"
	"strings"
)

// Pkg is a package that the executor can build and that can appear in the
// dependency graph. The executor schedules Pkgs and mounts their dependencies
// according to the dep-type tags.
type Pkg interface {
	Descriptor() *PkgDesc
	Evaluate(ctx BuildContext) error
}

type BinUtilsPkg interface {
	Pkg
	Target() string
	// ToolPrefix returns the prefix of the binutils tools as they are
	// installed. It is the target triplet plus "-" for a cross toolchain and
	// empty for a native one.
	ToolPrefix() string
}

type PythonPkg interface {
	Pkg
	Python() string
}

// FullName returns the on-disk name of pkg's output, e.g.
// "bash-5.3-<hash>" for a source package and "bash-5.3" for a prebuilt one.
// It is derived entirely from the package descriptor.
func FullName(pkg Pkg) string {
	return FullNameDesc(pkg.Descriptor())
}

// FullNameDesc returns the on-disk name encoded in desc. The executor uses it
// for every output and dependency directory name, so the derivation cannot
// drift between call sites.
//
// Prebuilt packages are identified by name and version only: their directories
// are produced by external tooling whose hash does not match the package
// descriptor hash, so appending one would only cause mismatches.
func FullNameDesc(desc *PkgDesc) string {
	if desc.Category == CategoryPrebuilt {
		return desc.Name + "-" + desc.Version
	}
	h := sha3.New256()
	desc.Hash(h)
	return fmt.Sprintf("%s-%s-%02x", desc.Name, desc.Version, h.Sum(nil))
}

type BuildContext interface {
	context.Context

	// SetEnv sets environment variable for the building process.
	// This effects all commands executed later by [BuildContext.Run] method.
	SetEnv(name, value string)

	// Symlink create symlink within the container.
	Symlink(target, linkName string)

	// Input makes files or directories accessible inside the building
	// container. path is the file or directory on the host.
	//
	// target names the input inside the container: an absolute target is
	// mounted at that absolute path, a relative one is resolved against the
	// [BuildContext.WorkDir] directory.
	//
	// This method returns the path to access the file or directory in the
	// container. The path is usable with [path/filepath.Join].
	//
	// When target is already taken by another input, a ".1", ".2", ... suffix
	// is appended to its last element until the path is free, so multiple
	// inputs never overwrite each other.
	Input(path, target string) (string, error)

	// WritableInput is like [BuildContext.Input], but the input is mounted
	// through an overlayfs so the build can write into it. Writes go to a
	// per-package upper directory kept under the working directory on the
	// host; the input itself is never modified.
	WritableInput(path, target string) (string, error)

	// Output returns the path in the container the package
	// should installed to.
	//
	// Example: ctx.Run("make", "install", "DESTDIR="+ctx.Output())
	Output() string

	// WorkDir returns the working directory path when executing building commands
	WorkDir() string

	// JobServer returns path inside the container to access
	// the fifo of the JobServer. Or return empty string if the
	// executor implement doesn't support the jobserver protocol.
	JobServer() string

	// Run executes commands inside the container.
	Run(command ...string) error

	// SetRootWritable keeps the container root (/) writable for all later Run
	// calls; by default it is remounted read-only after the child mounts.
	SetRootWritable() error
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
	depBuild depType = 1 << iota
	depRuntime
	depSysroot
	depInput
	depOptional
)

func (t depType) has(other depType) bool { return t&other != 0 }

func parseDepType(tag string) (deps depType) {
	for typ := range strings.SplitSeq(tag, ",") {
		switch strings.TrimSpace(typ) {
		case "build":
			deps |= depBuild
		case "runtime":
			deps |= depRuntime
		case "sysroot":
			deps |= depSysroot
		case "input":
			deps |= depInput
		case "optional":
			deps |= depOptional
		}
	}
	return
}

type PkgDesc struct {
	Name     string
	Version  string
	Category PkgCategory

	// ExtraConfig captures build configuration that affects the output but is
	// not part of the dependency graph, such as configure flags, the target
	// triplet or the kernel arch. [Descriptor] fills it automatically by
	// reflecting the package's basic-typed fields; packages that build their
	// configuration from package-level constants can write to it manually with
	// [HashString]. It contributes to [PkgDesc.Hash], so packages with
	// different ExtraConfig are different packages.
	ExtraConfig hash.Hash

	BuildDeps   []Pkg
	RuntimeDeps []Pkg
	// SysrootDeps are target packages that are only needed in /sysroot while
	// this package is built, such as kernel headers. Packages that are also
	// needed at runtime should use "runtime" instead: runtime deps are mounted
	// in the sysroot as well, and they are what a rootfs packager installs.
	SysrootDeps []Pkg
	// InputDeps are built before this package runs but are not mounted
	// automatically. The package can expose their outputs explicitly with
	// [BuildContext.Input]. Inputs whose descriptor has category
	// [CategorySourceCode] are mounted at /source for the build.
	InputDeps []Pkg
}

func (p *PkgDesc) Dependencies() iter.Seq[Pkg] {
	return func(yield func(pkg Pkg) bool) {
		for _, pkg := range p.InputDeps {
			if !yield(pkg) {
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

// OutputPath returns the on-disk path of pkg's output relative to the
// executor's target directory, e.g. "src/gcc-16.2.0-<hash>". Packages use it
// to expose their inputs through [BuildContext.Input].
func OutputPath(pkg Pkg) string {
	desc := pkg.Descriptor()
	return filepath.Join(desc.Category.Name(), FullName(pkg))
}

// Hash writes the full package identity. Every field that affects the output
// must be part of the descriptor, so two packages with the same hash are
// interchangeable.
func (p *PkgDesc) Hash(h hash.Hash) {
	HashString(h, p.Name)
	HashString(h, p.Version)
	binary.Write(h, binary.BigEndian, p.Category)
	if p.ExtraConfig != nil {
		h.Write(p.ExtraConfig.Sum(nil))
	}
	for dep := range p.Dependencies() {
		if dep == nil {
			panic("package " + p.Name + " has nil dependency")
		}
		dep.Descriptor().Hash(h)
	}
}

// HashString writes str into h with a length prefix, using the same encoding
// as the values [Descriptor] reflects into [PkgDesc.ExtraConfig]. Packages use
// it to add configuration that is not a struct field, such as package-level
// configure flags.
func HashString(h hash.Hash, str string) {
	binary.Write(h, binary.BigEndian, len(str))
	h.Write([]byte(str))
}
