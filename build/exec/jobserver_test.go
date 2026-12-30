package exec

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestJobServerPath(t *testing.T) {
	tests := []struct {
		name     string
		makeflag string
		wantPath string
		wantOK   bool
		wantErr  bool
	}{
		{
			name:     "missing",
			makeflag: " -j4",
		},
		{
			name:     "fifo",
			makeflag: " -j4 --jobserver-auth=fifo:/tmp/GMfifo1",
			wantPath: "/tmp/GMfifo1",
			wantOK:   true,
		},
		{
			name:     "fifo only",
			makeflag: "--jobserver-auth=fifo:/tmp/GMfifo2",
			wantPath: "/tmp/GMfifo2",
			wantOK:   true,
		},
		{
			name:     "empty fifo path",
			makeflag: "--jobserver-auth=fifo:",
			wantErr:  true,
		},
		{
			name:     "unsupported auth",
			makeflag: "--jobserver-auth=3,4",
			wantErr:  true,
		},
		{
			name:     "unsupported fds",
			makeflag: "--jobserver-fds=3,4",
			wantErr:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, ok, err := jobServerPath(tt.makeflag)
			if (err != nil) != tt.wantErr {
				t.Fatalf("jobServerPath(%q) error = %v, wantErr %v", tt.makeflag, err, tt.wantErr)
			}
			if path != tt.wantPath || ok != tt.wantOK {
				t.Fatalf("jobServerPath(%q) = (%q, %v), want (%q, %v)", tt.makeflag, path, ok, tt.wantPath, tt.wantOK)
			}
		})
	}
}

func TestJobServerClientCloseKeepsFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobserver")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	client, err := NewJobServerClient(path)
	if err != nil {
		t.Fatalf("NewJobServerClient: %v", err)
	}
	if err := client.Increase('+'); err != nil {
		t.Fatalf("Increase: %v", err)
	}
	if token, err := client.Decrease(); err != nil {
		t.Fatalf("Decrease: %v", err)
	} else if token != '+' {
		t.Fatalf("token = %q, want '+'", token)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("client Close removed the fifo: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove fifo: %v", err)
	}
}

func TestJobServerCloseRemovesFIFO(t *testing.T) {
	server, err := NewJobServer()
	if err != nil {
		t.Fatalf("NewJobServer: %v", err)
	}
	path := server.path
	if err := server.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("server Close kept the fifo: %v", err)
	}
}
