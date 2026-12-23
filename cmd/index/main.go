package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"github.com/Tnze/TnzeOS/registries"
)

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
	gh.AddWithPicker("cmake", "Kitware/CMake", pickGenericTarball)

	registryList := []registries.Registry{gnu, gh}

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
				Versions: toIndexVersions(pkg.Versions),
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

// pickGenericTarball selects the generic source tarball (no platform hint
// in the file name) from a release's assets.
func pickGenericTarball(version string, assets []*github.ReleaseAsset) (*github.ReleaseAsset, bool) {
	// CMake names its generic source tarball exactly "cmake-<version>.tar.gz".
	want := "cmake-" + version + ".tar.gz"
	for _, a := range assets {
		if a.GetName() == want && a.GetBrowserDownloadURL() != "" {
			return a, true
		}
	}
	return nil, false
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
