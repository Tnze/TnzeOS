package source

import (
	"context"
	"crypto/sha3"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

const dlDirName = "dl"

const userAgent = "TnzeOS-source/1.0"

const downloadConcurrency = 8

var archiveExts = []string{".tar.gz", ".tar.xz", ".tar.bz2", ".tar.zst", ".tar.lz", ".tar"}

type SourceManager struct {
	dl       string
	hostPkgs build.PkgProvider
	client   *http.Client

	mode string

	bundleDir string
	metadata  *metadata

	idx *index.Index

	mu        sync.Mutex
	resolved  map[string]string
	instances map[[2]string]*source.SourcePkg
	pending   []*source.SourcePkg
}

func NewSourceManager(targetDir string, hostPkgs build.PkgProvider, opts ...Option) (*SourceManager, error) {
	sm := &SourceManager{
		dl:       filepath.Join(targetDir, dlDirName),
		hostPkgs: hostPkgs,
		client:   newHTTPClient(),
	}
	for _, opt := range opts {
		if err := opt(sm); err != nil {
			return nil, err
		}
	}
	if sm.mode == "" {
		return nil, errors.New("source manager: one of WithIndex or WithBundle is required")
	}
	sm.resolved = make(map[string]string)
	sm.instances = make(map[[2]string]*source.SourcePkg)
	return sm, nil
}

type Option func(*SourceManager) error

func WithIndex(p string) Option {
	return func(sm *SourceManager) error {
		idx, err := index.Load(p)
		if err != nil {
			return fmt.Errorf("load index %s: %w", p, err)
		}
		sm.mode = "index"
		sm.idx = idx
		return nil
	}
}

func WithBundle(dir string) Option {
	return func(sm *SourceManager) error {
		meta, err := loadMetadata(dir)
		if err != nil {
			return err
		}
		sm.mode = "bundle"
		sm.bundleDir = dir
		sm.metadata = meta
		return nil
	}
}

func newHTTPClient() *http.Client {
	transport := &http.Transport{
		// Let net/http handle HTTP(S) and SOCKS5 proxies from the environment.
		// Do not also dial through proxy.FromEnvironment here, or a SOCKS proxy
		// would be used twice.
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}

	return &http.Client{Transport: transport}
}

func (s *SourceManager) Fetch(name string) (*source.SourcePkg, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetchLocked(name, "")
}

func (s *SourceManager) FetchVersion(name, version string) (*source.SourcePkg, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fetchLocked(name, version)
}

func (s *SourceManager) fetchLocked(name, version string) (*source.SourcePkg, error) {
	if version == "" {
		if v, ok := s.resolved[name]; ok {
			version = v
		} else {
			v, err := s.resolveLatest(name)
			if err != nil {
				return nil, err
			}
			s.resolved[name] = v
			version = v
		}
	}

	key := [2]string{name, version}
	if pkg, ok := s.instances[key]; ok {
		return pkg, nil
	}

	u, _, err := s.lookup(name, version)
	if err != nil {
		return nil, err
	}

	pkg := &source.SourcePkg{
		PkgName:    name,
		PkgVersion: version,
		Path:       filepath.Join(dlDirName, Filename(name, version, u)),
	}
	if err := errors.Join(
		build.Assign(&pkg.Tar, s.hostPkgs, "tar"),
		// Decompressors are optional: a host provider only needs the ones
		// required by the source archive formats it actually extracts.
		build.AssignOptional(&pkg.GZip, s.hostPkgs, "gzip"),
		build.AssignOptional(&pkg.XZ, s.hostPkgs, "xz"),
		build.AssignOptional(&pkg.LZip, s.hostPkgs, "clzip|lzip"),
		build.AssignOptional(&pkg.BZip2, s.hostPkgs, "bzip2"),
		build.AssignOptional(&pkg.ZSTD, s.hostPkgs, "zstd"),
	); err != nil {
		return nil, fmt.Errorf("failed to fill build deps for %s: %w", name, err)
	}

	s.instances[key] = pkg
	s.pending = append(s.pending, pkg)
	return pkg, nil
}

func (s *SourceManager) resolveLatest(name string) (string, error) {
	switch s.mode {
	case "bundle":
		for _, p := range s.metadata.Packages {
			if p.Name == name {
				return p.Version, nil
			}
		}
		return "", fmt.Errorf("package %s not found in bundle metadata", name)
	default:
		pkg, ok := s.idx.Package(name)
		if !ok {
			return "", fmt.Errorf("package %s not found in index", name)
		}
		if len(pkg.Versions) == 0 {
			return "", fmt.Errorf("package %s has no versions in index", name)
		}
		return pkg.Versions[0].Version, nil
	}
}

func (s *SourceManager) lookup(name, version string) (url, hash string, err error) {
	switch s.mode {
	case "bundle":
		for _, p := range s.metadata.Packages {
			if p.Name == name && p.Version == version {
				return p.URL, p.Hash, nil
			}
		}
		return "", "", fmt.Errorf("package %s version %s not found in bundle metadata", name, version)
	default:
		pkg, ok := s.idx.Package(name)
		if !ok {
			return "", "", fmt.Errorf("package %s not found in index", name)
		}
		v, ok := pkg.Version(version)
		if !ok {
			return "", "", fmt.Errorf("package %s version %s not found in index", name, version)
		}
		return v.URL, v.Hash, nil
	}
}

func (s *SourceManager) Download(ctx context.Context) error {
	s.mu.Lock()
	pending := slices.Clone(s.pending)
	s.mu.Unlock()

	if len(pending) == 0 {
		slog.Info("No source packages to download")
		return nil
	}

	if err := os.MkdirAll(s.dl, 0o755); err != nil {
		return fmt.Errorf("create dl dir: %w", err)
	}

	sem := make(chan struct{}, downloadConcurrency)
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		errs []error
	)
	for _, pkg := range pending {
		wg.Add(1)
		go func(pkg *source.SourcePkg) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			if err := s.downloadOne(ctx, pkg); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
				return
			}
		}(pkg)
	}
	wg.Wait()

	if len(errs) > 0 {
		for _, err := range errs {
			slog.Error("Download failed", "err", err)
		}
		return fmt.Errorf("%d package(s) failed to download", len(errs))
	}
	return nil
}

func (s *SourceManager) downloadOne(ctx context.Context, pkg *source.SourcePkg) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	u, upstreamHash, err := s.lookup(pkg.PkgName, pkg.PkgVersion)
	if err != nil {
		return err
	}

	dest := filepath.Join(s.dl, filepath.Base(pkg.Path))

	switch s.mode {
	case "bundle":
		if err := s.copyFromBundle(pkg, dest); err != nil {
			return err
		}
		if got, err := sha3File(dest); err != nil {
			return err
		} else if hex.EncodeToString(got[:]) != upstreamHash {
			return fmt.Errorf("%s: bundle hash mismatch: want %s, got %s", pkg.Name(), upstreamHash, hex.EncodeToString(got[:]))
		}
	default:
		if err := s.ensureDownloaded(ctx, pkg, u, dest); err != nil {
			return err
		}
		if err := verifyUpstreamHash(pkg.Name(), dest, upstreamHash); err != nil {
			return err
		}
	}

	got, err := sha3File(dest)
	if err != nil {
		return err
	}

	pkg.Hash = got
	return nil
}

func (s *SourceManager) copyFromBundle(pkg *source.SourcePkg, dest string) error {
	src := filepath.Join(s.bundleDir, filepath.Base(pkg.Path))
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("%s: open bundle tarball %s: %w", pkg.Name(), src, err)
	}
	defer in.Close()

	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("%s: create %s: %w", pkg.Name(), tmp, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return fmt.Errorf("%s: copy bundle tarball: %w", pkg.Name(), err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("%s: close %s: %w", pkg.Name(), tmp, err)
	}
	return os.Rename(tmp, dest)
}

func (s *SourceManager) ensureDownloaded(ctx context.Context, pkg *source.SourcePkg, rawURL, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		slog.Debug("Source tarball already exists", "package", pkg.Name(), "version", pkg.Version())
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s: stat %s: %w", pkg.Name(), dest, err)
	}

	slog.Info("Start downloading", "package", pkg.Name(), "version", pkg.Version())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("%s: build request: %w", pkg.Name(), err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: fetch %s: %w", pkg.Name(), rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: fetch %s: %s", pkg.Name(), rawURL, resp.Status)
	}

	tmp := fmt.Sprintf("%s.%d.part", dest, os.Getpid())
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("%s: create %s: %w", pkg.Name(), tmp, err)
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("%s: download %s: %w", pkg.Name(), rawURL, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("%s: close %s: %w", pkg.Name(), tmp, err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	slog.Info("Download finished", "package", pkg.Name(), "version", pkg.Version())
	return nil
}

func sha3File(path string) ([32]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return [32]byte{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	hash := sha3.New256()
	if _, err := io.Copy(hash, f); err != nil {
		return [32]byte{}, fmt.Errorf("calculate hash of %s: %w", path, err)
	}
	return [32]byte(hash.Sum(nil)), nil
}

// Filename returns the standard tarball filename for a (name, version)
// instance: "<name>-<version><ext>", where ext is taken from the tarball URL.
func Filename(name, version, rawURL string) string {
	ext := archiveExts[len(archiveExts)-1]
	if u, err := url.Parse(rawURL); err == nil {
		for _, e := range archiveExts {
			if strings.HasSuffix(u.Path, e) {
				ext = e
				break
			}
		}
	}
	return name + "-" + version + ext
}

type metadata struct {
	SchemaVersion int           `json:"schema_version"`
	Generated     string        `json:"generated"`
	Packages      []metadataPkg `json:"packages"`
}

type metadataPkg struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Hash     string `json:"hash"`
}

func loadMetadata(dir string) (*metadata, error) {
	path := filepath.Join(dir, "metadata.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var meta metadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &meta, nil
}

func (s *SourceManager) GenerateBundle(ctx context.Context, dir string) error {
	s.mu.Lock()
	pending := slices.Clone(s.pending)
	s.mu.Unlock()

	if len(pending) == 0 {
		return errors.New("no packages to generate bundle")
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create bundle dir: %w", err)
	}

	if err := os.MkdirAll(s.dl, 0o755); err != nil {
		return fmt.Errorf("create dl dir: %w", err)
	}

	meta := metadata{
		SchemaVersion: index.SchemaVersion,
		Generated:     time.Now().UTC().Format(time.RFC3339),
	}

	sem := make(chan struct{}, downloadConcurrency)
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		err1 error
		res  = make([]metadataPkg, len(pending))
	)
	for i, pkg := range pending {
		wg.Add(1)
		go func(i int, pkg *source.SourcePkg) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			filename := filepath.Base(pkg.Path)
			dest := filepath.Join(dir, filename)

			if err := s.stageTarball(ctx, pkg, dest); err != nil {
				mu.Lock()
				if err1 == nil {
					err1 = err
				}
				mu.Unlock()
				return
			}

			hash, err := sha3File(dest)
			if err != nil {
				mu.Lock()
				if err1 == nil {
					err1 = err
				}
				mu.Unlock()
				return
			}

			// Look up the source package by its index name: [source.SourcePkg.Name]
			// carries a "-src" suffix that the index does not know about.
			u, _, err := s.lookup(pkg.PkgName, pkg.Version())
			if err != nil {
				mu.Lock()
				if err1 == nil {
					err1 = err
				}
				mu.Unlock()
				return
			}

			res[i] = metadataPkg{
				Name:     pkg.PkgName,
				Version:  pkg.Version(),
				Filename: filename,
				URL:      u,
				Hash:     hex.EncodeToString(hash[:]),
			}
			slog.Info("Staged bundle tarball", "package", pkg.Name(), "version", pkg.Version())
		}(i, pkg)
	}
	wg.Wait()

	if err1 != nil {
		return err1
	}
	meta.Packages = res

	slices.SortFunc(meta.Packages, func(a, b metadataPkg) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.Version, b.Version)
	})

	data, err := json.MarshalIndent(meta, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	data = append(data, '\n')

	metaPath := filepath.Join(dir, "metadata.json")
	if err := os.WriteFile(metaPath, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", metaPath, err)
	}

	slog.Info("Bundle generated", "dir", dir, "packages", len(meta.Packages))
	return nil
}

func (s *SourceManager) stageTarball(ctx context.Context, pkg *source.SourcePkg, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s: stat %s: %w", pkg.Name(), dest, err)
	}

	if s.mode == "bundle" {
		return s.copyFromBundle(pkg, dest)
	}

	dlPath := filepath.Join(s.dl, filepath.Base(pkg.Path))
	u, upstreamHash, err := s.lookup(pkg.PkgName, pkg.Version())
	if err != nil {
		return err
	}
	if _, err := os.Stat(dlPath); err == nil {
		if err := verifyUpstreamHash(pkg.Name(), dlPath, upstreamHash); err != nil {
			return err
		}
		return s.copyFile(dlPath, dest)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s: stat %s: %w", pkg.Name(), dlPath, err)
	}

	if err := s.ensureDownloaded(ctx, pkg, u, dlPath); err != nil {
		return err
	}
	if err := verifyUpstreamHash(pkg.Name(), dlPath, upstreamHash); err != nil {
		return err
	}

	hash, err := sha3File(dlPath)
	if err != nil {
		return err
	}
	pkg.Hash = hash
	return s.copyFile(dlPath, dest)
}

func verifyUpstreamHash(pkgName, path, upstreamHash string) error {
	if upstreamHash == "" {
		return nil
	}
	if _, ok, err := verifyHash(path, upstreamHash); err != nil {
		return fmt.Errorf("%s: %w", pkgName, err)
	} else if !ok {
		slog.Warn("Upstream hash not verifiable", "package", pkgName)
	}
	return nil
}

func (s *SourceManager) copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()

	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create %s: %w", tmp, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return fmt.Errorf("copy %s: %w", src, err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close %s: %w", tmp, err)
	}
	return os.Rename(tmp, dest)
}
