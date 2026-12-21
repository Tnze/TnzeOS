package exec

import (
	"context"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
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

	cache         map[[32]byte]<-chan struct{}
	cacheLock     sync.Mutex
	rootCache     map[[32]byte]<-chan struct{}
	rootCacheLock sync.Mutex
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

func (b *BubbleWrapExecutor) Build(ctx context.Context, target build.Pkg) error {
	var wg sync.WaitGroup
	ctx, onerror := context.WithCancelCause(ctx)
	ch := b.build(ctx, &wg, onerror, target)
	select {
	case <-ctx.Done():
	case <-ch:
	}
	wg.Wait()
	return context.Cause(ctx)
}

func (b *BubbleWrapExecutor) build(ctx context.Context, wg *sync.WaitGroup, onerror func(error), target build.Pkg) <-chan struct{} {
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

	if len(desc.Name) == 0 {
		close(ch)
		onerror(fmt.Errorf("package name must not empty: %T", target))
		return ch
	}

	fullName := build.FullNameDesc(desc)

	fullOutputDir := filepath.Join(b.targetDir, desc.Category.Name(), fullName)
	if _, err := os.Stat(fullOutputDir); err == nil {
		b.logger.Debug("Skip building package", "name", fullName)
		close(ch)
		return ch
	}

	deps := make([]<-chan struct{}, 0, 1+len(desc.BuildDeps)+len(desc.RuntimeDeps)+len(desc.SysrootDeps)+len(desc.InputDeps))
	for dep := range desc.Dependencies() {
		ch := b.build(ctx, wg, onerror, dep)
		deps = append(deps, ch)
	}

	wg.Go(func() {
		built := false
		defer close(ch)
		defer func() {
			if !built {
				// Never keep a failed build in the cache: the closed channel
				// alone would make a later request treat it as "already built".
				b.cacheLock.Lock()
				delete(b.cache, hash)
				b.cacheLock.Unlock()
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

		var hostPkgs, targetPkgs []string
		for pkgPath := range b.allPkgFullName(walkHostDeps, desc) {
			hostPkgs = append(hostPkgs, pkgPath)
		}
		for pkgPath := range b.allPkgFullName(walkSysrootDeps, desc) {
			targetPkgs = append(targetPkgs, pkgPath)
		}

		tmpDir := filepath.Join("tmp", fullName)
		workingDir := filepath.Join("build", fullName)
		loggingDir := filepath.Join("log", fullName)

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
		for _, subdir := range []string{"overlay-upper", "overlay-work"} {
			if err := os.Mkdir(filepath.Join(fullWorkDir, subdir), 0755); err != nil {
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
		b.logger.Info("Start building package", "name", fullName, "buildroot", buildrootDir, "sysroot", sysrootDir)

		bctx := bubbleWrapContext{
			executor: b,
			Context:  ctx,
			logger:   b.logger.With("name", desc.Name, "version", desc.Version),

			buildrootHost:  buildrootDir,
			sysrootHost:    sysrootDir,
			tmpDirHost:     tmpDir,
			workingDirHost: workingDir,
			loggingDirHost: loggingDir,

			name:    fullName,
			output:  "/output",
			workdir: "/build",
			sysroot: "/sysroot",

			envs:   ds.NewBTreeMap[string, string](),
			inputs: ds.NewBTreeMap[string, inputMount](),
		}

		bctx.SetEnv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")

		if err := target.Evaluate(&bctx); err != nil {
			if !errors.Is(err, context.Canceled) && ctx.Err() == nil {
				bctx.logger.Error("Failed to build package", "err", err)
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

		if err := os.RemoveAll(tmpDirHost); err != nil {
			b.logger.Warn("Failed to remove tmp dir", "path", tmpDirHost, "err", err)
		}

		built = true
		b.logger.Info("Build succeed", "name", fullName)
	})
	return ch
}

func walkHostDeps(desc *build.PkgDesc, yield func(*build.PkgDesc) bool) bool {
	for _, pkg := range desc.BuildDeps {
		desc := pkg.Descriptor()
		if !walkRuntimeDeps(desc, yield) {
			return false
		}
		if !yield(desc) {
			return false
		}
	}
	return true
}

func walkRuntimeDeps(desc *build.PkgDesc, yield func(*build.PkgDesc) bool) bool {
	for _, pkg := range desc.RuntimeDeps {
		desc := pkg.Descriptor()
		if !walkRuntimeDeps(desc, yield) {
			return false
		}
		if !yield(desc) {
			return false
		}
	}
	return true
}

func walkSysrootDeps(desc *build.PkgDesc, yield func(*build.PkgDesc) bool) bool {
	for _, pkg := range desc.SysrootDeps {
		dep := pkg.Descriptor()
		if !walkSysrootDeps(dep, yield) {
			return false
		}
		if !yield(dep) {
			return false
		}
	}
	// Runtime deps are mounted in the sysroot as well, together with their own
	// sysroot dependencies (e.g. the kernel headers of a libc).
	for _, pkg := range desc.RuntimeDeps {
		dep := pkg.Descriptor()
		if !walkSysrootDeps(dep, yield) {
			return false
		}
		if !yield(dep) {
			return false
		}
	}
	return true
}

func (b *BubbleWrapExecutor) allPkgFullName(
	walker func(
		desc *build.PkgDesc,
		yield func(*build.PkgDesc) bool,
	) bool,
	desc *build.PkgDesc,
) iter.Seq[string] {
	done := make(map[string]struct{})
	return func(yield func(string) bool) {
		walker(desc, func(d *build.PkgDesc) bool {
			fullName := build.FullNameDesc(d)
			if _, ok := done[fullName]; !ok {
				done[fullName] = struct{}{}
				if !yield(filepath.Join(d.Category.Name(), fullName)) {
					return false
				}
			}
			return true
		})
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
			path := filepath.Join(b.targetDir, pkgPath)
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

var ErrUnsupportedInputPath = errors.New("UnsupportedInputPath")

type inputMount struct {
	src      string
	writable bool
	index    int
}

type bubbleWrapContext struct {
	executor *BubbleWrapExecutor
	context.Context
	logger *slog.Logger

	buildrootHost  string
	sysrootHost    string
	tmpDirHost     string // contains output
	workingDirHost string
	loggingDirHost string

	inputCount int

	name    string
	output  string
	workdir string
	sysroot string

	envs     *ds.BTreeMap[string, string]
	inputs   *ds.BTreeMap[string, inputMount]
	symlinks [][2]string
	cmdCount int

	// rootWritable and rootUpperHost/rootWorkHost are set by SetRootWritable.
	rootWritable bool
}

// SetEnv implements [build.BuildContext].
func (b *bubbleWrapContext) SetEnv(name string, value string) {
	b.envs.Put(name, value)
}

// SetRootWritable implements [build.BuildContext].
func (b *bubbleWrapContext) SetRootWritable() error {
	b.rootWritable = true
	return nil
}

// Symlink implements [build.BuildContext].
func (b *bubbleWrapContext) Symlink(target, linkName string) {
	b.symlinks = append(b.symlinks, [2]string{target, linkName})
}

// Input implements [build.BuildContext].
func (b *bubbleWrapContext) Input(path, target string) (string, error) {
	return b.input(path, target, false)
}

// WritableInput implements [build.BuildContext].
func (b *bubbleWrapContext) WritableInput(path, target string) (string, error) {
	return b.input(path, target, true)
}

func (b *bubbleWrapContext) input(path, target string, writable bool) (string, error) {
	base := filepath.Base(target)
	if base == "/" || base == "." {
		b.logger.Error("Unsupported input path", "path", path, "target", target, "base", base)
		return "", ErrUnsupportedInputPath
	}

	// Absolute targets keep their path, relative ones are mounted below the
	// working directory. Deduplication appends ".1", ".2", ... to the last
	// element, so the directory structure stays intact.
	dst := target
	if !filepath.IsAbs(dst) {
		dst = filepath.Join(b.workdir, dst)
	}
	for i := 1; ; i++ {
		if _, ok := b.inputs.Get(dst); !ok {
			break
		}
		dst = filepath.Join(filepath.Dir(dst), base+"."+strconv.Itoa(i))
	}

	if writable {
		b.inputCount++
	}
	b.inputs.Put(dst, inputMount{src: path, writable: writable, index: b.inputCount})
	return dst, nil
}

// Output implements [build.BuildContext].
func (b *bubbleWrapContext) Output() string {
	return b.output
}

// WorkDir implements [build.BuildContext].
func (b *bubbleWrapContext) WorkDir() string {
	return b.workdir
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

	// The merged build dependencies are only ever used as an overlay lower
	// layer: they are hard-linked copies that must not be modified, so the
	// container root is an overlayfs on top of them and writes go to the upper
	// layer. The overlay is mounted read-write so the child mounts below can
	// create their mount points; unless the package asked for a writable root,
	// it is remounted read-only afterwards.
	if b.buildrootHost != "" {
		args = append(args, "--overlay-src", b.buildrootHost)
		args = append(args,
			"--overlay",
			filepath.Join(b.workingDirHost, "overlay-upper"),
			filepath.Join(b.workingDirHost, "overlay-work"),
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
	if j := b.executor.j; j != nil {
		args = append(args, "--bind", j.path, j.path)
	}

	for _, symlink := range b.symlinks {
		args = append(args, "--symlink", symlink[0], symlink[1])
	}

	// mount /sysroot
	args = append(args, "--ro-bind", b.sysrootHost, b.sysroot)

	args = append(args, "--bind", filepath.Join(b.tmpDirHost, "output"), b.output)
	args = append(args, "--bind", b.workingDirHost, b.workdir)

	// Expose files registered through [BuildContext.Input] inside the workdir.
	// This must come after /build is bound so the nested mounts apply.
	// Absolute targets are mounted as-is, relative ones are already resolved
	// against the workdir by Input.
	for dst, in := range b.inputs.AscendAll() {
		if !in.writable {
			args = append(args, "--ro-bind", in.src, dst)
			continue
		}
		upper := filepath.Join(b.workingDirHost, "input-upper-"+strconv.Itoa(in.index))
		work := filepath.Join(b.workingDirHost, "input-work-"+strconv.Itoa(in.index))
		if err := os.MkdirAll(filepath.Join(b.executor.targetDir, upper), 0755); err != nil {
			return fmt.Errorf("failed to create input upper dir %q: %w", upper, err)
		}
		if err := os.MkdirAll(filepath.Join(b.executor.targetDir, work), 0755); err != nil {
			return fmt.Errorf("failed to create input work dir %q: %w", work, err)
		}
		args = append(args, "--overlay-src", in.src)
		args = append(args, "--overlay", upper, work, dst)
	}

	// Remount the root read-only once all child mounts are in place; unless
	// the package asked for a writable root.
	if b.buildrootHost != "" && !b.rootWritable {
		args = append(args, "--remount-ro", "/")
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

	if _, err := fmt.Fprintln(f, command); err != nil {
		return fmt.Errorf("failed to write command line to log file: %w", err)
	}

	logWriter := limitedLogWriter{
		inner:     f,
		remaining: 1 * 1024 * 1024 * 1024, // 1 GiB
	}

	cmd := exec.CommandContext(b.Context, "bwrap", args...)
	cmd.Dir = b.executor.targetDir
	cmd.Stdout = &logWriter
	cmd.Stderr = &logWriter
	b.logger.Debug("Prepared bwrap command-line", "command", cmd)

	b.logger.Info("Run command", "command", command)
	if err := cmd.Run(); err != nil {
		b.logger.Error("Failed to execute command", "err", err, "log", logFilePath)
		return fmt.Errorf("failed to execute command %v: %w", command, err)
	}

	return nil
}

var _ build.BuildContext = (*bubbleWrapContext)(nil)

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
