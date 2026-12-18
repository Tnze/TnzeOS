package exec

import (
	"context"
	"crypto/sha3"
	"errors"
	"fmt"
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
}

func NewBubbleWrapExecutor(jobServer *JobServer, target string) *BubbleWrapExecutor {
	return &BubbleWrapExecutor{
		j:         jobServer,
		logger:    slog.Default(),
		targetDir: target,
		cache:     make(map[[32]byte]<-chan struct{}),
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

	fullName := fmt.Sprintf("%s-%s-%02x", desc.Name, desc.Version, hash)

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
		for pkgPath := range b.allPkgFullName(walkHostDeps, desc) {
			hostPkgs = append(hostPkgs, pkgPath)
		}
		for pkgPath := range b.allPkgFullName(walkSysrootDeps, desc) {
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

		// Prepare the root directory at ${TARGET}/tmp/${name}-root.
		rootHost := filepath.Join("tmp", fullName+"-root")
		fullRootDir := filepath.Join(b.targetDir, rootHost)
		b.logger.Debug("Preparing root dir", "path", fullRootDir)
		if err := cleanupDir(fullRootDir); err != nil {
			onerror(err)
			return
		}

		// Prepare the overlay upper and work dirs; the container root is always
		// an overlay on the merged root, so these are needed for every build.
		upperPath := filepath.Join(b.targetDir, "tmp", fullName+"-upper")
		workPath := filepath.Join(b.targetDir, "tmp", fullName+"-work")
		if err := cleanupDir(upperPath); err != nil {
			onerror(err)
			return
		}
		if err := cleanupDir(workPath); err != nil {
			onerror(err)
			return
		}

		// Merge the host packages into the root dir in a single `cp -al` call.
		sources := make([]string, 0, len(hostPkgs))
		for _, pkgPath := range hostPkgs {
			src := filepath.Join(b.targetDir, pkgPath)
			if _, err := os.Stat(src); err != nil {
				onerror(fmt.Errorf("host package %s not found: %w", pkgPath, err))
				return
			}
			sources = append(sources, src+"/.")
		}
		b.logger.Debug("Merging host packages into root", "sources", sources, "dst", fullRootDir)
		if err := mergeDir(sources, fullRootDir); err != nil {
			onerror(err)
			return
		}

		// The merged root has no /etc/ld.so.cache, so internalize the host's one
		// to let the container's dynamic linker resolve the host libraries.
		if err := internalizeLdSoCache(fullRootDir); err != nil {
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

			name:          fullName,
			rootHost:      rootHost,
			rootUpperHost: filepath.Join("tmp", fullName+"-upper"),
			rootWorkHost:  filepath.Join("tmp", fullName+"-work"),
			targetPkgs:    targetPkgs,
			output:        "/output",
			workdir:       "/build",
			sysroot:       "/sysroot",

			envs:   ds.NewBTreeMap[string, string](),
			inputs: ds.NewBTreeMap[string, string](),
		}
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

		if err := os.Rename(fullTmpOutDir, fullOutputDir); err != nil {
			onerror(err)
			return
		}
		// On failure this directory stays behind and is cleaned up at the start of
		// the next build of the same package.
		if err := os.RemoveAll(fullRootDir); err != nil {
			b.logger.Warn("Failed to remove root dir", "path", fullRootDir, "err", err)
		}
		if err := os.RemoveAll(upperPath); err != nil {
			b.logger.Warn("Failed to remove overlay upper dir", "path", upperPath, "err", err)
		}
		if err := os.RemoveAll(workPath); err != nil {
			b.logger.Warn("Failed to remove overlay work dir", "path", workPath, "err", err)
		}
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

var ErrUnsupportedInputPath = errors.New("UnsupportedInputPath")

type bubbleWrapContext struct {
	executor *BubbleWrapExecutor
	context.Context
	logger *slog.Logger

	workingDirHost string
	outputDirHost  string
	loggingDirHost string

	// rootHost is the host directory holding the merged build dependencies
	// (host toolchain and tools), relative to the executor's target directory.
	rootHost string

	name       string
	targetPkgs []string // mount to sysroot
	output     string
	workdir    string
	sysroot    string
	category   string

	envs     *ds.BTreeMap[string, string]
	inputs   *ds.BTreeMap[string, string]
	symlinks [][2]string
	cmdCount int

	// rootWritable and rootUpperHost/rootWorkHost are set by SetRootWritable.
	rootWritable  bool
	rootUpperHost string
	rootWorkHost  string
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
	if b.rootHost != "" {
		args = append(args, "--overlay-src", b.rootHost)
		args = append(args, "--overlay", b.rootUpperHost, b.rootWorkHost, "/")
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

	switch len(b.targetPkgs) {
	case 0:
	case 1:
		args = append(args, "--ro-bind", b.targetPkgs[0], b.sysroot)
	default:
		for _, path := range b.targetPkgs {
			args = append(args, "--overlay-src", path)
		}
		args = append(args, "--ro-overlay", b.sysroot)
	}

	args = append(args, "--bind", b.outputDirHost, b.output)
	args = append(args, "--bind", b.workingDirHost, b.workdir)

	// Expose files registered through [BuildContext.Input] inside the workdir.
	// This must come after /build is bound so the nested mounts apply.
	for dst, src := range b.inputs.AscendAll() {
		args = append(args, "--ro-bind", src, filepath.Join(b.workdir, dst))
	}

	// Remount the root read-only once all child mounts are in place; unless
	// the package asked for a writable root.
	if b.rootHost != "" && !b.rootWritable {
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

	cmd := exec.CommandContext(b.Context, "bwrap", args...)
	cmd.Dir = b.executor.targetDir
	cmd.Stdout = f
	cmd.Stderr = f
	b.logger.Debug("Prepared bwrap command-line", "command", cmd)

	b.logger.Info("Run command", "command", command)
	if err := cmd.Run(); err != nil {
		b.logger.Error("Failed to execute command", "err", err, "log", logFilePath)
		return fmt.Errorf("failed to execute command %v: %w", command, err)
	}

	return nil
}

var _ build.BuildContext = (*bubbleWrapContext)(nil)

// mergeDir hard-link-copies the contents of each source into dst. cp
// processes sources left to right, so files from later sources overwrite
// earlier ones. It uses `cp -al`, which links files instead of copying them:
// this is fast and uses almost no extra disk space, while still letting the
// build modify the root dir without touching the source packages
// (modifications break the link and affect only the copy).
//
// Each source should already carry the trailing "/." so that cp copies the
// contents of the source directory into dst rather than creating dst/<name>.
func mergeDir(sources []string, dst string) error {
	args := make([]string, 0, len(sources)+3)
	args = append(args, "-al")
	args = append(args, sources...)
	args = append(args, dst)
	cmd := exec.Command("cp", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("cp -al %v %s: %w: %s", sources, dst, err, out)
	}
	return nil
}

// copyFile copies src to dst, creating dst as a regular file.
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// internalizeLdSoCache copies the host's /etc/ld.so.cache into the merged
// build root, so the container's dynamic linker can resolve the host
// libraries. A host without the cache is fine. A plain copy is used instead of
// a hard link so that an in-container ldconfig run cannot modify the host file.
func internalizeLdSoCache(rootDir string) error {
	src := "/etc/ld.so.cache"
	if _, err := os.Stat(src); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to stat host %s: %w", src, err)
	}
	dst := filepath.Join(rootDir, "etc", "ld.so.cache")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("failed to create %s in build root: %w", filepath.Dir(dst), err)
	}
	if err := copyFile(src, dst); err != nil {
		return fmt.Errorf("failed to internalize %s into build root: %w", src, err)
	}
	return nil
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
