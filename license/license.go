// Package license extracts and identifies license information from upstream
// source tarballs.
package license

import (
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
)

// Method records how a component's license expression was determined.
type Method string

const (
	MethodLicenseFile Method = "license-file"
	MethodReuse       Method = "reuse"
	MethodSourceScan  Method = "source-scan"
	MethodOverride    Method = "override"
)

// FileKind classifies a collected license-related file.
type FileKind string

const (
	FileLicense   FileKind = "license"
	FileNotice    FileKind = "notice"
	FileCopyright FileKind = "copyright"
)

// DetectorVersion is bumped whenever extraction or identification changes in
// a way that affects the resolved result. Cached results with a different
// version are ignored.
const DetectorVersion = 1

// SourceRef identifies the source tarball a component comes from.
type SourceRef struct {
	Filename string `json:"filename,omitempty"`
	URL      string `json:"url,omitempty"`
	SHA3     string `json:"sha3,omitempty"`
}

// File describes one license-related file collected from a source tarball.
type File struct {
	SourcePath string   `json:"source_path"`
	SHA3       string   `json:"sha3"`
	Size       int64    `json:"size"`
	Kind       FileKind `json:"kind,omitempty"`
}

// Component is a license-bearing upstream software unit.
//
// An empty Expression means the license could not be resolved.
type Component struct {
	Name       string    `json:"name"`
	Version    string    `json:"version"`
	Expression string    `json:"expression,omitempty"`
	Source     SourceRef `json:"source"`
	Files      []File    `json:"files,omitempty"`
	Method     Method    `json:"method,omitempty"`
	Reason     string    `json:"reason,omitempty"`
}

// Resolved reports whether the component has a determined license expression.
func (c Component) Resolved() bool { return strings.TrimSpace(c.Expression) != "" }

// Hint is a package-local license override.
type Hint struct {
	Expression string
	Reason     string
}

// MaterialFile is a collected license file together with its original bytes.
type MaterialFile struct {
	File
	Data []byte
}

// Detection is the result of scanning one source tarball. It is independent of
// the package name/version; those are attached when building a [Component].
type Detection struct {
	Expression string
	Method     Method
	Reason     string
	Files      []MaterialFile
}

// HashBytes returns the lowercase hexadecimal SHA3-256 digest of data.
func HashBytes(data []byte) string {
	sum := sha3.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashFile returns the lowercase hexadecimal SHA3-256 digest of a file.
func HashFile(filename string) (string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha3.New256()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SafeRelativePath validates a cleaned, slash-separated path that stays inside
// its base directory.
func SafeRelativePath(p string) (string, error) {
	p = path.Clean(strings.TrimPrefix(p, "./"))
	if p == "." || p == "/" || strings.HasPrefix(p, "../") || p == ".." {
		return "", fmt.Errorf("invalid relative path %q", p)
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return "", fmt.Errorf("invalid relative path %q", p)
	}
	return p, nil
}
