package build

import (
	"hash"
	"iter"
)

type Pkg interface {
	// Name is an human readable identifier for package.
	//
	// Typically in the format <name>-<version>.
	Name() string
	Path() string
	Task() Task

	// Hash encodes all configurable options for the package to the hash.
	Hash(hash.Hash)

	// Deps returns runtime dependencies of this package.
	Deps() []Pkg

	// Dev returns package files for development,
	// include header-files, static libraries, etc.
	Dev() iter.Seq[string]

	// Rel returns package files for runtime requirements,
	// include executables, dynamic libraries, configurations, etc.
	Rel() iter.Seq[string]
}
