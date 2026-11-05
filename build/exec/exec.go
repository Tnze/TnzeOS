package exec

import (
	"context"
	"crypto/sha3"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/Tnze/TnzeOS/desc"
)

type Executor struct {
	out string

	completed     map[desc.TaskHash]<-chan struct{}
	completedLock sync.Mutex
}

func NewExecutor(out string) *Executor {
	return &Executor{
		out:       out,
		completed: make(map[desc.TaskHash]<-chan struct{}),
	}
}

func (e *Executor) Evaluate(ctx context.Context, jobServer *JobServer, task *desc.Task) error {
	ctx, cancel := context.WithCancelCause(ctx)
	select {
	case <-e.exec(ctx, jobServer, task, cancel):
	case <-ctx.Done():
	}
	return context.Cause(ctx)
}

func (e *Executor) exec(ctx context.Context, jobServer *JobServer, task *desc.Task, onerror context.CancelCauseFunc) <-chan struct{} {
	h := sha3.New256()
	task.Hash(h)
	hash := desc.TaskHash(h.Sum(nil))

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
		for _, dep := range task.Dependencies {
			deps = append(deps, e.exec(ctx, jobServer, dep, onerror))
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
		if err := jobServer.execute(task, hash, e.out); err != nil {
			onerror(fmt.Errorf("failed to run task %q: %w", task.Name, err))
		}
	}()
	return ch
}

func (j *JobServer) execute(task *desc.Task, hash desc.TaskHash, dir string) error {
	args := []string{
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--dev", "/dev",
	}
	overlays := make(map[string][]string)
	overlaysTmp := make(map[string][]string)

	for _, entry := range task.RootDir {
		switch entry.Type {
		case desc.RootDirEntryRO:
			args = append(args, "--ro-bind", entry.Src, entry.Dst)
		case desc.RootDirEntryTmp:
			args = append(args, "--tmpfs", entry.Dst)
		case desc.RootDirEntrySymLink:
			args = append(args, "--symlink", entry.Src, entry.Dst)
		case desc.RootDirEntryOverlay:
			overlays[entry.Dst] = append(overlays[entry.Dst], entry.Src)
		case desc.RootDirEntryTmpOverlay:
			overlaysTmp[entry.Dst] = append(overlays[entry.Dst], entry.Src)
		case desc.RootDirEntryOut:
			args = append(args, "--bind", entry.Src, entry.Dst)
		}
	}

	for dst, sources := range overlays {
		for _, src := range sources {
			args = append(args, "--overlay-src", src)
		}
		args = append(args, "--ro-overlay", dst)
	}
	for dst, sources := range overlaysTmp {
		for _, src := range sources {
			args = append(args, "--overlay-src", src)
		}
		args = append(args, "--tmp-overlay", dst)
	}

	outPath := task.Name + "-" + hash.ShortString()
	args = append(args, "--bind", filepath.Join("out", outPath), "/out")

	args = append(args, "--unshare-all", "--clearenv", "--die-with-parent", "--new-session")
	args = append(args, "--cap-drop", "ALL")
	args = append(args, "--hostname", "tnze-os-host")

	for key, val := range task.EnvVars {
		args = append(args, "--setenv", key, val)
	}

	args = append(args, "--bind", j.path, j.path)
	args = append(args, "--setenv", "MAKEFLAGS", "--jobserver-auth=fifo:"+j.path)

	args = append(args, "--")
	args = append(args, task.Command...)

	cmd := exec.Command("bwrap", args...)
	cmd.Dir = dir

	token, err := j.Decrease()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Join(dir, "out", outPath), 0o755); err != nil {
		return err
	}

	out, err := cmd.CombinedOutput()
	fmt.Print(string(out))

	if err != nil {
		return err
	}

	err = j.Increase(token)
	if err != nil {
		return err
	}

	return nil
}
