package exec

import (
	"crypto/sha3"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Tnze/TnzeOS/build"
)

const (
	containerOutput    = "/output"
	containerWorkDir   = "/build"
	containerSysroot   = "/sysroot"
	containerJobServer = "/tmp/jobserver"

	planFormatVersion = 1
	identityVersion   = 1
)

var ErrUnsupportedInputPath = errors.New("UnsupportedInputPath")

type depRole uint8

const (
	depBuild depRole = iota + 1
	depSysroot
	depInput
)

type declaredDep struct {
	role depRole
	pkg  build.Pkg
}

// plan is the recorded build description of one package. After resolution all
// package references in steps are replaced by concrete value data.
type plan struct {
	steps []step
	deps  []declaredDep
}

type step interface {
	hash(h hash.Hash)
}

type setEnvStep struct {
	name, value string
}

func (s setEnvStep) hash(h hash.Hash) {
	writeByte(h, 1)
	writeString(h, s.name)
	writeString(h, s.value)
}

type symlinkStep struct {
	target, link string
}

func (s symlinkStep) hash(h hash.Hash) {
	writeByte(h, 2)
	writeString(h, s.target)
	writeString(h, s.link)
}

type inputStep struct {
	source   inputSource
	target   string
	writable bool
}

func (s inputStep) hash(h hash.Hash) {
	writeByte(h, 3)
	writeBool(h, s.writable)
	writeString(h, s.target)
	s.source.hash(h)
}

type runStep struct {
	desc    string
	workDir string
	argv    []string
}

func (s runStep) hash(h hash.Hash) {
	writeByte(h, 4)
	writeLen(h, uint64(len(s.argv)))
	for _, arg := range s.argv {
		writeString(h, arg)
	}
	if s.workDir != "" {
		writeString(h, s.workDir)
	}
}

type setRootWritableStep struct{}

func (s setRootWritableStep) hash(h hash.Hash) {
	writeByte(h, 5)
}

type inputSource interface {
	hash(h hash.Hash)
}

// pendingPkgSource is only present while recording; resolution replaces it
// with pkgOutputSource.
type pendingPkgSource struct {
	pkg build.Pkg
}

func (pendingPkgSource) hash(h hash.Hash) {
	panic("exec: unresolved package input in plan")
}

type pkgOutputSource struct {
	path   string // relative to targetDir, slash-separated
	digest [32]byte
}

func (s pkgOutputSource) hash(h hash.Hash) {
	writeByte(h, 1)
	writeString(h, s.path)
	h.Write(s.digest[:])
}

type hostFileSource struct {
	path   string // relative to targetDir, slash-separated
	digest [32]byte
}

func (s hostFileSource) hash(h hash.Hash) {
	writeByte(h, 2)
	writeString(h, s.path)
	h.Write(s.digest[:])
}

type blobSource struct {
	data   []byte
	digest [32]byte
}

func (s blobSource) hash(h hash.Hash) {
	writeByte(h, 3)
	h.Write(s.digest[:])
}

type fsEntry struct {
	path string
	mode fs.FileMode
	dir  bool
	data []byte
}

type fsTreeSource struct {
	entries []fsEntry
	digest  [32]byte
}

func (s fsTreeSource) hash(h hash.Hash) {
	writeByte(h, 4)
	h.Write(s.digest[:])
}

// resolvePkgSources replaces pending package references with resolved output
// paths. It returns a new steps slice; the original recording plan is not
// reused after resolution.
func (p *plan) resolvePkgSources(lookup func(build.Pkg) (path string, digest [32]byte, ok bool)) error {
	steps := make([]step, len(p.steps))
	for i, st := range p.steps {
		in, ok := st.(inputStep)
		if !ok {
			steps[i] = st
			continue
		}
		if src, ok := in.source.(pendingPkgSource); ok {
			pkg := normalizePkg(src.pkg)
			path, digest, found := lookup(pkg)
			if !found {
				return fmt.Errorf("internal: package input %v not resolved", pkg)
			}
			in.source = pkgOutputSource{path: path, digest: digest}
		}
		steps[i] = in
	}
	p.steps = steps
	return nil
}

func hashPlan(name, version string, category build.PkgCategory, steps []step) [32]byte {
	h := sha3.New256()
	writeUint32(h, planFormatVersion)
	writeString(h, name)
	writeString(h, version)
	writeUint32(h, uint32(category))
	writeLen(h, uint64(len(steps)))
	for _, st := range steps {
		st.hash(h)
	}
	return sum32(h)
}

func sum32(h hash.Hash) [32]byte {
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func writeByte(h hash.Hash, v byte) {
	h.Write([]byte{v})
}

func writeBool(h hash.Hash, v bool) {
	if v {
		writeByte(h, 1)
	} else {
		writeByte(h, 0)
	}
}

func writeUint32(h hash.Hash, v uint32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	h.Write(b[:])
}

func writeUint64(h hash.Hash, v uint64) {
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], v)
	h.Write(b[:])
}

func writeLen(h hash.Hash, n uint64) {
	writeUint64(h, n)
}

func writeString(h hash.Hash, s string) {
	writeLen(h, uint64(len(s)))
	h.Write([]byte(s))
}

// planContext implements [build.BuildContext] by recording a plan. It never
// executes commands or creates output files.
type planContext struct {
	targetDir  string
	fileHashes *fileHashCache

	usedTargets map[string]struct{}

	steps []step
	deps  []declaredDep
	seen  map[declaredDepKey]struct{}

	err error
}

type declaredDepKey struct {
	role depRole
	pkg  build.Pkg
}

func newPlanContext(targetDir string, fileHashes *fileHashCache) *planContext {
	return &planContext{
		targetDir:   targetDir,
		fileHashes:  fileHashes,
		usedTargets: make(map[string]struct{}),
		seen:        make(map[declaredDepKey]struct{}),
	}
}

var _ build.BuildContext = (*planContext)(nil)

func (c *planContext) setErr(err error) {
	if c.err == nil {
		c.err = err
	}
}

func normalizePkg(pkg build.Pkg) build.Pkg {
	if pkg == nil {
		return nil
	}
	if tc, ok := pkg.(build.Toolchain); ok {
		if tc.ToolchainBundle == nil {
			return nil
		}
		return tc.ToolchainBundle
	}
	if tc, ok := pkg.(*build.Toolchain); ok {
		if tc == nil || tc.ToolchainBundle == nil {
			return nil
		}
		return tc.ToolchainBundle
	}
	return pkg
}

func (c *planContext) addDep(role depRole, pkg build.Pkg) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		c.setErr(fmt.Errorf("nil package declared as dependency"))
		return
	}
	key := declaredDepKey{role: role, pkg: pkg}
	if _, ok := c.seen[key]; ok {
		return
	}
	c.seen[key] = struct{}{}
	c.deps = append(c.deps, declaredDep{role: role, pkg: pkg})
}

func (c *planContext) InstallBuild(pkg build.Pkg) {
	c.addDep(depBuild, pkg)
}

func (c *planContext) InstallSysroot(pkg build.Pkg) {
	c.addDep(depSysroot, pkg)
}

func (c *planContext) addInput(src inputSource, target string, writable bool) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	base := path.Base(target)
	if base == "/" || base == "." {
		err := ErrUnsupportedInputPath
		c.setErr(fmt.Errorf("invalid input target %q: %w", target, err))
		return "", err
	}

	dst := target
	if path.IsAbs(dst) {
		dst = path.Clean(dst)
	} else {
		dst = path.Join(containerWorkDir, dst)
	}
	for i := 1; ; i++ {
		if _, taken := c.usedTargets[dst]; !taken {
			break
		}
		dst = path.Join(path.Dir(dst), base+"."+strconv.Itoa(i))
	}
	c.usedTargets[dst] = struct{}{}
	c.steps = append(c.steps, inputStep{source: src, target: dst, writable: writable})
	return dst, nil
}

func (c *planContext) InputPkg(pkg build.Pkg, target string) (string, error) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		err := errors.New("nil package input")
		c.setErr(err)
		return "", err
	}
	c.addDep(depInput, pkg)
	return c.addInput(pendingPkgSource{pkg: pkg}, target, false)
}

func (c *planContext) InputString(content, target string) (string, error) {
	data := []byte(content)
	return c.addInput(blobSource{data: data, digest: sha3Bytes(data)}, target, false)
}

func (c *planContext) InputBlob(data []byte, target string) (string, error) {
	cloned := slices.Clone(data)
	return c.addInput(blobSource{data: cloned, digest: sha3Bytes(cloned)}, target, false)
}

func (c *planContext) InputFile(filePath, target string) (string, error) {
	rel, digest, err := c.inspectFile(filePath)
	if err != nil {
		c.setErr(err)
		return "", err
	}
	return c.addInput(hostFileSource{path: rel, digest: digest}, target, false)
}

func (c *planContext) InputFS(fsys fs.FS, target string) (string, error) {
	entries, digest, err := snapshotFS(fsys)
	if err != nil {
		c.setErr(err)
		return "", err
	}
	return c.addInput(fsTreeSource{entries: entries, digest: digest}, target, false)
}

func (c *planContext) WritableInputPkg(pkg build.Pkg, target string) (string, error) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		err := errors.New("nil package input")
		c.setErr(err)
		return "", err
	}
	c.addDep(depInput, pkg)
	return c.addInput(pendingPkgSource{pkg: pkg}, target, true)
}

func (c *planContext) WritableInputString(content, target string) (string, error) {
	data := []byte(content)
	return c.addInput(blobSource{data: data, digest: sha3Bytes(data)}, target, true)
}

func (c *planContext) WritableInputBlob(data []byte, target string) (string, error) {
	cloned := slices.Clone(data)
	return c.addInput(blobSource{data: cloned, digest: sha3Bytes(cloned)}, target, true)
}

func (c *planContext) WritableInputFile(filePath, target string) (string, error) {
	rel, digest, err := c.inspectFile(filePath)
	if err != nil {
		c.setErr(err)
		return "", err
	}
	return c.addInput(hostFileSource{path: rel, digest: digest}, target, true)
}

func (c *planContext) WritableInputFS(fsys fs.FS, target string) (string, error) {
	entries, digest, err := snapshotFS(fsys)
	if err != nil {
		c.setErr(err)
		return "", err
	}
	return c.addInput(fsTreeSource{entries: entries, digest: digest}, target, true)
}

func (c *planContext) inspectFile(filePath string) (string, [32]byte, error) {
	if filePath == "" || filepath.IsAbs(filePath) || !filepath.IsLocal(filePath) {
		return "", [32]byte{}, fmt.Errorf("input file path %q must be a local path relative to target directory", filePath)
	}
	rel := filepath.ToSlash(filepath.Clean(filePath))
	hostPath := filepath.Join(c.targetDir, filepath.FromSlash(rel))
	info, err := os.Stat(hostPath)
	if err != nil {
		return "", [32]byte{}, fmt.Errorf("stat input file %q: %w", filePath, err)
	}
	if !info.Mode().IsRegular() {
		return "", [32]byte{}, fmt.Errorf("input file %q is not a regular file", filePath)
	}
	var digest [32]byte
	if c.fileHashes != nil {
		digest, err = c.fileHashes.digest(rel, hostPath, info)
	} else {
		digest, err = hashFile(hostPath)
	}
	if err != nil {
		return "", [32]byte{}, err
	}
	return rel, digest, nil
}

func (c *planContext) SetEnv(name, value string) {
	c.steps = append(c.steps, setEnvStep{name: name, value: value})
}

func (c *planContext) Symlink(target, linkName string) {
	c.steps = append(c.steps, symlinkStep{target: target, link: linkName})
}

func (c *planContext) Output() string {
	return containerOutput
}

func (c *planContext) WorkDir() string {
	return containerWorkDir
}

func (c *planContext) JobServer() string {
	return containerJobServer
}

func (c *planContext) Run(desc string, command ...string) error {
	return c.recordRun(desc, "", command...)
}

func (c *planContext) RunAt(desc string, workingDir string, command ...string) error {
	if workingDir != "" {
		if path.IsAbs(workingDir) {
			workingDir = path.Clean(workingDir)
		} else {
			workingDir = path.Join(containerWorkDir, workingDir)
		}
	}
	return c.recordRun(desc, workingDir, command...)
}

func (c *planContext) recordRun(desc string, workingDir string, command ...string) error {
	if len(command) == 0 {
		err := errors.New("invalid command")
		c.setErr(err)
		return err
	}
	argv := slices.Clone(command)
	c.steps = append(c.steps, runStep{desc: desc, workDir: workingDir, argv: argv})
	return nil
}

func (c *planContext) SetRootWritable() error {
	c.steps = append(c.steps, setRootWritableStep{})
	return nil
}

func (c *planContext) finish() (*plan, error) {
	if c.err != nil {
		return nil, c.err
	}
	return &plan{steps: c.steps, deps: c.deps}, nil
}

func sha3Bytes(data []byte) [32]byte {
	h := sha3.New256()
	h.Write(data)
	return sum32(h)
}

func hashFile(filePath string) ([32]byte, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return [32]byte{}, fmt.Errorf("open input file %q: %w", filePath, err)
	}
	defer f.Close()
	h := sha3.New256()
	if _, err := io.Copy(h, f); err != nil {
		return [32]byte{}, fmt.Errorf("hash input file %q: %w", filePath, err)
	}
	return sum32(h), nil
}

func snapshotFS(fsys fs.FS) ([]fsEntry, [32]byte, error) {
	if fsys == nil {
		return nil, [32]byte{}, errors.New("nil input fs.FS")
	}
	var entries []fsEntry
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			entries = append(entries, fsEntry{path: p, mode: info.Mode().Perm(), dir: true})
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported fs entry %q (%v)", p, info.Mode())
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		entries = append(entries, fsEntry{path: p, mode: info.Mode().Perm(), data: data})
		return nil
	})
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("walk input fs: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool {
		return strings.Compare(entries[i].path, entries[j].path) < 0
	})
	return entries, hashFSTree(entries), nil
}

func hashFSTree(entries []fsEntry) [32]byte {
	h := sha3.New256()
	writeLen(h, uint64(len(entries)))
	for _, e := range entries {
		writeString(h, e.path)
		writeUint32(h, uint32(e.mode))
		writeBool(h, e.dir)
		if !e.dir {
			writeLen(h, uint64(len(e.data)))
			h.Write(e.data)
		}
	}
	return sum32(h)
}
