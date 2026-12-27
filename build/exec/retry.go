package exec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// maxOverlayMountErrBytes bounds how much output after the command line
	// header we are willing to read to recognize a bwrap overlay mount
	// failure. A failed mount happens before the command runs, so the log is
	// tiny; larger logs cannot be a mount failure before execution.
	maxOverlayMountErrBytes = 8 * 1024

	overlayRetryInitialDelay = 10 * time.Millisecond
	overlayRetryMaxDelay     = 500 * time.Millisecond
	overlayRetryMaxElapsed   = 10 * time.Second
	overlayRetryMaxAttempts  = 20
)

// isOverlayMountBusy reports whether a failed bwrap invocation failed during
// overlay setup because the previous mount of the same upper/work directories
// is still being torn down by the kernel.
//
// We only retry when the command did not run: bwrap exited with status 1 and
// the log after the command line header contains exactly one bwrap overlay
// mount error line.
func isOverlayMountBusy(err error, logFilePath string, headerLen int64) bool {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		return false
	}
	return overlayMountBusyLog(logFilePath, headerLen)
}

func overlayMountBusyLog(logFilePath string, headerLen int64) bool {
	f, err := os.Open(logFilePath)
	if err != nil {
		return false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	tailSize := info.Size() - headerLen
	if tailSize <= 0 || tailSize > maxOverlayMountErrBytes {
		return false
	}

	tail := make([]byte, tailSize)
	if _, err := f.ReadAt(tail, headerLen); err != nil {
		return false
	}
	return looksLikeOverlayMountBusy(string(tail))
}

func looksLikeOverlayMountBusy(output string) bool {
	line := strings.TrimSpace(output)
	if line == "" || strings.ContainsAny(line, "\r\n") {
		return false
	}
	line = strings.TrimPrefix(line, "bwrap: ")
	return strings.HasPrefix(line, "Can't make overlay mount on ") &&
		strings.Contains(line, " with options ") &&
		strings.Contains(line, "upperdir=") &&
		strings.Contains(line, "workdir=")
}

func overlayRetryDelay(attempt int) time.Duration {
	delay := overlayRetryInitialDelay
	for i := 1; i < attempt && delay < overlayRetryMaxDelay; i++ {
		delay *= 2
	}
	if delay > overlayRetryMaxDelay {
		delay = overlayRetryMaxDelay
	}
	return delay
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
