package build

import (
	"io/fs"
	"strings"
)

// Pkg is a package that the executor can build and that can appear in the
// dependency graph.
type Pkg interface {
	Name() string
	Version() string
	Category() PkgCategory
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

// PkgBase is a helper that implements Name, Version and Category for packages
// that store those values in fields.
type PkgBase struct {
	PkgName     string
	PkgVersion  string
	PkgCategory PkgCategory
}

func (p PkgBase) Name() string          { return p.PkgName }
func (p PkgBase) Version() string       { return p.PkgVersion }
func (p PkgBase) Category() PkgCategory { return p.PkgCategory }

// BuildContext is the recording interface passed to [Pkg.Evaluate].
//
// Evaluate runs while the executor records a build plan; no command is
// executed during Evaluate. All methods describe the dependencies, inputs,
// environment and commands of the build.
type BuildContext interface {
	// InstallBuild declares pkg as part of the build root (/).
	InstallBuild(pkg Pkg)
	// InstallSysroot declares pkg as part of the target sysroot (/sysroot).
	InstallSysroot(pkg Pkg)

	// Input declarations. target names the path inside the container: an
	// absolute target is used as-is, a relative one is resolved against
	// [BuildContext.WorkDir]. When target is already taken, a ".1", ".2", ...
	// suffix is appended to its last element. The returned path is usable with
	// [path/filepath.Join].
	InputPkg(pkg Pkg, target string) (string, error)
	InputString(content, target string) (string, error)
	InputBlob(data []byte, target string) (string, error)
	InputFile(path, target string) (string, error)
	InputFS(fsys fs.FS, target string) (string, error)

	// Writable input declarations. The input is writable during the build;
	// writes are visible to later Run calls and never modify the original
	// input.
	WritableInputPkg(pkg Pkg, target string) (string, error)
	WritableInputString(content, target string) (string, error)
	WritableInputBlob(data []byte, target string) (string, error)
	WritableInputFile(path, target string) (string, error)
	WritableInputFS(fsys fs.FS, target string) (string, error)

	// SetEnv sets an environment variable for the building process.
	// It affects all commands recorded later.
	SetEnv(name, value string)

	// Symlink creates a symlink within the container.
	Symlink(target, linkName string)

	// Output returns the path in the container the package should be installed
	// to. Example: ctx.Run("make-install", "make", "install", "DESTDIR="+ctx.Output())
	Output() string

	// WorkDir returns the working directory path when executing build commands.
	WorkDir() string

	// JobServer returns the path inside the container to access the FIFO of
	// the JobServer.
	JobServer() string

	// Run records a command to execute inside the container. desc is a short
	// human-readable description of the step (for example "configure", "make"
	// or "make-install") used as a hint for log file naming.
	Run(desc string, command ...string) error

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
