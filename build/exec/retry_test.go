package exec

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const sampleOverlayBusyLine = "bwrap: Can't make overlay mount on (null) with options upperdir=/proc/self/fd/6,workdir=/proc/self/fd/9,lowerdir=/proc/self/fd/10,userxattr: Device or resource busy"

func writeLogFile(t *testing.T, header, tail string) (string, int64) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "cmd.log")
	content := header + "\n" + tail
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return logPath, int64(len(header) + 1)
}

func TestOverlayMountBusyLog(t *testing.T) {
	tests := []struct {
		name string
		tail string
		want bool
	}{
		{
			name: "exact bwrap line",
			tail: sampleOverlayBusyLine + "\n",
			want: true,
		},
		{
			name: "without prefix",
			tail: "Can't make overlay mount on /build/source with options upperdir=x,workdir=y: busy",
			want: true,
		},
		{
			name: "localized strerror tail",
			tail: "bwrap: Can't make overlay mount on /build/source with options upperdir=x,workdir=y: 设备或资源忙",
			want: true,
		},
		{
			name: "extra output line",
			tail: "warning\n" + sampleOverlayBusyLine,
			want: false,
		},
		{
			name: "other bwrap error",
			tail: "bwrap: Can't open overlay workdir /tmp/x",
			want: false,
		},
		{
			name: "empty tail",
			tail: "",
			want: false,
		},
		{
			name: "too large tail",
			tail: strings.Repeat("x", maxOverlayMountErrBytes+1),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath, headerLen := writeLogFile(t, "[make -C /build/source install]", tt.tail)
			if got := overlayMountBusyLog(logPath, headerLen); got != tt.want {
				t.Fatalf("overlayMountBusyLog() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOverlayMountBusyHeaderSkipped(t *testing.T) {
	// The command line header itself may happen to contain the error text;
	// detection must only look at output written after the header.
	logPath, headerLen := writeLogFile(t, "[echo "+sampleOverlayBusyLine+"]", "")
	if overlayMountBusyLog(logPath, headerLen) {
		t.Fatal("header content was treated as bwrap output")
	}
}

func runExitError(t *testing.T, code int) error {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestRetryHelperProcess$")
	cmd.Env = append(os.Environ(), "TNZE_TEST_EXIT_CODE="+strconv.Itoa(code))
	err := cmd.Run()
	if err == nil {
		t.Fatal("helper process unexpectedly succeeded")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("helper error is not *exec.ExitError: %v", err)
	}
	return err
}

func TestRetryHelperProcess(t *testing.T) {
	v := os.Getenv("TNZE_TEST_EXIT_CODE")
	if v == "" {
		return
	}
	code, err := strconv.Atoi(v)
	if err != nil {
		os.Exit(2)
	}
	os.Exit(code)
}

func TestIsOverlayMountBusyExitStatus(t *testing.T) {
	logPath, headerLen := writeLogFile(t, "[make install]", sampleOverlayBusyLine+"\n")

	if !isOverlayMountBusy(runExitError(t, 1), logPath, headerLen) {
		t.Fatal("exit status 1 with overlay mount error should be retryable")
	}
	if isOverlayMountBusy(runExitError(t, 2), logPath, headerLen) {
		t.Fatal("exit status 2 should not be retryable")
	}
	if isOverlayMountBusy(errors.New("boom"), logPath, headerLen) {
		t.Fatal("non-exit error should not be retryable")
	}
}

func TestOverlayRetryDelay(t *testing.T) {
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{1, 10 * time.Millisecond},
		{2, 20 * time.Millisecond},
		{3, 40 * time.Millisecond},
		{4, 80 * time.Millisecond},
		{5, 160 * time.Millisecond},
		{6, 320 * time.Millisecond},
		{7, 500 * time.Millisecond},
		{10, 500 * time.Millisecond},
		{100, 500 * time.Millisecond},
	}
	for _, tt := range tests {
		if got := overlayRetryDelay(tt.attempt); got != tt.want {
			t.Errorf("overlayRetryDelay(%d) = %v, want %v", tt.attempt, got, tt.want)
		}
	}
}

func TestWaitForRetryCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if waitForRetry(ctx, time.Hour) {
		t.Fatal("waitForRetry returned true for canceled context")
	}
}
