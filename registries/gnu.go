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

const defaultGNUMirror = "https://ftp.gnu.org/"

const treePath = "pub/tree.json.gz"

type GNU struct {
	mirror string
	client *http.Client
}

type GNUOption struct {
	Mirror  string
	Timeout time.Duration
	Client  *http.Client
}

func NewGNU(opt GNUOption) *GNU {
	client := opt.Client
	if client == nil {
		client = NewHTTPClient(opt.Timeout)
	}
	return &GNU{mirror: normalizeMirror(opt.Mirror), client: client}
}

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

func (g *GNU) Name() string { return "gnu" }

type treeFile struct {
	Type     string     `json:"type"`
	Name     string     `json:"name"`
	Size     int64      `json:"size"`
	Time     string     `json:"time"`
	Contents []treeFile `json:"contents"`
}

func walkTree(files []treeFile, fn func(*treeFile)) {
	for i := range files {
		fn(&files[i])
		if len(files[i].Contents) > 0 {
			walkTree(files[i].Contents, fn)
		}
	}
}

var tarballRe = regexp.MustCompile(`^(?P<pkg>[^-]+)-(?P<version>.+)\.tar\.(?:gz|bz2|xz|lz|zst|Z)$`)

var versionRe = regexp.MustCompile(`^[0-9][0-9a-zA-Z.+-]*$`)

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
	seenNames := make(map[string]bool, len(root.Contents))
	for i := range root.Contents {
		dir := &root.Contents[i]
		if dir.Type != "directory" {
			continue
		}
		if pkg, ok := g.parseDir(dir, dir.Name, dir.Name); ok {
			if seenNames[pkg.Name] {
				continue
			}
			seenNames[pkg.Name] = true
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs, nil
}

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

func (g *GNU) parseDir(dir *treeFile, name, path string) (Package, bool) {
	sigs := make(map[string]bool, len(dir.Contents))
	for i := range dir.Contents {
		if f := &dir.Contents[i]; f.Type == "file" {
			sigs[f.Name] = true
		}
	}

	pkg := Package{Name: name}
	seen := make(map[string]bool, len(dir.Contents))

	for i := range dir.Contents {
		f := &dir.Contents[i]
		if f.Type != "file" {
			continue
		}
		m := tarballRe.FindStringSubmatch(f.Name)
		if m == nil || m[1] != name {
			continue
		}
		version := m[2]
		if !versionRe.MatchString(version) {
			continue
		}
		if seen[version] {
			continue
		}
		seen[version] = true

		v := Version{
			Version: version,
			URL:     g.tarballURL(path, f.Name),
		}
		if sigs[f.Name+".sig"] {
			v.Sig = g.tarballURL(path, f.Name+".sig")
		}
		pkg.Versions = append(pkg.Versions, v)
	}

	for i := range dir.Contents {
		sub := &dir.Contents[i]
		if sub.Type != "directory" {
			continue
		}
		subPkg, ok := g.parseDir(sub, name, path+"/"+sub.Name)
		if !ok {
			continue
		}
		for _, v := range subPkg.Versions {
			if !seen[v.Version] {
				seen[v.Version] = true
				pkg.Versions = append(pkg.Versions, v)
			}
		}
	}

	if len(pkg.Versions) == 0 {
		return Package{}, false
	}
	return pkg, true
}

func (g *GNU) tarballURL(path, file string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return g.mirror + "gnu/" + strings.Join(parts, "/") + "/" + url.PathEscape(file)
}
