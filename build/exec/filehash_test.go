package exec

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tnze/TnzeOS/build"
)

func TestTargetLock(t *testing.T) {
	dir := t.TempDir()

	l1, err := lockTargetDir(dir)
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	if _, err := lockTargetDir(dir); err == nil {
		t.Fatal("second lock on the same target directory succeeded")
	}
	if err := l1.Unlock(); err != nil {
		t.Fatalf("unlock: %v", err)
	}

	l2, err := lockTargetDir(dir)
	if err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
	if err := l2.Unlock(); err != nil {
		t.Fatalf("second unlock: %v", err)
	}
}

func TestFileHashCacheReuseAcrossRuns(t *testing.T) {
	dir := t.TempDir()
	hostPath := filepath.Join(dir, "dl", "a.tar")
	if err := os.MkdirAll(filepath.Dir(hostPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hostPath, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Unix(1700000000, 0)
	if err := os.Chtimes(hostPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	eval := func(ctx build.BuildContext) error {
		_, err := ctx.InputFile("dl/a.tar", "source")
		return err
	}
	newPkg := func() *fakePkg {
		return &fakePkg{name: "f", version: "1", eval: eval}
	}

	r1 := newResolver(dir)
	a, err := r1.resolve(newPkg())
	if err != nil {
		t.Fatal(err)
	}
	if err := r1.saveHashCache(); err != nil {
		t.Fatal(err)
	}

	cachePath := filepath.Join(dir, fileHashCacheFileName)
	raw, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read hash cache: %v", err)
	}
	var cache fileHashCacheFile
	if err := json.Unmarshal(raw, &cache); err != nil {
		t.Fatalf("parse hash cache: %v", err)
	}
	entry, ok := cache.Files["dl/a.tar"]
	if !ok {
		t.Fatal("cache has no entry for dl/a.tar")
	}
	if entry.Mtime != oldTime.UnixNano() || entry.Size != 2 || entry.SHA3 == "" {
		t.Fatalf("unexpected cache entry: %+v", entry)
	}

	// Same size and unchanged mtime: the recorded hash is trusted.
	if err := os.WriteFile(hostPath, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(hostPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	r2 := newResolver(dir)
	b, err := r2.resolve(newPkg())
	if err != nil {
		t.Fatal(err)
	}
	if a.fullDigest != b.fullDigest {
		t.Fatal("expected cached hash to be reused when mtime and size are unchanged")
	}

	// Updating mtime must force a recomputation.
	newTime := oldTime.Add(time.Second)
	if err := os.Chtimes(hostPath, newTime, newTime); err != nil {
		t.Fatal(err)
	}
	r3 := newResolver(dir)
	c, err := r3.resolve(newPkg())
	if err != nil {
		t.Fatal(err)
	}
	if a.fullDigest == c.fullDigest {
		t.Fatal("expected hash to be recomputed after mtime changed")
	}
}
