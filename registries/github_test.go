package registries

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-github/v93/github"
)

func TestDiscoverGitHub(t *testing.T) {
	releases := []github.RepositoryRelease{
		{
			TagName: "v3.31.6",
			Assets: []*github.ReleaseAsset{
				{
					Name:               ptr("cmake-3.31.6.tar.gz"),
					BrowserDownloadURL: ptr("https://github.com/Kitware/CMake/releases/download/v3.31.6/cmake-3.31.6.tar.gz"),
					Digest:             ptr("sha256:abc123"),
				},
				{
					Name:               ptr("cmake-3.31.6.zip"),
					BrowserDownloadURL: ptr("https://github.com/Kitware/CMake/releases/download/v3.31.6/cmake-3.31.6.zip"),
				},
			},
		},
		{
			TagName:    "v3.31.5",
			Prerelease: true,
			Assets: []*github.ReleaseAsset{
				{Name: ptr("cmake-3.31.5.tar.gz"), BrowserDownloadURL: ptr("https://example.com/cmake-3.31.5.tar.gz")},
			},
		},
		{
			TagName: "v3.30.0",
			Assets: []*github.ReleaseAsset{
				{Name: ptr("cmake-3.30.0.tar.xz"), BrowserDownloadURL: ptr("https://github.com/Kitware/CMake/releases/download/v3.30.0/cmake-3.30.0.tar.xz")},
				{Name: ptr("checksums.txt"), BrowserDownloadURL: ptr("https://example.com/checksums.txt")},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/repos/Kitware/CMake/releases") {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()

	g := NewGitHubFromClient(srv.URL+"/", "", srv.Client())
	g.Add("cmake", "Kitware/CMake")

	pkgs, err := g.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("got %d packages, want 1", len(pkgs))
	}
	pkg := pkgs[0]
	if pkg.Name != "cmake" {
		t.Errorf("Name = %q, want cmake", pkg.Name)
	}
	if len(pkg.Versions) != 2 {
		t.Fatalf("got %d versions, want 2: %+v", len(pkg.Versions), pkg.Versions)
	}

	v := pkg.Versions[0]
	if v.Version != "3.31.6" {
		t.Errorf("Version = %q, want 3.31.6", v.Version)
	}
	if !strings.HasSuffix(v.URL, "cmake-3.31.6.tar.gz") {
		t.Errorf("URL = %q, want tarball", v.URL)
	}
	if v.Hash != "sha256:abc123" {
		t.Errorf("Hash = %q, want sha256:abc123", v.Hash)
	}

	v330 := pkg.Versions[1]
	if v330.Version != "3.30.0" {
		t.Errorf("second version = %q, want 3.30.0", v330.Version)
	}
	if !strings.HasSuffix(v330.URL, "cmake-3.30.0.tar.xz") {
		t.Errorf("v3.30.0 URL = %q, want tarball", v330.URL)
	}
}

func TestDiscoverGitHubWithPicker(t *testing.T) {
	releases := []github.RepositoryRelease{
		{
			TagName: "v1.0.0",
			Assets: []*github.ReleaseAsset{
				{Name: ptr("foo-linux-x86_64.tar.gz"), BrowserDownloadURL: ptr("https://example.com/foo-linux-x86_64.tar.gz")},
				{Name: ptr("foo-1.0.0.tar.gz"), BrowserDownloadURL: ptr("https://example.com/foo-1.0.0.tar.gz")},
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()

	g := NewGitHubFromClient(srv.URL+"/", "", srv.Client())
	g.AddWithPicker("foo", "owner/foo", func(version string, assets []*github.ReleaseAsset) (*github.ReleaseAsset, bool) {
		for _, a := range assets {
			if !strings.Contains(a.GetName(), "linux") {
				return a, true
			}
		}
		return nil, false
	})

	pkgs, err := g.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || len(pkgs[0].Versions) != 1 {
		t.Fatalf("got %+v, want 1 package with 1 version", pkgs)
	}
	if !strings.HasSuffix(pkgs[0].Versions[0].URL, "foo-1.0.0.tar.gz") {
		t.Errorf("URL = %q, want foo-1.0.0.tar.gz", pkgs[0].Versions[0].URL)
	}
}

func TestDiscoverGitHubNoReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("[]"))
	}))
	defer srv.Close()

	g := NewGitHubFromClient(srv.URL+"/", "", srv.Client())
	g.Add("empty", "owner/empty")

	pkgs, err := g.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 0 {
		t.Errorf("got %d packages, want 0", len(pkgs))
	}
}

func TestDiscoverGitHubInvalidRepo(t *testing.T) {
	g := NewGitHubFromClient("https://api.github.com/", "", http.DefaultClient)
	g.Add("bad", "notavalidrepo")

	if _, err := g.Discover(context.Background()); err == nil {
		t.Error("expected error for invalid owner/repo")
	}
}

func TestDiscoverGitHubArchive(t *testing.T) {
	releases := []github.RepositoryRelease{
		{
			TagName: "v1.13.2",
			Assets:  []*github.ReleaseAsset{},
		},
		{
			TagName: "v1.13.1",
			Assets:  []*github.ReleaseAsset{},
		},
		{
			TagName:    "v1.12.0",
			Prerelease: true,
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(releases)
	}))
	defer srv.Close()

	g := NewGitHubFromClient(srv.URL+"/", "", srv.Client())
	g.AddWithArchive("ninja", "ninja-build/ninja")

	pkgs, err := g.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || len(pkgs[0].Versions) != 2 {
		t.Fatalf("got %+v, want 1 package with 2 versions", pkgs)
	}

	v := pkgs[0].Versions[0]
	if v.Version != "1.13.2" {
		t.Errorf("Version = %q, want 1.13.2", v.Version)
	}
	want := "https://github.com/ninja-build/ninja/archive/refs/tags/v1.13.2.tar.gz"
	if v.URL != want {
		t.Errorf("URL = %q, want %q", v.URL, want)
	}
	if v.Hash != "" {
		t.Errorf("Hash = %q, want empty", v.Hash)
	}
}

func ptr[T any](v T) *T { return &v }
