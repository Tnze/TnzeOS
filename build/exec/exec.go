package exec

import (
	"context"
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"iter"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/Tnze/TnzeOS/build"
)

type Executor struct {
	out string

	completed     map[[32]byte]<-chan struct{}
	completedLock sync.Mutex
}

func NewExecutor(out string) *Executor {
	return &Executor{
		out:       out,
		completed: make(map[[32]byte]<-chan struct{}),
	}
}

func (e *Executor) Evaluate(ctx context.Context, jobServer *JobServer, task build.Task) error {
	ctx, cancel := context.WithCancelCause(ctx)
	select {
	case <-e.exec(ctx, jobServer, task, cancel):
	case <-ctx.Done():
	}
	return context.Cause(ctx)
}

func (e *Executor) exec(ctx context.Context, jobServer *JobServer, task build.Task, onerror context.CancelCauseFunc) <-chan struct{} {
	h := sha3.New256()
	task.Hash(h)
	hash := [32]byte(h.Sum(nil))

	e.completedLock.Lock()
	if ch, ok := e.completed[hash]; ok {
		e.completedLock.Unlock()
		return ch
	}

	ch := make(chan struct{})
	e.completed[hash] = ch
	e.completedLock.Unlock()

	go func() {
		defer close(ch)
		// Build dependencies
		var deps []<-chan struct{}
		for _, depPkg := range task.Deps() {
			if task := depPkg.Task(); task != nil {
				deps = append(deps, e.exec(ctx, jobServer, task, onerror))
			}
		}
		for _, depPkg := range task.HostDeps() {
			if task := depPkg.Task(); task != nil {
				deps = append(deps, e.exec(ctx, jobServer, task, onerror))
			}
		}
		for _, depPkgs := range task.ExtraDeps() {
			for _, depPkg := range depPkgs {
				if task := depPkg.Task(); task != nil {
					deps = append(deps, e.exec(ctx, jobServer, task, onerror))
				}
			}
		}

		// Waiting dependencies built
		for i := range deps {
			select {
			case <-deps[i]:
			case <-ctx.Done():
				return
			}
		}

		// Run this task
		if err := e.execute(jobServer, task, hash, e.out); err != nil {
			onerror(fmt.Errorf("failed to run task %q: %w", task.Name(), err))
		}
	}()
	return ch
}

func (e *Executor) execute(j *JobServer, task build.Task, hash [32]byte, dir string) error {
	logger := slog.With("task", task.Name())

	// We run building in tmp/<pkg-out>
	// And then only when successful, move it to out/<pkg-out>
	// If out/<pkg-out> already exist, skip the task
	pkgOut := task.Name() + "-" + hex.EncodeToString(hash[:])
	outPath := filepath.Join(dir, "out", pkgOut)
	if stat, err := os.Stat(outPath); err == nil {
		logger.Debug("Skipping task, output exist", "name", stat.Name())
		return nil
	}
	tmpPath := filepath.Join(dir, "tmp", pkgOut)
	buildPath := filepath.Join(dir, "build", pkgOut)

	args := []string{
		"--unshare-all",
		"--clearenv",
		"--new-session",
		"--die-with-parent",
		"--cap-drop", "ALL",

		// PATH
		"--setenv", "PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"--setenv", "LD_LIBRARY_PATH", "/usr/lib64:/usr/lib",
	}

	// Host Environments
	host := task.HostBuilder()
	h := sha3.New256()
	hostPkgs := newPkgSummary()
	hostPkgs.add(h, host.Pkgs())
	hostPkgs.add(h, slices.Values(task.HostDeps()))

	for hostPkg := range hostPkgs.all() {
		args = append(args, "--overlay-src", hostPkg.Path())
	}
	args = append(args, "--tmp-overlay", "/")

	for path, dst := range host.Symlinks() {
		args = append(args, "--symlink", path, dst)
	}

	// Basic memory fs
	args = append(args,
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--dev", "/dev",
	)

	// JobServer
	args = append(args,
		"--bind", j.path, j.path,
		"--setenv", "MAKEFLAGS", "--jobserver-auth=fifo:"+j.path,
	)

	// Sysroot
	if deps := task.Deps(); len(deps) > 0 {
		depPkgs := newPkgSummary()
		depPkgs.add(h, slices.Values(task.Deps()))

		for depPkg := range depPkgs.all() {
			args = append(args, "--overlay-src", depPkg.Path())
		}
		args = append(args, "--tmp-overlay", "/sysroot")
	}

	// Bind /source
	if src := task.Source(); src != nil {
		args = append(args, "--ro-bind", src.Path(), "/source")
	}

	// Bind /output
	args = append(args, "--bind", filepath.Join("tmp", pkgOut), "/output")

	// Bind /build
	args = append(args,
		"--bind", filepath.Join("build", pkgOut), "/build",
		"--chdir", "/build",
	)

	// Bind extra paths
	for path, pkgs := range task.ExtraDeps() {
		if len(pkgs) > 1 {
			for _, pkg := range pkgs {
				args = append(args, "--overlay-src", pkg.Path())
			}
			args = append(args, "--ro-overlay", path)
		} else {
			args = append(args, "--ro-bind", pkgs[0].Path(), path)
		}
	}

	logger.Debug("Task arguments prepared", "args", args)

	// Prepare tmp/<pkg-out>
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		logger.Warn("Temp path already exist, deleting it", "path", tmpPath)
		if err := os.RemoveAll(tmpPath); err != nil {
			return fmt.Errorf("failed to remove %q: %w", tmpPath, err)
		}
	}

	logger.Info("Making temp output dir", "path", tmpPath)
	if err := os.MkdirAll(tmpPath, 0o755); err != nil {
		return fmt.Errorf("failed to mkdir %q: %q", tmpPath, err)
	}

	// Prepare build/<pkg-out>
	if _, err := os.Stat(buildPath); !os.IsNotExist(err) {
		logger.Warn("Build path already exist, deleting it", "path", buildPath)
		if err := os.RemoveAll(buildPath); err != nil {
			return fmt.Errorf("failed to clean build path %q: %w", buildPath, err)
		}
	}

	logger.Info("Making building dir", "path", buildPath)
	if err := os.MkdirAll(buildPath, 0o755); err != nil {
		return fmt.Errorf("failed to mkdir %q: %q", buildPath, err)
	}

	// Prepare task logs
	taskLogPath := filepath.Join(dir, "log", pkgOut)
	if _, err := os.Stat(taskLogPath); !os.IsNotExist(err) {
		logger.Warn("Task log path already exist, deleting it", "path", taskLogPath)
		if err := os.RemoveAll(taskLogPath); err != nil {
			return fmt.Errorf("failed to clean log path %q: %w", taskLogPath, err)
		}
	}
	if err := os.MkdirAll(taskLogPath, 0o755); err != nil {
		return fmt.Errorf("failed to mkdir %q: %w", taskLogPath, err)
	}

	logger.Info("Executing task")

	// Command
	for i, command := range task.Commands() {
		args := append(args, "--")
		args = append(args, command...)
		logger.Info("Executing task command", "cmd", command)

		logPath := filepath.Join(taskLogPath, strconv.Itoa(i)+".log")
		if err := executeCommand(j, "bwrap", args, dir, logPath); err != nil {
			logger.Error("Command failed", "cmdline", command, "dir", buildPath, "log", taskLogPath)
			return err
		}
	}

	// Move tmp/<pkg-out> to out/<pkg-out>
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
		return fmt.Errorf("failed to create output dir: %w", err)
	}
	logger.Info("Moving output dir", "src", tmpPath, "dst", outPath)
	if err := os.Rename(tmpPath, outPath); err != nil {
		return fmt.Errorf("failed to move %q to %q: %w", tmpPath, outPath, err)
	}

	logger.Info("Task successfully finished", "out", outPath)
	return nil
}

func executeCommand(j *JobServer, command string, args []string, workDir, logPath string) error {
	taskLogFile, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("failed to create log file %q: %w", logPath, err)
	}
	defer taskLogFile.Close()

	cmd := exec.Command(command, args...)
	cmd.Dir = workDir
	cmd.Stdout = taskLogFile
	cmd.Stderr = taskLogFile

	token, err := j.Decrease()
	if err != nil {
		return err
	}

	err = cmd.Run()
	if err != nil {
		_ = j.Increase(token)
		return err
	}

	err = j.Increase(token)
	if err != nil {
		return err
	}

	return nil
}

type pkgSummary struct {
	hashes map[[32]byte]build.Pkg
	pkgs   []build.Pkg
}

func newPkgSummary() *pkgSummary {
	return &pkgSummary{
		hashes: make(map[[32]byte]build.Pkg),
	}
}

func (p *pkgSummary) add(h *sha3.SHA3, pkgs iter.Seq[build.Pkg]) {
	for pkg := range pkgs {
		pkg.Hash(h)
		hash := [32]byte(h.Sum(nil))
		h.Reset()

		if _, ok := p.hashes[hash]; ok {
			continue
		}

		p.hashes[hash] = pkg
		p.pkgs = append(p.pkgs, pkg)
		p.add(h, slices.Values(pkg.Deps()))
	}
}

func (p *pkgSummary) all() iter.Seq[build.Pkg] {
	return slices.Values(p.pkgs)
}
