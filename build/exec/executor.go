package exec

import (
	"context"
	"crypto/sha3"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/build/ds"
)

// BubbleWrapExecutor is an executor implements
// based on the bwrap command provide by bubblewrap project.
type BubbleWrapExecutor struct {
	j         *JobServer
	logger    *slog.Logger
	targetDir string

	cache     map[[32]byte]<-chan struct{}
	cacheLock sync.Mutex

	// merged caches the flattened roots built by [BubbleWrapExecutor.mergedRoot].
	merged    map[string]struct{}
	mergeLock sync.Mutex
}

func NewBubbleWrapExecutor(jobServer *JobServer, target string) *BubbleWrapExecutor {
	return &BubbleWrapExecutor{
		j:         jobServer,
		logger:    slog.Default(),
		targetDir: target,
		cache:     make(map[[32]byte]<-chan struct{}),
		merged:    make(map[string]struct{}),
	}
}

func (b *BubbleWrapExecutor) Build(ctx context.Context, target build.Pkg) error {
	ctx, onerror := context.WithCancelCause(ctx)
	ch := b.build(ctx, onerror, target)
	select {
	case <-ctx.Done():
	case <-ch:
	}
	return context.Cause(ctx)
}

func (b *BubbleWrapExecutor) build(ctx context.Context, onerror func(error), target build.Pkg) <-chan struct{} {
	desc := target.Descriptor()
	h := sha3.New256()
	desc.Hash(h)
	hash := [32]byte(h.Sum(nil))

	b.cacheLock.Lock()
	if ch, ok := b.cache[hash]; ok {
		b.cacheLock.Unlock()
		return ch
	}
	ch := make(chan struct{})
	b.cache[hash] = ch
	b.cacheLock.Unlock()

	fullName := fmt.Sprintf("%s-%s-%02x", desc.Name, desc.Version, hash)

	fullOutputDir := filepath.Join(b.targetDir, desc.Category.Name(), fullName)
	if _, err := os.Stat(fullOutputDir); err == nil {
		b.logger.Info("Skip building package", "name", fullName)
		close(ch)
		return ch
	}

	deps := make([]<-chan struct{}, 0, 1+len(desc.BuildDeps)+len(desc.RuntimeDeps)+len(desc.SysrootDeps)+len(desc.InputDeps))
	for dep := range desc.Dependencies() {
		ch := b.build(ctx, onerror, dep)
		deps = append(deps, ch)
	}

	go func() {
		defer close(ch)

		for _, dep := range deps {
			select {
			case <-ctx.Done():
			case <-dep:
			}
			if ctx.Err() != nil {
				return
			}
		}

		b.logger.Info("Start building package", "name", fullName)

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

		var hostPkgs, targetPkgs []string
		for pkgPath := range b.allPkgFullName(walkBuildPkgs, desc) {
			hostPkgs = append(hostPkgs, pkgPath)
		}
		for pkgPath := range b.allPkgFullName(walkTargetPkgs, desc) {
			targetPkgs = append(targetPkgs, pkgPath)
		}

		outputHost := filepath.Join("tmp", fullName)
		workingDir := filepath.Join("build", fullName)
		loggingDir := filepath.Join("log", fullName)

		// Prepare tmp output dir at ${TARGET}/tmp/${name}
		fullTmpOutDir := filepath.Join(b.targetDir, outputHost)
		b.logger.Debug("Preparing tmp dir", "path", fullTmpOutDir)
		if err := cleanupDir(fullTmpOutDir); err != nil {
			onerror(err)
			return
		}

		// Prepare working dir at ${TARGET}/build/${name}
		fullWorkDir := filepath.Join(b.targetDir, workingDir)
		b.logger.Debug("Preparing working dir", "path", fullWorkDir)
		if err := cleanupDir(fullWorkDir); err != nil {
			onerror(err)
			return
		}

		// Prepare logging dir at ${TARGET}/log/${name}
		fullLoggingDir := filepath.Join(b.targetDir, loggingDir)
		b.logger.Debug("Preparing logging dir", "path", fullLoggingDir)
		if err := cleanupDir(fullLoggingDir); err != nil {
			onerror(err)
			return
		}

		bctx := bubbleWrapContext{
			executor: b,
			Context:  ctx,
			logger:   b.logger.With("name", desc.Name, "version", desc.Version),

			workingDirHost: workingDir,
			outputDirHost:  outputHost,
			loggingDirHost: loggingDir,

			name:       fullName,
			hostPkgs:   hostPkgs,
			targetPkgs: targetPkgs,
			output:     "/output",
			workdir:    "/build",
			sysroot:    "/sysroot",

			envs:   ds.NewBTreeMap[string, string](),
			inputs: ds.NewBTreeMap[string, string](),
		}
		if err := target.Evaluate(&bctx); err != nil {
			bctx.logger.Error("Failed to build package", "err", err)
			onerror(err)
			return
		}

		if err := os.MkdirAll(filepath.Dir(fullOutputDir), 0o755); err != nil {
			onerror(err)
			return
		}

		if err := os.Rename(fullTmpOutDir, fullOutputDir); err != nil {
			onerror(err)
			return
		}
	}()
	return ch
}

func walkBuildPkgs(
	desc *build.PkgDesc,
	yield func(*build.PkgDesc) bool,
) bool {
	for _, pkg := range desc.BuildDeps {
		desc := pkg.Descriptor()
		if !walkRuntimePkgs(desc, yield) {
			return false
		}
		if !yield(desc) {
			return false
		}
	}
	return true
}

func walkRuntimePkgs(
	desc *build.PkgDesc,
	yield func(*build.PkgDesc) bool,
) bool {
	for _, pkg := range desc.RuntimeDeps {
		desc := pkg.Descriptor()
		if !walkRuntimePkgs(desc, yield) {
			return false
		}
		if !yield(desc) {
			return false
		}
	}
	return true
}

// walkTargetPkgs walks the target packages that must be mounted at /sysroot
// while building desc: its runtime deps (which define the target system) and
// its build-only sysroot deps. Each dep's own runtime closure is included, but
// its sysroot-only deps are not, so a rootfs packager does not accidentally
// install build-only packages such as kernel headers.
func walkTargetPkgs(
	desc *build.PkgDesc,
	yield func(*build.PkgDesc) bool,
) bool {
	walk := func(deps []build.Pkg) bool {
		for _, pkg := range deps {
			desc := pkg.Descriptor()
			if !walkRuntimePkgs(desc, yield) {
				return false
			}
			if !yield(desc) {
				return false
			}
		}
		return true
	}
	return walk(desc.RuntimeDeps) && walk(desc.SysrootDeps)
}

func (b *BubbleWrapExecutor) allPkgFullName(
	walker func(
		desc *build.PkgDesc,
		yield func(*build.PkgDesc) bool,
	) bool,
	desc *build.PkgDesc,
) iter.Seq[string] {
	var hashBuffer [32]byte
	h := sha3.New256()
	done := make(map[[32]byte]struct{})
	return func(yield func(string) bool) {
		walker(desc, func(desc *build.PkgDesc) bool {
			desc.Hash(h)
			h.Sum(hashBuffer[:0])
			h.Reset()

			if _, ok := done[hashBuffer]; !ok {
				done[hashBuffer] = struct{}{}
				fullName := fmt.Sprintf("%s-%s-%02x", desc.Name, desc.Version, hashBuffer)
				if !yield(filepath.Join(desc.Category.Name(), fullName)) {
					return false
				}
			}
			return true
		})
	}
}

func (b *BubbleWrapExecutor) pkgFullName(desc *build.PkgDesc) string {
	var hashBuffer [32]byte
	h := sha3.New256()
	desc.Hash(h)
	h.Sum(hashBuffer[:0])
	return fmt.Sprintf("%s-%s-%02x", desc.Name, desc.Version, hashBuffer)
}

var ErrUnsupportedInputPath = errors.New("UnsupportedInputPath")

type bubbleWrapContext struct {
	executor *BubbleWrapExecutor
	context.Context
	logger *slog.Logger

	workingDirHost string
	outputDirHost  string
	loggingDirHost string

	name       string
	hostPkgs   []string // mount to "/"
	targetPkgs []string // mount to sysroot
	output     string
	workdir    string
	sysroot    string
	category   string

	envs     *ds.BTreeMap[string, string]
	inputs   *ds.BTreeMap[string, string]
	symlinks [][2]string
	cmdCount int
}

// SetEnv implements [build.BuildContext].
func (b *bubbleWrapContext) SetEnv(name string, value string) {
	b.envs.Put(name, value)
}

// Symlink implements [build.BuildContext].
func (b *bubbleWrapContext) Symlink(target, linkName string) {
	b.symlinks = append(b.symlinks, [2]string{target, linkName})
}

// Input implements [build.BuildContext].
func (b *bubbleWrapContext) Input(path string) (string, error) {
	base := filepath.Base(path)
	if base == "/" || base == "." {
		b.logger.Error("Unsupported input path", "path", path, "base", base)
		return "", ErrUnsupportedInputPath
	}

	dst := base
	for i := 1; ; i++ {
		if _, ok := b.inputs.Get(dst); !ok {
			break
		}
		dst = base + "." + strconv.Itoa(i)
	}

	b.inputs.Put(dst, path)
	return dst, nil
}

// Output implements [build.BuildContext].
func (b *bubbleWrapContext) Output() string {
	return b.output
}

// JobServer implements [build.BuildContext].
func (b *bubbleWrapContext) JobServer() string {
	if b.executor.j == nil {
		return ""
	}
	return b.executor.j.path
}

// Run implements [build.BuildContext].
func (b *bubbleWrapContext) Run(command ...string) error {
	var args []string
	if len(command) == 0 {
		return errors.New("invalid command")
	}

	// bwrap passes every --overlay-src as part of the lowerdir= mount option,
	// which the kernel limits to a single page. Flatten the layers into one
	// cached directory instead of passing one argument per package.
	switch len(b.hostPkgs) {
	case 0:
	case 1:
		args = append(args, "--overlay-src", b.hostPkgs[0], "--tmp-overlay", "/")
	default:
		merged, err := b.executor.mergedRoot(b.hostPkgs)
		if err != nil {
			return fmt.Errorf("failed to merge host packages: %w", err)
		}
		args = append(args, "--overlay-src", merged, "--tmp-overlay", "/")
	}

	args = append(args,
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--dev", "/dev",
		// "--symlink", "/usr/bin", "/bin",
		// "--symlink", "/usr/lib", "/lib",
		// "--symlink", "/usr/lib64", "/lib64",
	)

	// Expose the JobServer fifo to the container. This must come after the
	// /tmp tmpfs is mounted, otherwise the fifo would be hidden by it.
	if j := b.executor.j; j != nil {
		args = append(args, "--bind", j.path, j.path)
	}

	for _, symlink := range b.symlinks {
		args = append(args, "--symlink", symlink[0], symlink[1])
	}

	switch len(b.targetPkgs) {
	case 0:
	case 1:
		args = append(args, "--ro-bind", b.targetPkgs[0], b.sysroot)
	default:
		merged, err := b.executor.mergedRoot(b.targetPkgs)
		if err != nil {
			return fmt.Errorf("failed to merge target packages: %w", err)
		}
		args = append(args, "--ro-bind", merged, b.sysroot)
	}

	args = append(args, "--bind", b.outputDirHost, b.output)
	args = append(args, "--bind", b.workingDirHost, b.workdir)

	// Expose files registered through [BuildContext.Input] inside the workdir.
	// This must come after /build is bound so the nested mounts apply.
	for dst, src := range b.inputs.AscendAll() {
		args = append(args, "--ro-bind", src, filepath.Join(b.workdir, dst))
	}

	args = append(args,
		"--unshare-all",
		"--clearenv",
		"--die-with-parent",
		"--new-session",
		"--cap-drop", "ALL",
		"--hostname", "build-host",
		"--chdir", b.workdir,
	)

	for name, value := range b.envs.AscendAll() {
		args = append(args, "--setenv", name, value)
	}

	args = append(args, "--")
	args = append(args, command...)

	// Create logging file
	b.cmdCount++
	logFilePath := filepath.Join(
		b.executor.targetDir,
		b.loggingDirHost,
		fmt.Sprintf("%02d-%s.log", b.cmdCount, filepath.Base(command[0])),
	)
	f, err := os.Create(logFilePath)
	if err != nil {
		return fmt.Errorf("failed to create log file %q: %w", logFilePath, err)
	}
	defer f.Close()

	cmd := exec.CommandContext(b.Context, "bwrap", args...)
	cmd.Dir = b.executor.targetDir
	cmd.Stdout = f
	cmd.Stderr = f
	b.logger.Debug("Prepared bwrap command-line", "command", cmd)

	b.logger.Info("Run command", "command", command)
	if err := cmd.Run(); err != nil {
		b.logger.Error("failed to execute command", "err", err, "log", logFilePath)
		return fmt.Errorf("failed to execute command: %w", err)
	}

	return nil
}

var _ build.BuildContext = (*bubbleWrapContext)(nil)

// mergedRoot returns a directory, relative to the executor's target dir, that
// contains the union of the given package trees.
//
// The trees are merged in the order given, with later entries taking
// precedence, which matches the priority bwrap gives to multiple
// --overlay-src arguments. The result is cached under ${TARGET}/merged, keyed by
// the ordered list of inputs, so it is built once per dependency set.
//
// The merged directory only hardlinks the package files; builds still run on an
// overlay of it, so writes are copied up and the packages stay untouched.
func (b *BubbleWrapExecutor) mergedRoot(pkgs []string) (string, error) {
	h := sha3.New256()
	for _, pkg := range pkgs {
		h.Write([]byte(pkg))
		h.Write([]byte{0})
	}

	name := fmt.Sprintf("%x", h.Sum(nil))
	rel := filepath.Join("merged", name)

	b.mergeLock.Lock()
	defer b.mergeLock.Unlock()

	if _, ok := b.merged[name]; ok {
		return rel, nil
	}

	dir := filepath.Join(b.targetDir, rel)
	if _, err := os.Stat(dir); err == nil {
		b.merged[name] = struct{}{}
		return rel, nil
	}

	b.logger.Debug("Merging package trees", "path", dir, "pkgs", len(pkgs))
	tmp := dir + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return "", err
	}
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", err
	}
	for _, pkg := range pkgs {
		if err := mergeTree(tmp, filepath.Join(b.targetDir, pkg)); err != nil {
			return "", fmt.Errorf("merge %s: %w", pkg, err)
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}

	b.merged[name] = struct{}{}
	return rel, nil
}

// mergeTree merges src into dst, with entries from src taking precedence over
// existing entries in dst.
func mergeTree(dst, src string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		srcInfo, err := entry.Info()
		if err != nil {
			return err
		}
		dstInfo, err := os.Lstat(dstPath)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			return err
		case dstInfo.IsDir() && srcInfo.IsDir():
			if err := mergeTree(dstPath, srcPath); err != nil {
				return err
			}
			continue
		default:
			if err := os.RemoveAll(dstPath); err != nil {
				return err
			}
		}

		if err := linkEntry(dstPath, srcPath, srcInfo); err != nil {
			return err
		}
	}
	return nil
}

// linkEntry recreates srcPath at dstPath, sharing file contents with a hardlink
// when the filesystem allows it.
func linkEntry(dstPath, srcPath string, info os.FileInfo) error {
	switch mode := info.Mode(); {
	case mode.IsDir():
		if err := os.MkdirAll(dstPath, mode.Perm()|0o700); err != nil {
			return err
		}
		return mergeTree(dstPath, srcPath)
	case mode&os.ModeSymlink != 0:
		target, err := os.Readlink(srcPath)
		if err != nil {
			return err
		}
		return os.Symlink(target, dstPath)
	case mode.IsRegular():
		if err := os.Link(srcPath, dstPath); err == nil {
			return nil
		}
		return copyFile(dstPath, srcPath, mode)
	default:
		// Device nodes, fifos and sockets cannot be recreated by an
		// unprivileged process; skip them.
		return nil
	}
}

func copyFile(dstPath, srcPath string, mode os.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

// cleanupDir make sure a directory is created and empty.
func cleanupDir(path string) error {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("failed to remove dir %s: %w", path, err)
		}
	}
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("failed to create dir %s: %w", path, err)
	}
	return nil
}
