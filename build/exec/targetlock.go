package exec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const targetLockFileName = ".build.lock"

type targetLock struct {
	f *os.File
}

func lockTargetDir(dir string) (*targetLock, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create target dir %q: %w", dir, err)
	}
	lockPath := filepath.Join(dir, targetLockFileName)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to open target lock %q: %w", lockPath, err)
	}
	if err := lockFileExclusive(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("target directory %s is locked by another build: %w", dir, err)
	}
	return &targetLock{f: f}, nil
}

func (l *targetLock) Unlock() error {
	if l == nil || l.f == nil {
		return nil
	}
	errUnlock := unlockFile(l.f)
	errClose := l.f.Close()
	l.f = nil
	return errors.Join(errUnlock, errClose)
}
