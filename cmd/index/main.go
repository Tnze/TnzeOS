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
	"sync"
	"time"

	"github.com/google/go-github/v93/github"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"

	"github.com/Tnze/TnzeOS/index"
	"github.com/Tnze/TnzeOS/registries"
)

//go:embed local.json
var localData []byte

var (
	out          = flag.String("out", "target", "Output directory for index.json")
	gnuMirror    = flag.String("gnu-mirror", "", "Override the GNU upstream mirror (default https://ftp.gnu.org/)")
	kernelMirror = flag.String("kernel-mirror", "", "Override the kernel.org mirror (default https://mirrors.edge.kernel.org/)")
	gitKernel    = flag.String("git-kernel", "", "Override the git.kernel.org base URL (default https://git.kernel.org/)")
	githubToken  = flag.String("github-token", os.Getenv("GITHUB_TOKEN"), "GitHub API token (raises rate limit); defaults to $GITHUB_TOKEN")
	timeout      = flag.Duration("timeout", 5*time.Minute, "Per-registry Discover timeout")
	concurrency  = flag.Uint("j", 8, "Max concurrent Discover calls")
	debug        = flag.Bool("debug", false, "Enable verbose log")
)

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

	idx, err := buildIndex(ctx)
	if err != nil {
		slog.Error("Failed to build index", "err", err)
		os.Exit(1)
	}

	if err := idx.Save(*out); err != nil {
		slog.Error("Failed to write index", "err", err)
		os.Exit(1)
	}
	slog.Info("Index written", "path", filepath.Join(*out, index.FileName), "packages", len(idx.Packages))
}

func buildIndex(ctx context.Context) (*index.Index, error) {
	sharedClient := registries.NewHTTPClient(*timeout)

	gnu := registries.NewGNUFromClient(*gnuMirror, sharedClient)

	gh := registries.NewGitHubFromClient("", *githubToken, sharedClient)
	gh.AddWithPicker("cmake", "Kitware/CMake", pickExact("cmake"))
	gh.AddWithPicker("dosfstools", "dosfstools/dosfstools", pickExact("dosfstools"))
	gh.AddWithPicker("flex", "westes/flex", pickExact("flex"))
	gh.AddWithPicker("jinja2", "pallets/jinja", pickExact("jinja2"))
	gh.AddWithPicker("libffi", "libffi/libffi", pickExact("libffi"))
	gh.AddWithPrefixAndPicker("llvm-project", "llvm/llvm-project", "llvmorg-", pickSrcTarball("llvm-project"))
	gh.AddWithPicker("markupsafe", "pallets/markupsafe", pickExact("markupsafe"))
	gh.AddWithPicker("meson", "mesonbuild/meson", pickExact("meson"))
	gh.AddWithArchive("ninja", "ninja-build/ninja")
	gh.AddWithPrefixAndPicker("openssl", "openssl/openssl", "openssl-", pickExact("openssl"))
	gh.AddWithPrefixAndPicker("pkgconf", "pkgconf/pkgconf", "pkgconf-", pickExact("pkgconf"))
	gh.AddWithPicker("raspi-firmware", "raspberrypi/firmware", pickOrigTarball("raspi-firmware"))
	gh.AddWithPicker("rsync", "RsyncProject/rsync", pickExact("rsync"))
	gh.AddWithArchive("systemd", "systemd/systemd")
	gh.AddWithPicker("xz", "tukaani-project/xz", pickExact("xz", ".tar.xz"))
	gh.AddWithPicker("zlib", "madler/zlib", pickExact("zlib"))
	gh.AddWithPicker("zstd", "facebook/zstd", pickExact("zstd"))

	korg := registries.NewKernelOrgFromClient(*kernelMirror, *gitKernel, sharedClient)
	korg.AddDir(registries.KernelOrgDir{
		Name:   "btrfs-utils",
		Path:   "pub/linux/kernel/people/kdave/btrfs-progs",
		Prefix: "btrfs-progs-v",
	})
	korg.AddDir(registries.KernelOrgDir{
		Name:    "e2fsprogs",
		Path:    "pub/linux/kernel/people/tytso/e2fsprogs",
		Prefix:  "e2fsprogs-",
		Subdirs: `^v[0-9]`,
	})
	korg.AddDir(registries.KernelOrgDir{
		Name:    "util-linux",
		Path:    "pub/linux/utils/util-linux",
		Prefix:  "util-linux-",
		Subdirs: `^v[0-9]`,
	})
	korg.AddDir(registries.KernelOrgDir{
		Name:    "linux",
		Path:    "pub/linux/kernel",
		Prefix:  "linux-",
		Subdirs: `^v[0-9]+\.x$`,
	})
	korg.AddGit("erofs-utils", "pub/scm/linux/kernel/git/xiang/erofs-utils.git")
	korg.AddGit("f2fs-tools", "pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git")

	local, err := loadLocal()
	if err != nil {
		return nil, err
	}

	registryList := []registries.Registry{gnu, gh, korg, local}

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

	merged := make(map[string]*index.IndexPackage)
	for _, res := range results {
		for _, pkg := range res.pkgs {
			if _, ok := merged[pkg.Name]; ok {
				return nil, fmt.Errorf("duplicate package name %q across registries", pkg.Name)
			}
			merged[pkg.Name] = &index.IndexPackage{
				Name:     pkg.Name,
				Versions: sortVersions(toIndexVersions(pkg.Versions)),
			}
		}
	}

	packages := make([]index.IndexPackage, 0, len(merged))
	for _, pkg := range merged {
		packages = append(packages, *pkg)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].Name < packages[j].Name })

	return &index.Index{
		SchemaVersion: index.SchemaVersion,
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

func sortVersions(versions []index.IndexVersion) []index.IndexVersion {
	slices.SortStableFunc(versions, func(a, b index.IndexVersion) int { return index.CompareVersions(a.Version, b.Version) })
	slices.Reverse(versions)
	return versions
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

func pickOrigTarball(name string) registries.AssetPicker {
	return func(version string, assets []*github.ReleaseAsset) (*github.ReleaseAsset, bool) {
		want := fmt.Sprintf("%s_%s.orig.tar.xz", name, version)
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

func toIndexVersions(versions []registries.Version) []index.IndexVersion {
	out := make([]index.IndexVersion, 0, len(versions))
	for _, v := range versions {
		out = append(out, index.IndexVersion{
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
