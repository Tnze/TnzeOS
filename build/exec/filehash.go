package exec

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const fileHashCacheFileName = ".file-hashes.json"

const fileHashCacheVersion = 1

type fileHashCacheFile struct {
	Version int                      `json:"version"`
	Files   map[string]fileHashEntry `json:"files"`
}

type fileHashEntry struct {
	Mtime int64  `json:"mtime"` // UnixNano
	Size  int64  `json:"size"`
	SHA3  string `json:"sha3_256"`
}

// fileHashCache persists SHA3-256 digests of host input files (such as source
// tarballs) across executor runs. Entries are keyed by path relative to the
// target directory and trusted while both mtime and size are unchanged.
type fileHashCache struct {
	path  string
	mu    sync.Mutex
	data  fileHashCacheFile
	dirty bool
}

func loadFileHashCache(targetDir string) *fileHashCache {
	c := &fileHashCache{
		path: filepath.Join(targetDir, fileHashCacheFileName),
		data: fileHashCacheFile{
			Version: fileHashCacheVersion,
			Files:   make(map[string]fileHashEntry),
		},
	}
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return c
	}
	var loaded fileHashCacheFile
	if err := json.Unmarshal(raw, &loaded); err != nil || loaded.Version != fileHashCacheVersion {
		return c
	}
	if loaded.Files == nil {
		loaded.Files = make(map[string]fileHashEntry)
	}
	c.data = loaded
	return c
}

func (c *fileHashCache) digest(rel, hostPath string, info os.FileInfo) ([32]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	mtime := info.ModTime().UnixNano()
	size := info.Size()
	if e, ok := c.data.Files[rel]; ok && e.Mtime == mtime && e.Size == size {
		if raw, err := hex.DecodeString(e.SHA3); err == nil && len(raw) == 32 {
			var out [32]byte
			copy(out[:], raw)
			return out, nil
		}
	}

	digest, err := hashFile(hostPath)
	if err != nil {
		return [32]byte{}, err
	}
	c.data.Files[rel] = fileHashEntry{
		Mtime: mtime,
		Size:  size,
		SHA3:  hex.EncodeToString(digest[:]),
	}
	c.dirty = true
	return digest, nil
}

func (c *fileHashCache) save() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.dirty {
		return nil
	}
	data, err := json.MarshalIndent(c.data, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal file hash cache: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create hash cache dir %q: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".file-hashes-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary hash cache: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write hash cache: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close hash cache: %w", err)
	}
	if err := os.Rename(tmpName, c.path); err != nil {
		return fmt.Errorf("rename hash cache: %w", err)
	}
	c.dirty = false
	return nil
}
