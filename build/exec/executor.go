package exec

import (
	"context"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/ds"
)

// BubbleWrapExecutor is an executor implements
// based on the bwrap command provide by bubblewrap project.
type BubbleWrapExecutor struct {
	j         *JobServer
	logger    *slog.Logger
	targetDir string

	cache         map[[32]byte]<-chan struct{}
	cacheLock     sync.Mutex
	rootCache     map[[32]byte]<-chan struct{}
	rootCacheLock sync.Mutex

	resolverLock sync.Mutex
	resolver     *resolver
}

type resolvedPlan struct {
	pkg        build.Pkg
	steps      []step
	deps       []resolvedDep
	planHash   [32]byte
	fullDigest [32]byte
	outputPath string // relative to targetDir, slash-separated
	fullName   string
	category   build.PkgCategory
}

type resolvedDep struct {
	role depRole
	dep  *resolvedPlan
}

type resolver struct {
	targetDir  string
	fileHashes *fileHashCache
	resolved   map[build.Pkg]*resolvedPlan
	resolving  map[build.Pkg]bool
}

func newResolver(targetDir string) *resolver {
	return &resolver{
		targetDir:  targetDir,
		fileHashes: loadFileHashCache(targetDir),
		resolved:   make(map[build.Pkg]*resolvedPlan),
		resolving:  make(map[build.Pkg]bool),
	}
}

func (r *resolver) saveHashCache() error {
	if r.fileHashes == nil {
		return nil
	}
	return r.fileHashes.save()
}

func (r *resolver) resolve(pkg build.Pkg) (*resolvedPlan, error) {
	pkg = normalizePkg(pkg)
	if pkg == nil {
		return nil, errors.New("nil package")
	}
	if rp, ok := r.resolved[pkg]; ok {
		return rp, nil
	}
	if r.resolving[pkg] {
		return nil, fmt.Errorf("dependency cycle at package %s-%s", pkg.Name(), pkg.Version())
	}
	r.resolving[pkg] = true
	defer delete(r.resolving, pkg)

	pc := newPlanContext(r.targetDir, r.fileHashes)
	if err := pkg.Evaluate(pc); err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}
	raw, err := pc.finish()
	if err != nil {
		return nil, fmt.Errorf("evaluate %s-%s: %w", pkg.Name(), pkg.Version(), err)
	}

	resolvedDeps := make([]resolvedDep, 0, len(raw.deps))
	depMap := make(map[build.Pkg]*resolvedPlan, len(raw.deps))
	for _, d := range raw.deps {
		depPkg := normalizePkg(d.pkg)
		if depPkg == nil {
			return nil, fmt.Errorf("package %s-%s: nil dependency", pkg.Name(), pkg.Version())
		}
		depRP, err := r.resolve(depPkg)
		if err != nil {
			return nil, err
		}
		resolvedDeps = append(resolvedDeps, resolvedDep{role: d.role, dep: depRP})
		depMap[depPkg] = depRP
	}

	if err := raw.resolvePkgSources(func(dep build.Pkg) (string, [32]byte, bool) {
		rp, ok := depMap[dep]
		if !ok {
			return "", [32]byte{}, false
		}
		return rp.outputPath, rp.fullDigest, true
	}); err != nil {
		return nil, err
	}

	planHash := hashPlan(pkg.Name(), pkg.Version(), pkg.Category(), raw.steps)
	fullDigest := hashIdentity(planHash, resolvedDeps)

	category := pkg.Category()
	var fullName string
	if category == build.CategoryPrebuilt {
		fullName = pkg.Name() + "-" + pkg.Version()
	} else {
		fullName = fmt.Sprintf("%s-%s-%s", pkg.Name(), pkg.Version(), hex.EncodeToString(fullDigest[:]))
	}

	rp := &resolvedPlan{
		pkg:        pkg,
		steps:      raw.steps,
		deps:       resolvedDeps,
		planHash:   planHash,
		fullDigest: fullDigest,
		outputPath: path.Join(category.Name(), fullName),
		fullName:   fullName,
		category:   category,
	}
	r.resolved[pkg] = rp
	return rp, nil
}

func hashIdentity(planHash [32]byte, deps []resolvedDep) [32]byte {
	h := sha3.New256()
	writeUint32(h, identityVersion)
	h.Write(planHash[:])
	writeLen(h, uint64(len(deps)))
	for _, d := range deps {
		writeByte(h, byte(d.role))
		h.Write(d.dep.fullDigest[:])
	}
	return sum32(h)
}

func NewBubbleWrapExecutor(jobServer *JobServer, target string) *BubbleWrapExecutor {
	return &BubbleWrapExecutor{
		j:         jobServer,
		logger:    slog.Default(),
		targetDir: target,
		cache:     make(map[[32]byte]<-chan struct{}),
		rootCache: make(map[[32]byte]<-chan struct{}),
	}
}

func (b *BubbleWrapExecutor) getResolver() *resolver {
	b.resolverLock.Lock()
	defer b.resolverLock.Unlock()
	if b.resolver == nil {
		b.resolver = newResolver(b.targetDir)
	}
	return b.resolver
}

// OutputPath returns the host output directory of pkg.
func (b *BubbleWrapExecutor) OutputPath(pkg build.Pkg) (string, error) {
	r := b.getResolver()
	rp, err := r.resolve(pkg)
	if err != nil {
		return "", err
	}
	if err := r.saveHashCache(); err != nil {
		b.logger.Warn("Failed to save file hash cache", "err", err)
	}
	return filepath.Join(b.targetDir, filepath.FromSlash(rp.outputPath)), nil
}

// Build builds all targets in one session. All targets share the same
// resolver, file hash cache, build cache, JobServer and target directory lock;
// common dependencies are built once, and any target failure cancels the
// whole session.
func (b *BubbleWrapExecutor) Build(ctx context.Context, targets ...build.Pkg) error {
	if len(targets) == 0 {
		return errors.New("no build targets")
	}

	lock, err := lockTargetDir(b.targetDir)
	if err != nil {
		return err
	}
	defer func() {
		if err := lock.Unlock(); err != nil {
			b.logger.Warn("Failed to unlock target directory", "err", err)
		}
	}()

	r := b.getResolver()
	resolved := make([]build.Pkg, len(targets))
	var resolveErr error
	for i, target := range targets {
		resolved[i] = normalizePkg(target)
		if resolveErr != nil {
			continue
		}
		if _, err := r.resolve(resolved[i]); err != nil {
			resolveErr = err
		}
	}
	if err := r.saveHashCache(); err != nil {
		b.logger.Warn("Failed to save file hash cache", "err", err)
	}
	if resolveErr != nil {
		return resolveErr
	}

	var wg sync.WaitGroup
	ctx, onerror := context.WithCancelCause(ctx)
	defer onerror(nil)
	chs := make([]<-chan struct{}, len(resolved))
	for i, target := range resolved {
		chs[i] = b.build(ctx, &wg, onerror, r, target)
	}
	for _, ch := range chs {
		select {
		case <-ctx.Done():
		case <-ch:
		}
		if ctx.Err() != nil {
			break
		}
	}
	wg.Wait()
	return context.Cause(ctx)
}

func (b *BubbleWrapExecutor) build(ctx context.Context, wg *sync.WaitGroup, onerror func(error), r *resolver, target build.Pkg) <-chan struct{} {
	target = normalizePkg(target)
	rp, err := r.resolve(target)
	if err != nil {
		ch := make(chan struct{})
		close(ch)
		onerror(err)
		return ch
	}
	hash := rp.fullDigest

	b.cacheLock.Lock()
	if ch, ok := b.cache[hash]; ok {
		b.cacheLock.Unlock()
		return ch
	}
	ch := make(chan struct{})
	b.cache[hash] = ch
	b.cacheLock.Unlock()

	deleteCache := func() {
		b.cacheLock.Lock()
		delete(b.cache, hash)
		b.cacheLock.Unlock()
	}

	fullOutputDir := filepath.Join(b.targetDir, filepath.FromSlash(rp.outputPath))
	if _, err := os.Stat(fullOutputDir); err == nil {
		b.logger.Debug("Skip building package", "name", rp.fullName)
		close(ch)
		return ch
	}
	if rp.category == build.CategoryPrebuilt {
		deleteCache()
		close(ch)
		onerror(fmt.Errorf("prebuilt package not prebuilt: %s", rp.outputPath))
		return ch
	}

	deps := make([]<-chan struct{}, 0, len(rp.deps))
	for _, d := range rp.deps {
		ch := b.build(ctx, wg, onerror, r, d.dep.pkg)
		deps = append(deps, ch)
	}

	wg.Go(func() {
		built := false
		defer close(ch)
		defer func() {
			if !built {
				deleteCache()
			}
		}()

		if ctx.Err() != nil {
			return
		}

		for _, dep := range deps {
			select {
			case <-ctx.Done():
			case <-dep:
			}
			if ctx.Err() != nil {
				return
			}
		}

		token, err := b.j.Decrease()
		if err != nil {
			onerror(fmt.Errorf("failed to obtain token from job-server: %w", err))
			return
		}

		defer func() {
			err := b.j.Increase(token)
			if err != nil {
				b.logger.Error("failed to return token to job-server", "err", err)
			}
		}()

		if err := ctx.Err(); err != nil {
			return
		}

		hostPkgs := collectBuildPaths(rp)
		targetPkgs := collectSysrootPaths(rp)

		tmpDir := filepath.Join("tmp", rp.fullName)
		workingDir := filepath.Join("build", rp.fullName)
		loggingDir := filepath.Join("log", rp.fullName)

		// Prepare tmp output dir at ${TARGET}/tmp/${name}
		tmpDirHost := filepath.Join(b.targetDir, tmpDir)
		b.logger.Debug("Preparing tmp dir", "path", tmpDirHost)
		if err := cleanupDir(tmpDirHost); err != nil {
			onerror(err)
			return
		}
		if err := os.Mkdir(filepath.Join(tmpDirHost, "output"), 0755); err != nil {
			onerror(fmt.Errorf("failed to create tmp dir %q: %w", "output", err))
			return
		}

		// Prepare working dir at ${TARGET}/build/${name}. Overlay upper and work
		// directories for the build root and writable inputs live here as well,
		// so they survive a failed build for debugging.
		fullWorkDir := filepath.Join(b.targetDir, workingDir)
		b.logger.Debug("Preparing working dir", "path", fullWorkDir)
		if err := cleanupDir(fullWorkDir); err != nil {
			onerror(err)
			return
		}

		fullTmpDir := filepath.Join(b.targetDir, tmpDir)
		for _, subdir := range []string{"overlay-upper", "overlay-work"} {
			if err := os.Mkdir(filepath.Join(fullTmpDir, subdir), 0755); err != nil {
				onerror(fmt.Errorf("failed to create work dir %q: %w", subdir, err))
				return
			}
		}

		// Prepare logging dir at ${TARGET}/log/${name}
		fullLoggingDir := filepath.Join(b.targetDir, loggingDir)
		b.logger.Debug("Preparing logging dir", "path", fullLoggingDir)
		if err := cleanupDir(fullLoggingDir); err != nil {
			onerror(err)
			return
		}

		// Preparing buildroot
		buildrootDir, err := b.mergeRoot(ctx, hostPkgs, true)
		if err != nil {
			onerror(err)
			return
		}

		// Preparing sysroot
		sysrootDir, err := b.mergeRoot(ctx, targetPkgs, false)
		if err != nil {
			onerror(err)
			return
		}
		b.logger.Info("Start building package", "name", rp.fullName, "buildroot", buildrootDir, "sysroot", sysrootDir)

		execCtx := newPlanExecutor(ctx, b, rp, buildrootDir, sysrootDir, tmpDir, workingDir, loggingDir, rp.fullName)
		if err := execCtx.runPlan(); err != nil {
			if ctx.Err() == nil {
				execCtx.logger.Error("Failed to build package", "err", err)
			}
			onerror(err)
			return
		}

		if err := os.MkdirAll(filepath.Dir(fullOutputDir), 0o755); err != nil {
			onerror(err)
			return
		}

		if err := os.Rename(filepath.Join(tmpDirHost, "output"), fullOutputDir); err != nil {
			onerror(err)
			return
		}

		if err := forceRemoveAll(tmpDirHost); err != nil {
			b.logger.Warn("Failed to remove tmp dir", "path", tmpDirHost, "err", err)
		}

		built = true
		b.logger.Info("Build succeed", "name", rp.fullName)
	})
	return ch
}

// collectBuildPaths returns the packages mounted in a package's build root (/).
// Only directly declared InstallBuild packages and their runtime dependency
// closure (recursively following InstallSysroot) are included. A build tool's
// own InstallBuild dependencies are not mounted.
func collectBuildPaths(root *resolvedPlan) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, d := range root.deps {
		if d.role != depBuild {
			continue
		}
		collectRuntimePaths(d.dep, seen, &out)
	}
	return out
}

// collectSysrootPaths returns the packages mounted in a package's target
// sysroot (/sysroot). These are the directly declared InstallSysroot packages
// and their runtime dependency closure.
func collectSysrootPaths(root *resolvedPlan) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, d := range root.deps {
		if d.role != depSysroot {
			continue
		}
		collectRuntimePaths(d.dep, seen, &out)
	}
	return out
}

// collectRuntimePaths appends p and its recursive InstallSysroot (runtime)
// dependencies in post-order, so dependents override their dependencies.
func collectRuntimePaths(p *resolvedPlan, seen map[string]struct{}, out *[]string) {
	for _, d := range p.deps {
		if d.role == depSysroot {
			collectRuntimePaths(d.dep, seen, out)
		}
	}
	if _, ok := seen[p.outputPath]; !ok {
		seen[p.outputPath] = struct{}{}
		*out = append(*out, p.outputPath)
	}
}

func (b *BubbleWrapExecutor) mergeRoot(ctx context.Context, paths []string, runLdconfig bool) (string, error) {
	h := sha3.New256()
	for _, path := range paths {
		binary.Write(h, binary.BigEndian, len(path))
		h.Write([]byte(path))
	}
	hash := [32]byte(h.Sum(nil))
	hashStr := hex.EncodeToString(hash[:])
	dst := filepath.Join(b.targetDir, "root", hashStr)
	dstTarget := filepath.Join("root", hashStr)

	b.rootCacheLock.Lock()
	if ch, ok := b.rootCache[hash]; ok {
		b.rootCacheLock.Unlock()
		<-ch

		if _, err := os.Stat(dst); err == nil {
			return dstTarget, nil
		}
		b.logger.Debug("Skip merge root", "hash", hashStr)
		return dstTarget, nil
	}
	ch := make(chan struct{})
	b.rootCache[hash] = ch
	defer close(ch)
	b.rootCacheLock.Unlock()

	// Cached
	if _, err := os.Stat(dst); err == nil {
		return dstTarget, nil
	}

	b.logger.Debug("Start merge root", "path", paths, "hash", hashStr)

	// Create tmp dir
	tmp := filepath.Join(b.targetDir, "tmp", "root-"+hashStr)
	if err := os.MkdirAll(tmp, 0755); err != nil {
		return "", fmt.Errorf("failed to create tmp root dir at %s: %w", tmp, err)
	}

	if len(paths) > 0 {
		// Merge the host packages into the root dir in a single `cp -al` call.
		mergeArgs := make([]string, 0, 1+len(paths)+1)
		mergeArgs = append(mergeArgs, "-al")
		for _, pkgPath := range paths {
			path := filepath.Join(b.targetDir, filepath.FromSlash(pkgPath))
			mergeArgs = append(mergeArgs, path+string(filepath.Separator)+".") // the Join cleans the path, but we need keep the "/."
		}
		mergeArgs = append(mergeArgs, tmp)

		b.logger.Debug("Copying root content", "args", mergeArgs)
		cmd := exec.CommandContext(ctx, "cp", mergeArgs...)
		if out, err := cmd.CombinedOutput(); err != nil {
			_ = os.RemoveAll(tmp)
			if context.Cause(ctx) == nil {
				b.logger.Error("Failed to merge root", "cmd", cmd, "out", out)
			}
			return "", fmt.Errorf("failed to copy root content: %w", err)
		}

		// Update ld.so cache
		if runLdconfig {
			b.logger.Debug("Running ldconfig", "root", tmp)
			cmd := exec.CommandContext(ctx,
				"bwrap",
				"--bind", tmp, "/",
				"--",
				"/usr/bin/ldconfig",
			)
			cmd.Env = []string{
				"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
			}

			if out, err := cmd.CombinedOutput(); err != nil {
				b.logger.Error("Failed to run ldconfig", "err", err, "out", out)
				return "", fmt.Errorf("failed to run ldconfig: %w", err)
			}
		}
	}

	// Move tmp to dst
	if err := os.MkdirAll(filepath.Join(b.targetDir, "root"), 0755); err != nil {
		return "", fmt.Errorf("failed to create root dir: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", fmt.Errorf("failed to move root dir: %w", err)
	}

	return dstTarget, nil
}

type mountKind uint8

const (
	mountReadOnly mountKind = iota + 1
	mountWritableFile
	mountOverlay
)

type inputMount struct {
	kind     mountKind
	hostPath string // relative to targetDir
	upper    string // relative to targetDir, mountOverlay only
	work     string // relative to targetDir, mountOverlay only
}

// planExecutor interprets a resolved plan inside the bwrap sandbox.
type planExecutor struct {
	ctx      context.Context
	executor *BubbleWrapExecutor
	logger   *slog.Logger
	plan     *resolvedPlan

	buildrootHost  string
	sysrootHost    string
	tmpDirHost     string // contains output
	workingDirHost string
	loggingDirHost string

	name    string
	output  string
	workdir string
	sysroot string

	envs     *ds.BTreeMap[string, string]
	inputs   *ds.BTreeMap[string, inputMount]
	symlinks [][2]string

	inputCount   int
	cmdCount     int
	rootWritable bool
}

func newPlanExecutor(ctx context.Context, b *BubbleWrapExecutor, rp *resolvedPlan, buildrootHost, sysrootHost, tmpDirHost, workingDirHost, loggingDirHost, name string) *planExecutor {
	return &planExecutor{
		ctx:      ctx,
		executor: b,
		logger:   b.logger.With("name", rp.pkg.Name(), "version", rp.pkg.Version()),
		plan:     rp,

		buildrootHost:  buildrootHost,
		sysrootHost:    sysrootHost,
		tmpDirHost:     tmpDirHost,
		workingDirHost: workingDirHost,
		loggingDirHost: loggingDirHost,

		name:    name,
		output:  containerOutput,
		workdir: containerWorkDir,
		sysroot: containerSysroot,

		envs:   ds.NewBTreeMap[string, string](),
		inputs: ds.NewBTreeMap[string, inputMount](),
	}
}

func (e *planExecutor) runPlan() error {
	for _, st := range e.plan.steps {
		switch s := st.(type) {
		case setEnvStep:
			e.envs.Put(s.name, s.value)
		case symlinkStep:
			e.symlinks = append(e.symlinks, [2]string{s.target, s.link})
		case setRootWritableStep:
			e.rootWritable = true
		case inputStep:
			if err := e.applyInput(s); err != nil {
				return err
			}
		case runStep:
			if err := e.execRun(s); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported plan step %T", st)
		}
	}
	return nil
}

func (e *planExecutor) applyInput(in inputStep) error {
	hostRel, isDir, err := e.materializeSource(in.source)
	if err != nil {
		return err
	}
	if !in.writable {
		e.inputs.Put(in.target, inputMount{kind: mountReadOnly, hostPath: hostRel})
		return nil
	}

	e.inputCount++
	idx := strconv.Itoa(e.inputCount)
	if isDir {
		upper := filepath.Join(e.tmpDirHost, "input-upper-"+idx)
		work := filepath.Join(e.tmpDirHost, "input-work-"+idx)
		if err := os.MkdirAll(filepath.Join(e.executor.targetDir, upper), 0755); err != nil {
			return fmt.Errorf("failed to create input upper dir %q: %w", upper, err)
		}
		if err := os.MkdirAll(filepath.Join(e.executor.targetDir, work), 0755); err != nil {
			return fmt.Errorf("failed to create input work dir %q: %w", work, err)
		}
		e.inputs.Put(in.target, inputMount{kind: mountOverlay, hostPath: hostRel, upper: upper, work: work})
		return nil
	}

	privateRel := filepath.Join(e.tmpDirHost, "input-file-"+idx)
	src := filepath.Join(e.executor.targetDir, hostRel)
	dst := filepath.Join(e.executor.targetDir, privateRel)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return fmt.Errorf("failed to create input dir: %w", err)
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	e.inputs.Put(in.target, inputMount{kind: mountWritableFile, hostPath: privateRel})
	return nil
}

func (e *planExecutor) materializeSource(src inputSource) (hostRel string, isDir bool, err error) {
	switch s := src.(type) {
	case pkgOutputSource:
		return filepath.FromSlash(s.path), true, nil
	case hostFileSource:
		return filepath.FromSlash(s.path), false, nil
	case blobSource:
		stage := filepath.Join(e.tmpDirHost, "inputs", hex.EncodeToString(s.digest[:]))
		abs := filepath.Join(e.executor.targetDir, stage)
		if err := os.MkdirAll(filepath.Dir(abs), 0755); err != nil {
			return "", false, fmt.Errorf("failed to create input dir: %w", err)
		}
		if err := os.WriteFile(abs, s.data, 0644); err != nil {
			return "", false, fmt.Errorf("failed to write inline input: %w", err)
		}
		return stage, false, nil
	case fsTreeSource:
		stage := filepath.Join(e.tmpDirHost, "inputs", "fs-"+hex.EncodeToString(s.digest[:]))
		abs := filepath.Join(e.executor.targetDir, stage)
		if err := materializeFS(abs, s.entries); err != nil {
			return "", false, err
		}
		return stage, true, nil
	default:
		return "", false, fmt.Errorf("unsupported input source %T", src)
	}
}

func materializeFS(absRoot string, entries []fsEntry) error {
	if _, err := os.Stat(absRoot); err == nil {
		return nil
	}
	if err := os.MkdirAll(absRoot, 0755); err != nil {
		return fmt.Errorf("failed to create input fs dir: %w", err)
	}
	for _, ent := range entries {
		dst := filepath.Join(absRoot, filepath.FromSlash(ent.path))
		if ent.dir {
			if err := os.MkdirAll(dst, 0755); err != nil {
				return fmt.Errorf("failed to create input fs dir %q: %w", ent.path, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return fmt.Errorf("failed to create input fs parent for %q: %w", ent.path, err)
		}
		mode := ent.mode.Perm()
		if mode == 0 {
			mode = 0644
		}
		if err := os.WriteFile(dst, ent.data, mode); err != nil {
			return fmt.Errorf("failed to write input fs file %q: %w", ent.path, err)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open input file %q: %w", src, err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create writable input %q: %w", dst, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("copy input file: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close writable input: %w", err)
	}
	return nil
}

func (e *planExecutor) execRun(s runStep) error {
	var args []string

	// The merged build dependencies are only ever used as an overlay lower
	// layer: they are hard-linked copies that must not be modified, so the
	// container root is an overlayfs on top of them and writes go to the upper
	// layer. The overlay is mounted read-write so the child mounts below can
	// create their mount points; unless the package asked for a writable root,
	// it is remounted read-only afterwards.
	if e.buildrootHost != "" {
		args = append(args, "--overlay-src", e.buildrootHost)
		args = append(args,
			"--overlay",
			filepath.Join(e.tmpDirHost, "overlay-upper"),
			filepath.Join(e.tmpDirHost, "overlay-work"),
			"/",
		)
	}

	args = append(args,
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--dev", "/dev",
	)

	// Expose the JobServer fifo to the container. This must come after the
	// /tmp tmpfs is mounted, otherwise the fifo would be hidden by it.
	if j := e.executor.j; j != nil {
		args = append(args, "--bind", j.path, containerJobServer)
	}

	for _, symlink := range e.symlinks {
		args = append(args, "--symlink", symlink[0], symlink[1])
	}

	// mount /sysroot
	args = append(args, "--ro-bind", e.sysrootHost, e.sysroot)

	args = append(args, "--bind", filepath.Join(e.tmpDirHost, "output"), e.output)
	args = append(args, "--bind", e.workingDirHost, e.workdir)

	for dst, in := range e.inputs.AscendAll() {
		switch in.kind {
		case mountReadOnly:
			args = append(args, "--ro-bind", in.hostPath, dst)
		case mountWritableFile:
			args = append(args, "--bind", in.hostPath, dst)
		case mountOverlay:
			args = append(args, "--overlay-src", in.hostPath)
			args = append(args, "--overlay", in.upper, in.work, dst)
		default:
			return fmt.Errorf("unknown input mount kind %d", in.kind)
		}
	}

	// Remount the root read-only once all child mounts are in place; unless
	// the package asked for a writable root.
	if e.buildrootHost != "" && !e.rootWritable {
		args = append(args, "--remount-ro", "/")
	}

	chdir := e.workdir
	if s.workDir != "" {
		chdir = s.workDir
	}
	args = append(args,
		"--unshare-all",
		"--clearenv",
		"--die-with-parent",
		"--new-session",
		"--cap-drop", "ALL",
		"--hostname", "build-host",
		"--chdir", chdir,
	)

	for name, value := range e.envs.AscendAll() {
		args = append(args, "--setenv", name, value)
	}

	args = append(args, "--")
	args = append(args, s.argv...)

	// Create logging file path. Each attempt recreates it: retries only happen
	// when bwrap failed during mount setup, so no command output is lost.
	e.cmdCount++
	logFilePath := filepath.Join(
		e.executor.targetDir,
		e.loggingDirHost,
		fmt.Sprintf("%02d-%s.log", e.cmdCount, logFileHint(s.desc, s.argv)),
	)

	e.logger.Info("Run command", "description", s.desc, "command", s.argv)

	var retryDeadline time.Time
	for attempt := 1; ; attempt++ {
		retryable, err := e.runBwrapAttempt(args, s.argv, logFilePath)
		if err == nil {
			return nil
		}
		if !retryable || attempt >= overlayRetryMaxAttempts {
			e.logger.Error("Failed to execute command", "err", err, "log", logFilePath)
			return fmt.Errorf("failed to execute command %v: %w", s.argv, err)
		}
		if retryDeadline.IsZero() {
			retryDeadline = time.Now().Add(overlayRetryMaxElapsed)
		}
		delay := overlayRetryDelay(attempt)
		if time.Now().Add(delay).After(retryDeadline) {
			e.logger.Error("Failed to execute command", "err", err, "log", logFilePath)
			return fmt.Errorf("failed to execute command %v: %w", s.argv, err)
		}
		e.logger.Warn("Retrying bwrap after overlay mount became busy",
			"attempt", attempt, "delay", delay, "err", err)
		if !waitForRetry(e.ctx, delay) {
			e.logger.Error("Failed to execute command", "err", err, "log", logFilePath)
			return fmt.Errorf("failed to execute command %v: %w", s.argv, err)
		}
	}
}

func (e *planExecutor) runBwrapAttempt(args, argv []string, logFilePath string) (retryable bool, err error) {
	f, err := os.Create(logFilePath)
	if err != nil {
		return false, fmt.Errorf("failed to create log file %q: %w", logFilePath, err)
	}
	headerLen, err := fmt.Fprintln(f, argv)
	if err != nil {
		f.Close()
		return false, fmt.Errorf("failed to write command line to log file: %w", err)
	}

	logWriter := &limitedLogWriter{
		inner:     f,
		remaining: 1 * 1024 * 1024 * 1024, // 1 GiB
	}

	cmd := exec.CommandContext(e.ctx, "bwrap", args...)
	cmd.Dir = e.executor.targetDir
	cmd.Stdout = logWriter
	cmd.Stderr = logWriter
	e.logger.Debug("Prepared bwrap command-line", "command", cmd)

	runErr := cmd.Run()
	f.Close()
	if runErr == nil {
		return false, nil
	}
	return isOverlayMountBusy(runErr, logFilePath, int64(headerLen)), runErr
}

func logFileHint(desc string, argv []string) string {
	hint := sanitizeLogHint(desc)
	if hint == "" && len(argv) > 0 {
		hint = sanitizeLogHint(filepath.Base(argv[0]))
	}
	if hint == "" {
		hint = "run"
	}
	if len(hint) > 64 {
		hint = hint[:64]
	}
	return hint
}

func sanitizeLogHint(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-.")
}

// cleanupDir make sure a directory is created and empty.
func cleanupDir(path string) error {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		if err := forceRemoveAll(path); err != nil {
			return fmt.Errorf("failed to remove dir %s: %w", path, err)
		}
	}
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("failed to create dir %s: %w", path, err)
	}
	return nil
}

// forceRemoveAll removes path like os.RemoveAll, but repairs directory
// permissions when a plain removal fails.
//
// overlayfs creates a mode 0000 "work" directory inside every workdir it is
// given and puts "#<hex>" temporary whiteouts in it. A clean unmount empties
// it, but if the sandbox is killed or the machine goes down while the overlay
// is mounted, the whiteouts survive and os.RemoveAll cannot descend into the
// zero-mode directory. The build owns the whole tree, so chmod the directories
// back to 0700 and retry.
func forceRemoveAll(path string) error {
	err := os.RemoveAll(path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return err
	}
	chmodDirs(path)
	return os.RemoveAll(path)
}

// chmodDirs gives owner rwx to path and every directory below it. Symlinks are
// not followed and non-directory entries are left untouched.
func chmodDirs(path string) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return
	}
	_ = os.Chmod(path, 0o700)
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}
	for _, entry := range entries {
		chmodDirs(filepath.Join(path, entry.Name()))
	}
}

type limitedLogWriter struct {
	inner     io.Writer
	remaining uint64
	lock      sync.Mutex
}

var ErrLimitExceed = errors.New("logging size limit exceed")

func (l *limitedLogWriter) Write(p []byte) (n int, err error) {
	l.lock.Lock()
	defer l.lock.Unlock()

	if l.remaining == 0 {
		return 0, ErrLimitExceed
	}

	if l.remaining < uint64(len(p)) {
		p = p[:l.remaining]
	}

	n, err = l.inner.Write(p)
	l.remaining -= uint64(n)
	return
}
