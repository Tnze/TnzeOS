// Package desc provides structs used for describing how a package
// is being built.
//
// When building a package, we are interested at the source code we built form,
// the toolchain we used, the libraries we depends on, the command line to trigger
// the building process and what the artifacts looks like.
//
// In general, the source code, environment and the command line are the inputs.
// And the artifacts are outputs. To describe a building task, we specific the input
// and output shape by Go interface. Connecting the outputs from the subtasks to the
// inputs of their parents. The type system ensure we didn't combine them wrong.
package desc

import (
	"encoding/binary"
	"encoding/hex"
	"hash"
	"maps"
	"slices"
)

// Task is the basic block of the building graph
type Task struct {
	// Name is an identifier for debugging, also used as output path prefix
	Name         string
	Dependencies []*Task
	EnvVars      map[string]string
	Command      []string
	RootDir      []RootDirEntry
}

func (t *Task) Hash(h hash.Hash) {
	// Name
	nameBytes := []byte(t.Name)
	binary.Write(h, binary.BigEndian, len(nameBytes))
	h.Write(nameBytes)

	// Deps
	for _, dep := range t.Dependencies {
		dep.Hash(h)
	}

	// EnvVars
	keys := slices.Collect(maps.Keys(t.EnvVars))
	slices.Sort(keys)

	binary.Write(h, binary.BigEndian, len(keys))
	for _, key := range keys {
		keyBytes := []byte(key)
		binary.Write(h, binary.BigEndian, len(keyBytes))
		h.Write(keyBytes)

		value := []byte(t.EnvVars[key])
		binary.Write(h, binary.BigEndian, len(value))
		h.Write([]byte(value))
	}

	// Command
	for _, cmdline := range t.Command {
		arg := []byte(cmdline)
		binary.Write(h, binary.BigEndian, len(arg))
		h.Write(arg)
	}

	// RootDir
	binary.Write(h, binary.BigEndian, len(t.RootDir))
	for _, entry := range t.RootDir {
		binary.Write(h, binary.BigEndian, entry.Type)

		mountingPointBytes := []byte(entry.Dst)
		binary.Write(h, binary.BigEndian, len(mountingPointBytes))
		h.Write(mountingPointBytes)

		sourceBytes := []byte(entry.Src)
		binary.Write(h, binary.BigEndian, len(sourceBytes))
		h.Write(sourceBytes)
	}
}

type RootDirEntry struct {
	Type RootDirEntryType // RO/TMP/SYM_LINK/OVERLAY/OUT
	Dst  string
	Src  string
}

type RootDirEntryType int

const (
	RootDirEntryRO RootDirEntryType = iota
	RootDirEntryTmp
	RootDirEntrySymLink
	RootDirEntryOverlay
	RootDirEntryTmpOverlay
	RootDirEntryOut
)

type TaskHash [32]byte

func (t *TaskHash) String() string {
	return hex.EncodeToString(t[:])
}

func (t *TaskHash) ShortString() string {
	return hex.EncodeToString(t[:4])
}
