package registries

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/go-github/v93/github"
)

const defaultGitHubAPI = "https://api.github.com/"

type AssetPicker func(version string, assets []*github.ReleaseAsset) (chosen *github.ReleaseAsset, ok bool)

type GitHub struct {
	client *github.Client
	repos  []ghRepo
}

type ghRepo struct {
	name      string
	ownerRepo string
	tagPrefix string
	pickAsset AssetPicker
	archive   bool
}

type GitHubOption struct {
	APIBase string
	Token   string
	Timeout time.Duration
	Client  *http.Client
}

func NewGitHub(opt GitHubOption) *GitHub {
	base := opt.APIBase
	if base == "" {
		base = defaultGitHubAPI
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}

	clientOpts := []github.ClientOptionsFunc{
		github.WithURLs(&base, nil),
		github.WithUserAgent(UserAgent),
	}
	if opt.Token != "" {
		clientOpts = append(clientOpts, github.WithAuthToken(opt.Token))
	}
	if opt.Client != nil {
		clientOpts = append(clientOpts, github.WithHTTPClient(opt.Client))
	} else if opt.Timeout > 0 {
		clientOpts = append(clientOpts, github.WithHTTPClient(NewHTTPClient(opt.Timeout)))
	}

	client, err := github.NewClient(clientOpts...)
	if err != nil {
		panic(fmt.Sprintf("github: invalid client options: %v", err))
	}

	return &GitHub{client: client}
}

func NewGitHubFromClient(apiBase, token string, client *http.Client) *GitHub {
	if apiBase == "" {
		apiBase = defaultGitHubAPI
	}
	if !strings.HasSuffix(apiBase, "/") {
		apiBase += "/"
	}
	g := &GitHub{}

	clientOpts := []github.ClientOptionsFunc{
		github.WithURLs(&apiBase, nil),
		github.WithUserAgent(UserAgent),
	}
	if token != "" {
		clientOpts = append(clientOpts, github.WithAuthToken(token))
	}
	if client != nil {
		clientOpts = append(clientOpts, github.WithHTTPClient(client))
	}

	gclient, err := github.NewClient(clientOpts...)
	if err != nil {
		panic(fmt.Sprintf("github: invalid client options: %v", err))
	}
	g.client = gclient
	return g
}

func (g *GitHub) Name() string { return "github" }

func (g *GitHub) Add(name, ownerRepo string) {
	g.repos = append(g.repos, ghRepo{name: name, ownerRepo: ownerRepo})
}

func (g *GitHub) AddWithPicker(name, ownerRepo string, pick AssetPicker) {
	g.repos = append(g.repos, ghRepo{name: name, ownerRepo: ownerRepo, pickAsset: pick})
}

func (g *GitHub) AddWithPrefix(name, ownerRepo, tagPrefix string) {
	g.repos = append(g.repos, ghRepo{name: name, ownerRepo: ownerRepo, tagPrefix: tagPrefix})
}

func (g *GitHub) AddWithPrefixAndPicker(name, ownerRepo, tagPrefix string, pick AssetPicker) {
	g.repos = append(g.repos, ghRepo{name: name, ownerRepo: ownerRepo, tagPrefix: tagPrefix, pickAsset: pick})
}

func (g *GitHub) AddWithArchive(name, ownerRepo string) {
	g.repos = append(g.repos, ghRepo{name: name, ownerRepo: ownerRepo, archive: true})
}

func (g *GitHub) AddWithPrefixAndArchive(name, ownerRepo, tagPrefix string) {
	g.repos = append(g.repos, ghRepo{name: name, ownerRepo: ownerRepo, tagPrefix: tagPrefix, archive: true})
}

var tarAssetExts = []string{".tar.gz", ".tgz", ".tar.xz", ".tar.bz2", ".tar.zst", ".tar.lz", ".tar.Z"}

func (g *GitHub) Discover(ctx context.Context) ([]Package, error) {
	var pkgs []Package

	for _, repo := range g.repos {
		owner, name, ok := strings.Cut(repo.ownerRepo, "/")
		if !ok || owner == "" || name == "" {
			return nil, fmt.Errorf("github: invalid owner/repo %q for package %q", repo.ownerRepo, repo.name)
		}

		pkg, err := g.discoverRepo(ctx, repo, owner, name)
		if err != nil {
			return nil, err
		}
		if pkg != nil {
			pkgs = append(pkgs, *pkg)
		}
	}
	return pkgs, nil
}

func (g *GitHub) discoverRepo(ctx context.Context, repo ghRepo, owner, repoName string) (*Package, error) {
	if repo.archive {
		return g.discoverRepoArchive(ctx, repo, owner, repoName)
	}

	var allReleases []*github.RepositoryRelease
	opts := &github.ListOptions{PerPage: 100}
	for {
		releases, resp, err := g.client.Repositories.ListReleases(ctx, owner, repoName, opts)
		if err != nil {
			return nil, fmt.Errorf("github: list releases of %s/%s: %w", owner, repoName, err)
		}
		allReleases = append(allReleases, releases...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	pkg := Package{Name: repo.name}
	seen := make(map[string]bool)

	for _, release := range allReleases {
		if release.GetDraft() || release.GetPrerelease() {
			continue
		}
		version := strings.TrimPrefix(release.GetTagName(), repo.tagPrefix)
		if version == release.GetTagName() {
			version = strings.TrimPrefix(version, "v")
		}
		if seen[version] {
			continue
		}

		asset, ok := repo.pickAssetFor(version, release.GetAssets())
		if !ok {
			continue
		}
		seen[version] = true

		pkg.Versions = append(pkg.Versions, Version{
			Version: version,
			URL:     asset.GetBrowserDownloadURL(),
			Hash:    asset.GetDigest(),
		})
	}

	if len(pkg.Versions) == 0 {
		return nil, nil
	}
	return &pkg, nil
}

func (g *GitHub) discoverRepoArchive(ctx context.Context, repo ghRepo, owner, repoName string) (*Package, error) {
	var allReleases []*github.RepositoryRelease
	opts := &github.ListOptions{PerPage: 100}
	for {
		releases, resp, err := g.client.Repositories.ListReleases(ctx, owner, repoName, opts)
		if err != nil {
			return nil, fmt.Errorf("github: list releases of %s/%s: %w", owner, repoName, err)
		}
		allReleases = append(allReleases, releases...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	pkg := Package{Name: repo.name}
	seen := make(map[string]bool)

	for _, release := range allReleases {
		if release.GetDraft() || release.GetPrerelease() {
			continue
		}
		tag := release.GetTagName()
		if repo.tagPrefix != "" {
			tag = strings.TrimPrefix(tag, repo.tagPrefix)
		}
		version := strings.TrimPrefix(tag, "v")
		if seen[version] {
			continue
		}
		seen[version] = true

		pkg.Versions = append(pkg.Versions, Version{
			Version: version,
			URL:     g.archiveURL(owner, repoName, tag),
		})
	}

	if len(pkg.Versions) == 0 {
		return nil, nil
	}
	return &pkg, nil
}

func (g *GitHub) archiveURL(owner, repo, tag string) string {
	return fmt.Sprintf("https://github.com/%s/%s/archive/refs/tags/%s.tar.gz", owner, repo, tag)
}

func (r ghRepo) pickAssetFor(version string, assets []*github.ReleaseAsset) (*github.ReleaseAsset, bool) {
	if r.pickAsset != nil {
		return r.pickAsset(version, assets)
	}
	for _, asset := range assets {
		if asset.GetBrowserDownloadURL() != "" && hasTarExt(asset.GetName()) {
			return asset, true
		}
	}
	return nil, false
}

func hasTarExt(name string) bool {
	for _, ext := range tarAssetExts {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}
