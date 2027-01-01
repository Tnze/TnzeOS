package license

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Cache stores extracted license evidence under
// ${TARGET}/meta/licenses, outside package output directories.
type Cache struct {
	dir string
}

func NewCache(targetDir string) *Cache {
	return &Cache{dir: filepath.Join(targetDir, "meta", "licenses")}
}

type cacheEvidence struct {
	DetectorVersion int    `json:"detector_version"`
	Expression      string `json:"expression,omitempty"`
	Method          Method `json:"method,omitempty"`
	Reason          string `json:"reason,omitempty"`
	Files           []File `json:"files,omitempty"`
}

func (c *Cache) entryDir(sha3 string) string {
	return filepath.Join(c.dir, sha3)
}

// Load returns the cached detection for a source tarball hash.
func (c *Cache) Load(sha3 string) (*Detection, bool, error) {
	if sha3 == "" {
		return nil, false, nil
	}
	entry := c.entryDir(sha3)
	data, err := os.ReadFile(filepath.Join(entry, "evidence.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read license evidence: %w", err)
	}
	var ev cacheEvidence
	if err := json.Unmarshal(data, &ev); err != nil {
		return nil, false, fmt.Errorf("parse license evidence: %w", err)
	}
	if ev.DetectorVersion != DetectorVersion {
		return nil, false, nil
	}
	d := &Detection{
		Expression: ev.Expression,
		Method:     ev.Method,
		Reason:     ev.Reason,
	}
	for _, f := range ev.Files {
		rel, err := SafeRelativePath(f.SourcePath)
		if err != nil {
			return nil, false, err
		}
		content, err := os.ReadFile(filepath.Join(entry, "files", filepath.FromSlash(rel)))
		if err != nil {
			return nil, false, fmt.Errorf("read cached license file %s: %w", f.SourcePath, err)
		}
		if got := HashBytes(content); got != f.SHA3 {
			return nil, false, fmt.Errorf("cached license file %s hash mismatch: want %s, got %s", f.SourcePath, f.SHA3, got)
		}
		d.Files = append(d.Files, MaterialFile{File: f, Data: content})
	}
	return d, true, nil
}

// Save writes the detection for a source tarball hash.
func (c *Cache) Save(sha3 string, d *Detection) error {
	if sha3 == "" {
		return errors.New("empty tarball hash")
	}
	entry := c.entryDir(sha3)
	if err := os.MkdirAll(filepath.Join(entry, "files"), 0o755); err != nil {
		return fmt.Errorf("create license cache: %w", err)
	}

	files := append([]MaterialFile(nil), d.Files...)
	sort.Slice(files, func(i, j int) bool {
		return files[i].SourcePath < files[j].SourcePath
	})

	fileRecords := make([]File, 0, len(files))
	for _, f := range files {
		rel, err := SafeRelativePath(f.SourcePath)
		if err != nil {
			return err
		}
		if got := HashBytes(f.Data); got != f.SHA3 {
			return fmt.Errorf("license file %s hash mismatch: want %s, got %s", f.SourcePath, f.SHA3, got)
		}
		path := filepath.Join(entry, "files", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("create license file dir: %w", err)
		}
		if err := writeFileAtomic(path, f.Data); err != nil {
			return err
		}
		rec := f.File
		rec.SourcePath = rel
		fileRecords = append(fileRecords, rec)
	}

	ev := cacheEvidence{
		DetectorVersion: DetectorVersion,
		Expression:      d.Expression,
		Method:          d.Method,
		Reason:          d.Reason,
		Files:           fileRecords,
	}
	data, err := json.MarshalIndent(ev, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal license evidence: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomic(filepath.Join(entry, "evidence.json"), data); err != nil {
		return err
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("rename %s: %w", path, err)
	}
	return nil
}

// ComponentFromDetection attaches source identity to a detection result.
func ComponentFromDetection(name, version string, src SourceRef, d *Detection) Component {
	c := Component{
		Name:       name,
		Version:    version,
		Expression: d.Expression,
		Source:     src,
		Method:     d.Method,
		Reason:     d.Reason,
	}
	for _, f := range d.Files {
		c.Files = append(c.Files, f.File)
	}
	if c.Expression != "" {
		c.Expression = NormalizeExpression(c.Expression)
	}
	return c
}

// ApplyHint applies a package-local license override to a detection result.
func ApplyHint(d *Detection, hint *Hint) (*Detection, error) {
	if hint == nil {
		return d, nil
	}
	expr := NormalizeExpression(hint.Expression)
	if expr == "" {
		return nil, errors.New("license hint has empty expression")
	}
	if err := ValidateExpression(expr); err != nil {
		return nil, err
	}
	if hint.Reason == "" {
		return nil, errors.New("license hint must include a reason")
	}
	out := *d
	out.Expression = expr
	out.Method = MethodOverride
	out.Reason = hint.Reason
	return &out, nil
}
