package registries

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDiscoverGNU(t *testing.T) {
	// A miniature tree.json.gz-shaped snapshot: two real packages, one
	// directory with no releases, one directory with companion tarballs
	// whose names differ from the package name.
	tree := []treeFile{
		{
			Type: "directory", Name: ".", Contents: []treeFile{
				{Type: "file", Name: "README"},
				{
					Type: "directory", Name: "gnu", Contents: []treeFile{
						{
							Type: "directory", Name: "bash", Contents: []treeFile{
								{Type: "file", Name: "bash-5.2.tar.gz"},
								{Type: "file", Name: "bash-5.2.tar.gz.sig"},
								{Type: "file", Name: "bash-5.3.tar.gz"},
								{Type: "file", Name: "bash-5.3.tar.xz"},
								// Companion tarball, must not be read as bash 7.0:
								{Type: "file", Name: "readline-7.0.tar.gz"},
							},
						},
						{
							Type: "directory", Name: "docs-only", Contents: []treeFile{
								{Type: "file", Name: "README"},
							},
						},
						{
							Type: "directory", Name: "glibc", Contents: []treeFile{
								{Type: "file", Name: "glibc-2.40.tar.xz"},
								// Companion tarball:
								{Type: "file", Name: "glibc-ports-2.15.tar.xz"},
							},
						},
					},
				},
			},
		},
	}

	body, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	var gzBuf bytes.Buffer
	zw := gzip.NewWriter(&gzBuf)
	if _, err := zw.Write(body); err != nil {
		t.Fatal(err)
	}
	zw.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pub/tree.json.gz" {
			t.Errorf("unexpected request path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/x-gzip")
		w.Write(gzBuf.Bytes())
	}))
	defer srv.Close()

	g := NewGNUFromClient(srv.URL, srv.Client())
	if got := g.Name(); got != "gnu" {
		t.Errorf("Name() = %q, want %q", got, "gnu")
	}

	pkgs, err := g.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]Package{}
	for _, p := range pkgs {
		byName[p.Name] = p
	}

	if _, ok := byName["docs-only"]; ok {
		t.Error("docs-only should be skipped (no release tarballs)")
	}

	bash, ok := byName["bash"]
	if !ok {
		t.Fatal("bash not found")
	}
	if len(bash.Versions) != 2 {
		t.Fatalf("bash versions = %d, want 2: %+v", len(bash.Versions), bash.Versions)
	}
	if bash.Versions[0].Version != "5.2" || bash.Versions[1].Version != "5.3" {
		t.Errorf("bash versions = %q, %q; want 5.2, 5.3", bash.Versions[0].Version, bash.Versions[1].Version)
	}
	if want := srv.URL + "/gnu/bash/bash-5.2.tar.gz"; bash.Versions[0].URL != want {
		t.Errorf("bash 5.2 URL = %q, want %q", bash.Versions[0].URL, want)
	}
	if want := srv.URL + "/gnu/bash/bash-5.2.tar.gz.sig"; bash.Versions[0].Sig != want {
		t.Errorf("bash 5.2 Sig = %q, want %q", bash.Versions[0].Sig, want)
	}
	if bash.Versions[1].Sig != "" {
		t.Errorf("bash 5.3 should have no sig (no .sig file), got %q", bash.Versions[1].Sig)
	}

	glibc, ok := byName["glibc"]
	if !ok {
		t.Fatal("glibc not found")
	}
	if len(glibc.Versions) != 1 || glibc.Versions[0].Version != "2.40" {
		t.Errorf("glibc versions = %+v, want only 2.40", glibc.Versions)
	}
}

func TestDiscoverGNUError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv.Close()

	if _, err := NewGNUFromClient(srv.URL, srv.Client()).Discover(context.Background()); err == nil {
		t.Error("expected error on 404")
	}
}
