package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"github.com/Tnze/TnzeOS/registries"
)

//go:embed local.json
var localData []byte

var (
	out         = flag.String("out", "target", "Output directory for index.json")
	gnuMirror   = flag.String("gnu-mirror", "", "Override the GNU upstream mirror (default https://ftp.gnu.org/)")
	githubToken = flag.String("github-token", os.Getenv("GITHUB_TOKEN"), "GitHub API token (raises rate limit); defaults to $GITHUB_TOKEN")
	timeout     = flag.Duration("timeout", 5*time.Minute, "Per-registry Discover timeout")
	concurrency = flag.Uint("j", 8, "Max concurrent Discover calls")
	debug       = flag.Bool("debug", false, "Enable verbose log")
)

const schemaVersion = 1

type Index struct {
	SchemaVersion int            `json:"schema_version"`
	Generated     string         `json:"generated"`
	Packages      []IndexPackage `json:"packages"`
}

type IndexPackage struct {
	Name     string         `json:"name"`
	Versions []IndexVersion `json:"versions"`
}

type IndexVersion struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Hash    string `json:"hash,omitempty"`
}

func main() {
	flag.Parse()

	w := os.Stderr
	logLevel := slog.LevelInfo
	if *debug {
		logLevel = slog.LevelDebug
	}
	slog.SetDefault(slog.New(
		tint.NewTextHandler(w, &tint.Options{
			Level:      logLevel,
			TimeFormat: time.Kitchen,
			NoColor:    !isatty.IsTerminal(w.Fd()),
		}),
	))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	index, err := buildIndex(ctx)
	if err != nil {
		slog.Error("Failed to build index", "err", err)
		os.Exit(1)
	}

	if err := writeIndex(*out, index); err != nil {
		slog.Error("Failed to write index", "err", err)
		os.Exit(1)
	}
	slog.Info("Index written", "path", filepath.Join(*out, "index.json"), "packages", len(index.Packages))
}

func buildIndex(ctx context.Context) (*Index, error) {
	sharedClient := registries.NewHTTPClient(*timeout)

	gnu := registries.NewGNUFromClient(*gnuMirror, sharedClient)

	gh := registries.NewGitHubFromClient("", *githubToken, sharedClient)
	gh.AddWithPicker("cmake", "Kitware/CMake", pickExact("cmake"))
	gh.AddWithPicker("flex", "westes/flex", pickExact("flex"))
	gh.AddWithPicker("jinja2", "pallets/jinja", pickExact("jinja2"))
	gh.AddWithPicker("libffi", "libffi/libffi", pickExact("libffi"))
	gh.AddWithPrefixAndPicker("llvm-project", "llvm/llvm-project", "llvmorg-", pickSrcTarball("llvm-project"))
	gh.AddWithPicker("markupsafe", "pallets/markupsafe", pickExact("markupsafe"))
	gh.AddWithPicker("meson", "mesonbuild/meson", pickExact("meson"))
	gh.AddWithArchive("ninja", "ninja-build/ninja")
	gh.AddWithPrefixAndPicker("openssl", "openssl/openssl", "openssl-", pickExact("openssl"))
	gh.AddWithPrefixAndPicker("pkgconf", "pkgconf/pkgconf", "pkgconf-", pickExact("pkgconf"))
	gh.AddWithPicker("rsync", "RsyncProject/rsync", pickExact("rsync"))
	gh.AddWithArchive("systemd", "systemd/systemd")
	gh.AddWithPicker("xz", "tukaani-project/xz", pickExact("xz", ".tar.xz"))
	gh.AddWithPicker("zlib", "madler/zlib", pickExact("zlib"))
	gh.AddWithPicker("zstd", "facebook/zstd", pickExact("zstd"))

	local, err := loadLocal()
	if err != nil {
		return nil, err
	}

	registryList := []registries.Registry{gnu, gh, local}

	sem := make(chan struct{}, int(*concurrency))
	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results []discoverResult
		errs    []error
	)
	for _, r := range registryList {
		wg.Add(1)
		go func(r registries.Registry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			slog.Info("Discovering", "registry", r.Name())
			start := time.Now()
			pkgs, err := r.Discover(ctx)
			if err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("registry %s: %w", r.Name(), err))
				mu.Unlock()
				return
			}
			slog.Info("Discovered", "registry", r.Name(), "packages", len(pkgs), "elapsed", time.Since(start).Round(time.Millisecond))

			mu.Lock()
			results = append(results, discoverResult{name: r.Name(), pkgs: pkgs})
			mu.Unlock()
		}(r)
	}
	wg.Wait()

	if len(errs) > 0 {
		for _, err := range errs {
			slog.Error("Registry discover failed", "err", err)
		}
		return nil, fmt.Errorf("%d registry(ies) failed", len(errs))
	}

	sort.Slice(results, func(i, j int) bool { return results[i].name < results[j].name })

	merged := make(map[string]*IndexPackage)
	for _, res := range results {
		for _, pkg := range res.pkgs {
			if _, ok := merged[pkg.Name]; ok {
				return nil, fmt.Errorf("duplicate package name %q across registries", pkg.Name)
			}
			merged[pkg.Name] = &IndexPackage{
				Name:     pkg.Name,
				Versions: sortVersions(toIndexVersions(pkg.Versions)),
			}
		}
	}

	packages := make([]IndexPackage, 0, len(merged))
	for _, pkg := range merged {
		packages = append(packages, *pkg)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].Name < packages[j].Name })

	return &Index{
		SchemaVersion: schemaVersion,
		Generated:     time.Now().UTC().Format(time.RFC3339),
		Packages:      packages,
	}, nil
}

func loadLocal() (*registries.Local, error) {
	var data struct {
		Packages []registries.Package `json:"packages"`
	}
	if err := json.Unmarshal(localData, &data); err != nil {
		return nil, fmt.Errorf("parse local.json: %w", err)
	}

	local := registries.NewLocal()
	for _, pkg := range data.Packages {
		local.Add(pkg)
	}
	return local, nil
}

func sortVersions(versions []IndexVersion) []IndexVersion {
	slices.SortStableFunc(versions, func(a, b IndexVersion) int { return compareVersions(a.Version, b.Version) })
	slices.Reverse(versions)
	return versions
}

func compareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			if an != bn {
				return an - bn
			}
			continue
		}
		if aerr == nil {
			return 1
		}
		if berr == nil {
			return -1
		}
		if c := strings.Compare(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}

func pickSrcTarball(name string) registries.AssetPicker {
	return func(version string, assets []*github.ReleaseAsset) (*github.ReleaseAsset, bool) {
		want := fmt.Sprintf("%s-%s.src.tar.xz", name, version)
		for _, a := range assets {
			if a.GetName() == want && a.GetBrowserDownloadURL() != "" {
				return a, true
			}
		}
		return nil, false
	}
}

func pickExact(name string, exts ...string) registries.AssetPicker {
	if len(exts) == 0 {
		exts = []string{".tar.gz", ".tar.xz", ".tar.bz2", ".tar.zst", ".tar.lz"}
	}
	return func(version string, assets []*github.ReleaseAsset) (*github.ReleaseAsset, bool) {
		for _, ext := range exts {
			want := fmt.Sprintf("%s-%s%s", name, version, ext)
			for _, a := range assets {
				if a.GetName() == want && a.GetBrowserDownloadURL() != "" {
					return a, true
				}
			}
		}
		return nil, false
	}
}

func toIndexVersions(versions []registries.Version) []IndexVersion {
	out := make([]IndexVersion, 0, len(versions))
	for _, v := range versions {
		out = append(out, IndexVersion{
			Version: v.Version,
			URL:     v.URL,
			Hash:    v.Hash,
		})
	}
	return out
}

type discoverResult struct {
	name string
	pkgs []registries.Package
}

func writeIndex(dir string, index *Index) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	data, err := json.MarshalIndent(index, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal index: %w", err)
	}
	data = append(data, '\n')

	path := filepath.Join(dir, "index.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
