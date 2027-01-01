package license

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheRoundTripAndTamper(t *testing.T) {
	cache := NewCache(t.TempDir())
	content := []byte(mitText)
	d := &Detection{
		Expression: "MIT",
		Method:     MethodLicenseFile,
		Files: []MaterialFile{{
			SourcePath: "LICENSE",
			SHA3:       HashBytes(content),
			Size:       int64(len(content)),
			Kind:       FileLicense,
			Data:       content,
		}},
	}
	const hash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := cache.Save(hash, d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok, err := cache.Load(hash)
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if got.Expression != d.Expression || len(got.Files) != 1 || string(got.Files[0].Data) != string(content) {
		t.Fatalf("unexpected cached detection: %+v", got)
	}

	// Tampering with a cached license file must be detected.
	path := filepath.Join(cache.dir, hash, "files", "LICENSE")
	if err := os.WriteFile(path, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cache.Load(hash); err == nil {
		t.Fatal("expected tampered cache load to fail")
	}

	if _, ok, err := cache.Load("missing"); err != nil || ok {
		t.Fatalf("missing entry: ok=%v err=%v", ok, err)
	}
}
