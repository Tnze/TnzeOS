package registries

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	defaultKernelOrgMirror = "https://mirrors.edge.kernel.org/"
	defaultKernelOrgGit    = "https://git.kernel.org/"
)

var kernelOrgArchiveExts = []string{
	".tar.xz",
	".tar.gz",
	".tar.bz2",
	".tar.zst",
	".tar.lz",
	".tar.Z",
	".tar",
}

// KernelOrgDir describes a package published as tarballs in a kernel.org mirror
// directory.
type KernelOrgDir struct {
	Name string

	// Path is the directory relative to the mirror root.
	Path string
	// Prefix is the tarball filename prefix before the version. It defaults to
	// Name + "-".
	Prefix string
	// Subdirs is an optional regular expression selecting version subdirectories
	// to scan one level below Path.
	Subdirs string
}

type kernelOrgRepo struct {
	name string
	path string
}

// KernelOrg discovers packages hosted on kernel.org: tarball directories on the
// kernel.org mirror and git snapshot tags on git.kernel.org.
type KernelOrg struct {
	mirror  string
	gitBase string
	client  *http.Client

	dirs  []KernelOrgDir
	repos []kernelOrgRepo
}

type KernelOrgOption struct {
	Mirror  string
	GitBase string
	Timeout time.Duration
	Client  *http.Client
}

func NewKernelOrg(opt KernelOrgOption) *KernelOrg {
	client := opt.Client
	if client == nil {
		client = NewHTTPClient(opt.Timeout)
	}
	return NewKernelOrgFromClient(opt.Mirror, opt.GitBase, client)
}

func NewKernelOrgFromClient(mirror, gitBase string, client *http.Client) *KernelOrg {
	return &KernelOrg{
		mirror:  normalizeBaseURL(mirror, defaultKernelOrgMirror),
		gitBase: normalizeBaseURL(gitBase, defaultKernelOrgGit),
		client:  client,
	}
}

func normalizeBaseURL(base, fallback string) string {
	if base == "" {
		base = fallback
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base
}

func (k *KernelOrg) Name() string { return "kernel.org" }

func (k *KernelOrg) AddDir(dir KernelOrgDir) {
	if dir.Prefix == "" {
		dir.Prefix = dir.Name + "-"
	}
	k.dirs = append(k.dirs, dir)
}

func (k *KernelOrg) AddGit(name, repo string) {
	k.repos = append(k.repos, kernelOrgRepo{name: name, path: repo})
}

func (k *KernelOrg) Discover(ctx context.Context) ([]Package, error) {
	var pkgs []Package

	for _, dir := range k.dirs {
		pkg, err := k.discoverDir(ctx, dir)
		if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, *pkg)
	}
	for _, repo := range k.repos {
		pkg, err := k.discoverGit(ctx, repo)
		if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, *pkg)
	}
	return pkgs, nil
}

func (k *KernelOrg) discoverDir(ctx context.Context, dir KernelOrgDir) (*Package, error) {
	if dir.Name == "" || dir.Path == "" {
		return nil, fmt.Errorf("kernel.org: invalid directory package config: name=%q path=%q", dir.Name, dir.Path)
	}

	var subdirRe *regexp.Regexp
	if dir.Subdirs != "" {
		re, err := regexp.Compile(dir.Subdirs)
		if err != nil {
			return nil, fmt.Errorf("kernel.org: %s: invalid subdir pattern %q: %w", dir.Name, dir.Subdirs, err)
		}
		subdirRe = re
	}

	rootURL := k.mirror + escapeRelPath(dir.Path) + "/"
	rootEntries, err := k.fetchDir(ctx, rootURL)
	if err != nil {
		return nil, fmt.Errorf("kernel.org: %s: %w", dir.Name, err)
	}

	collector := newKernelOrgCollector(dir.Prefix)
	collector.addEntries(rootEntries)

	if subdirRe != nil {
		for _, e := range rootEntries {
			if !e.dir || !subdirRe.MatchString(e.name) {
				continue
			}
			subEntries, err := k.fetchDir(ctx, e.url)
			if err != nil {
				return nil, fmt.Errorf("kernel.org: %s: %w", dir.Name, err)
			}
			collector.addEntries(subEntries)
		}
	}

	if len(collector.order) == 0 {
		return nil, fmt.Errorf("kernel.org: %s: no matching tarballs in %s", dir.Name, rootURL)
	}
	pkg := Package{Name: dir.Name, Versions: collector.versions()}
	return &pkg, nil
}

func (k *KernelOrg) discoverGit(ctx context.Context, repo kernelOrgRepo) (*Package, error) {
	if repo.name == "" || repo.path == "" {
		return nil, fmt.Errorf("kernel.org: invalid git package config: name=%q repo=%q", repo.name, repo.path)
	}

	pageURL := k.gitBase + escapeRelPath(repo.path) + "/refs/tags"
	hrefs, err := fetchHrefs(ctx, k.client, pageURL)
	if err != nil {
		return nil, fmt.Errorf("kernel.org: %s: %w", repo.name, err)
	}

	prefix := repo.name + "-"
	pkg := Package{Name: repo.name}
	seen := make(map[string]bool)
	for _, href := range hrefs {
		ref, err := url.Parse(href)
		if err != nil || !strings.Contains(ref.Path, "/snapshot/") {
			continue
		}
		fileName := path.Base(ref.Path)
		ext, ok := matchKernelOrgArchiveExt(fileName)
		if !ok || !strings.HasPrefix(fileName, prefix) {
			continue
		}
		version := strings.TrimSuffix(strings.TrimPrefix(fileName, prefix), ext)
		if !versionRe.MatchString(version) || seen[version] {
			continue
		}
		seen[version] = true
		pkg.Versions = append(pkg.Versions, Version{
			Version: version,
			URL:     resolveURL(pageURL, ref),
		})
	}

	if len(pkg.Versions) == 0 {
		return nil, fmt.Errorf("kernel.org: %s: no matching tags in %s", repo.name, pageURL)
	}
	return &pkg, nil
}

type kernelOrgEntry struct {
	name string
	url  string
	dir  bool
}

func (k *KernelOrg) fetchDir(ctx context.Context, pageURL string) ([]kernelOrgEntry, error) {
	hrefs, err := fetchHrefs(ctx, k.client, pageURL)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil, fmt.Errorf("parse URL %q: %w", pageURL, err)
	}

	entries := make([]kernelOrgEntry, 0, len(hrefs))
	for _, href := range hrefs {
		ref, err := url.Parse(href)
		if err != nil || ref.IsAbs() || ref.Host != "" || ref.RawQuery != "" || ref.Fragment != "" {
			continue
		}
		p := ref.Path
		if p == "" || p == "../" || p == "./" || strings.HasPrefix(p, "/") {
			continue
		}
		isDir := strings.HasSuffix(p, "/")
		name := strings.TrimSuffix(p, "/")
		if name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
			continue
		}
		entries = append(entries, kernelOrgEntry{
			name: name,
			url:  base.ResolveReference(ref).String(),
			dir:  isDir,
		})
	}
	return entries, nil
}

func fetchHrefs(ctx context.Context, client *http.Client, pageURL string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", pageURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: %s", pageURL, resp.Status)
	}
	hrefs, err := parseHrefs(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", pageURL, err)
	}
	return hrefs, nil
}

func parseHrefs(r io.Reader) ([]string, error) {
	z := html.NewTokenizer(r)
	var hrefs []string
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if err := z.Err(); err != nil && err != io.EOF {
				return nil, err
			}
			return hrefs, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, hasAttr := z.TagName()
			if string(tag) != "a" || !hasAttr {
				continue
			}
			for {
				key, val, more := z.TagAttr()
				if string(key) == "href" {
					hrefs = append(hrefs, string(val))
				}
				if !more {
					break
				}
			}
		}
	}
}

type kernelOrgArchive struct {
	version string
	url     string
	sig     string
	rank    int
}

type kernelOrgCollector struct {
	prefix    string
	order     []string
	byVersion map[string]kernelOrgArchive
}

func newKernelOrgCollector(prefix string) *kernelOrgCollector {
	return &kernelOrgCollector{
		prefix:    prefix,
		byVersion: make(map[string]kernelOrgArchive),
	}
}

func (c *kernelOrgCollector) addEntries(entries []kernelOrgEntry) {
	files := make(map[string]string, len(entries))
	for _, e := range entries {
		if !e.dir {
			files[e.name] = e.url
		}
	}

	for _, e := range entries {
		if e.dir || !strings.HasPrefix(e.name, c.prefix) {
			continue
		}
		ext, ok := matchKernelOrgArchiveExt(e.name)
		if !ok {
			continue
		}
		version := strings.TrimSuffix(strings.TrimPrefix(e.name, c.prefix), ext)
		if !versionRe.MatchString(version) {
			continue
		}

		rank := slices.Index(kernelOrgArchiveExts, ext)
		sig := ""
		tarName := strings.TrimSuffix(e.name, ext) + ".tar"
		for _, name := range []string{e.name + ".sig", tarName + ".sign"} {
			if u, ok := files[name]; ok {
				sig = u
				break
			}
		}

		if old, ok := c.byVersion[version]; ok {
			if rank >= old.rank {
				continue
			}
			old.url = e.url
			old.sig = sig
			old.rank = rank
			c.byVersion[version] = old
			continue
		}
		c.order = append(c.order, version)
		c.byVersion[version] = kernelOrgArchive{
			version: version,
			url:     e.url,
			sig:     sig,
			rank:    rank,
		}
	}
}

func (c *kernelOrgCollector) versions() []Version {
	versions := make([]Version, 0, len(c.order))
	for _, v := range c.order {
		a := c.byVersion[v]
		versions = append(versions, Version{
			Version: a.version,
			URL:     a.url,
			Sig:     a.sig,
		})
	}
	return versions
}

func matchKernelOrgArchiveExt(name string) (string, bool) {
	for _, ext := range kernelOrgArchiveExts {
		if strings.HasSuffix(name, ext) {
			return ext, true
		}
	}
	return "", false
}

func escapeRelPath(rel string) string {
	parts := strings.Split(strings.Trim(rel, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func resolveURL(baseURL string, ref *url.URL) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ref.String()
	}
	return base.ResolveReference(ref).String()
}
