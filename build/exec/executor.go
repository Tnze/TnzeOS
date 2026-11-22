package exec

import (
	"context"
	"crypto/sha3"
	"errors"
	"fmt"
	"hash"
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

	deps := make([]<-chan struct{}, 0, 1+len(desc.BuildDeps)+len(desc.RuntimeDeps))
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
		var hashBuffer [32]byte
		for _, pkg := range desc.BuildDeps {
			desc := pkg.Descriptor()
			fullName := b.pkgOut(h, hashBuffer[:0], desc)
			hostPkgs = append(hostPkgs, filepath.Join(desc.Category.Name(), fullName))
		}
		for _, pkg := range desc.RuntimeDeps {
			desc := pkg.Descriptor()
			fullName := b.pkgOut(h, hashBuffer[:0], desc)
			targetPkgs = append(targetPkgs, filepath.Join(desc.Category.Name(), fullName))
		}

		outputHost := filepath.Join("tmp", fullName)
		workdirHost := filepath.Join("build", fullName)

		// Prepare tmp output dir at ${TARGET}/tmp/${name}
		fullTmpOutDir := filepath.Join(b.targetDir, outputHost)
		b.logger.Debug("Preparing tmp dir", "path", fullTmpOutDir)
		if _, err := os.Stat(fullTmpOutDir); !errors.Is(err, os.ErrNotExist) {
			if err := os.RemoveAll(fullTmpOutDir); err != nil {
				onerror(fmt.Errorf("failed to cleanup tmp output dir %s: %w", fullTmpOutDir, err))
				return
			}
		}
		if err := os.MkdirAll(fullTmpOutDir, 0755); err != nil {
			onerror(fmt.Errorf("failed to create tmp output dir %s: %w", fullTmpOutDir, err))
			return
		}

		// Prepare working dir at ${TARGET}/build/${name}
		fullWorkDir := filepath.Join(b.targetDir, workdirHost)
		b.logger.Debug("Preparing working dir", "path", fullWorkDir)
		if _, err := os.Stat(fullWorkDir); !errors.Is(err, os.ErrNotExist) {
			if err := os.RemoveAll(fullWorkDir); err != nil {
				onerror(fmt.Errorf("failed to cleanup working dir %s: %w", fullWorkDir, err))
				return
			}
		}
		if err := os.MkdirAll(fullWorkDir, 0755); err != nil {
			onerror(fmt.Errorf("failed to create working dir %s: %w", fullWorkDir, err))
			return
		}

		bctx := bubbleWrapContext{
			executor: b,
			Context:  ctx,
			logger:   b.logger.With("name", desc.Name, "version", desc.Version),

			workdirHost: workdirHost,
			outputHost:  outputHost,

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

		if err := os.Rename(fullTmpOutDir, fullOutputDir); err != nil {
			onerror(err)
			return
		}
	}()
	return ch
}

// pkgOut returns output path for pkg
func (b *BubbleWrapExecutor) pkgOut(h hash.Hash, hashBuffer []byte, desc *build.PkgDesc) string {
	h.Reset()
	desc.Hash(h)
	hash := [32]byte(h.Sum(hashBuffer))
	return fmt.Sprintf("%s-%s-%02x", desc.Name, desc.Version, hash)
}

var ErrUnsupportedInputPath = errors.New("UnsupportedInputPath")

type bubbleWrapContext struct {
	executor *BubbleWrapExecutor
	context.Context
	logger *slog.Logger

	workdirHost string
	outputHost  string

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

	if len(b.hostPkgs) > 0 {
		for _, path := range b.hostPkgs {
			args = append(args, "--overlay-src", path)
		}
		args = append(args, "--tmp-overlay", "/")
	}

	args = append(args,
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--dev", "/dev",
		"--symlink", "/usr/bin", "/bin",
		"--symlink", "/usr/lib", "/lib",
		"--symlink", "/usr/lib64", "/lib64",
	)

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

	args = append(args, "--bind", b.outputHost, b.output)
	args = append(args, "--bind", b.workdirHost, b.workdir)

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

	cmd := exec.CommandContext(b.Context, "bwrap", args...)
	cmd.Dir = b.executor.targetDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	b.logger.Debug("Prepared bwrap command-line", "command", cmd)

	b.logger.Info("Run command", "command", command)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to execute command: %w", err)
	}

	return nil
}

var _ build.BuildContext = (*bubbleWrapContext)(nil)
