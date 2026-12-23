package registries

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// defaultGNUMirror is the upstream GNU FTP server, served over HTTPS.
const defaultGNUMirror = "https://ftp.gnu.org/"

// treePath is the pre-built full directory tree of the GNU FTP server.
// Fetching and parsing this single snapshot is far cheaper than walking
// every package directory with individual HTTP requests.
const treePath = "pub/tree.json.gz"

// GNU is a Registry for the GNU FTP server (https://ftp.gnu.org/gnu/).
//
// GNU packages need no declaration: Discover downloads the pre-built
// directory tree snapshot (pub/tree.json.gz), which lists every file on the
// server, and enumerates all packages and versions from it in one request.
type GNU struct {
	mirror string
	client *http.Client
}

// GNUOption configures a GNU registry instance. The zero value uses the
// default upstream mirror and an HTTP client assembled from the environment.
type GNUOption struct {
	// Mirror overrides the upstream base address (a trailing "/" is added
	// when missing).
	Mirror string

	// Timeout bounds each Discover call. Zero means no timeout.
	Timeout time.Duration

	// Client overrides the HTTP client, e.g. one already configured by the
	// caller. When nil, NewHTTPClient assembles one from the environment.
	Client *http.Client
}

// NewGNU creates a GNU registry instance.
func NewGNU(opt GNUOption) *GNU {
	client := opt.Client
	if client == nil {
		client = NewHTTPClient(opt.Timeout)
	}
	return &GNU{mirror: normalizeMirror(opt.Mirror), client: client}
}

// NewGNUFromClient creates a GNU registry instance sharing an existing HTTP
// client, for callers that assemble network parameters themselves.
func NewGNUFromClient(mirror string, client *http.Client) *GNU {
	return &GNU{mirror: normalizeMirror(mirror), client: client}
}

func normalizeMirror(mirror string) string {
	if mirror == "" {
		mirror = defaultGNUMirror
	}
	if !strings.HasSuffix(mirror, "/") {
		mirror += "/"
	}
	return mirror
}

// Name implements Registry.
func (g *GNU) Name() string { return "gnu" }

// treeFile is one entry of the GNU FTP directory tree snapshot. Directories
// carry their children in Contents, recursively.
type treeFile struct {
	Type     string     `json:"type"` // "file", "directory" or "link"
	Name     string     `json:"name"`
	Size     int64      `json:"size"`
	Time     string     `json:"time"` // Unix seconds, as a decimal string
	Contents []treeFile `json:"contents"`
}

// walkTree calls fn for every entry of the snapshot, depth-first.
func walkTree(files []treeFile, fn func(*treeFile)) {
	for i := range files {
		fn(&files[i])
		if len(files[i].Contents) > 0 {
			walkTree(files[i].Contents, fn)
		}
	}
}

// tarballRe captures the version out of "<pkg>-<version>.tar.<ext>". The
// package prefix is non-greedy and anchored at the start, so the captured
// group holds only the version (e.g. "5.2" out of "bash-5.2.tar.gz"), and
// companion tarballs with a different prefix ("readline-7.0.tar.gz") are
// caught by the version check below.
var tarballRe = regexp.MustCompile(`^(?P<pkg>[^-]+)-(?P<version>.+)\.tar\.(?:gz|bz2|xz|lz|zst|Z)$`)

// versionRe requires the version to start with a digit and to contain only
// digits, dots, hyphens, plus signs, and letters. This accepts versions like
// "5.3", "2.42.4", "4.4-beta" and "5.3-rc2", while rejecting companion
// tarballs such as "glibc-ports-2.15.tar.xz" (captured version "ports-2.15"
// starts with a letter).
var versionRe = regexp.MustCompile(`^[0-9][0-9a-zA-Z.+-]*$`)

// Discover implements Registry. It downloads the directory tree snapshot in
// a single request and enumerates every package directory under /gnu/.
//
// Directories that yield no recognizable release tarball are skipped: some
// hold only documents, and a few package tarballs use a file name that
// differs from the directory name.
func (g *GNU) Discover(ctx context.Context) ([]Package, error) {
	tree, err := g.fetchTree(ctx)
	if err != nil {
		return nil, err
	}

	var root *treeFile
	walkTree(tree, func(f *treeFile) {
		if root == nil && f.Type == "directory" && f.Name == "gnu" {
			root = f
		}
	})
	if root == nil {
		return nil, fmt.Errorf("gnu: %s has no \"gnu\" directory", g.mirror+treePath)
	}

	pkgs := make([]Package, 0, len(root.Contents))
	for i := range root.Contents {
		dir := &root.Contents[i]
		if dir.Type != "directory" {
			continue
		}
		if pkg, ok := g.parsePackage(dir); ok {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs, nil
}

// fetchTree downloads and decompresses the directory tree snapshot.
func (g *GNU) fetchTree(ctx context.Context) ([]treeFile, error) {
	target := g.mirror + treePath

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("gnu: build request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)

	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gnu: fetch %s: %w", target, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gnu: fetch %s: %s", target, resp.Status)
	}

	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gnu: decompress %s: %w", target, err)
	}
	defer zr.Close()

	var tree []treeFile
	if err := json.NewDecoder(zr).Decode(&tree); err != nil {
		return nil, fmt.Errorf("gnu: decode %s: %w", target, err)
	}
	return tree, nil
}

// parsePackage normalizes one package directory into a Package. It reports
// false when the directory holds no recognizable release tarball.
func (g *GNU) parsePackage(dir *treeFile) (Package, bool) {
	// Index the signature files once, to tell which tarballs are signed.
	sigs := make(map[string]bool, len(dir.Contents))
	for i := range dir.Contents {
		if f := &dir.Contents[i]; f.Type == "file" {
			sigs[f.Name] = true
		}
	}

	pkg := Package{Name: dir.Name}
	seen := make(map[string]bool, len(dir.Contents))

	for i := range dir.Contents {
		f := &dir.Contents[i]
		if f.Type != "file" {
			continue
		}
		m := tarballRe.FindStringSubmatch(f.Name)
		if m == nil || m[1] != dir.Name {
			continue
		}
		version := m[2]
		if !versionRe.MatchString(version) {
			continue
		}
		// A single version may be published in several archive formats;
		// keep the first one and record at most one URL per version.
		if seen[version] {
			continue
		}
		seen[version] = true

		v := Version{
			Version: version,
			URL:     g.tarballURL(dir.Name, f.Name),
		}
		if sigs[f.Name+".sig"] {
			v.Sig = g.tarballURL(dir.Name, f.Name+".sig")
		}
		pkg.Versions = append(pkg.Versions, v)
	}

	if len(pkg.Versions) == 0 {
		return Package{}, false
	}
	return pkg, true
}

// tarballURL joins the mirror, the package directory and a file name.
func (g *GNU) tarballURL(pkg, file string) string {
	return g.mirror + "gnu/" + url.PathEscape(pkg) + "/" + url.PathEscape(file)
}
