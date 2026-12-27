package registries

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func kernelOrgTestServer(t *testing.T) (*httptest.Server, map[string]bool) {
	t.Helper()

	pages := map[string]string{
		"/pub/linux/kernel/people/kdave/btrfs-progs/": `<html><body><pre>
<a href="../">../</a>
<a href="btrfs-progs-v6.17.tar.gz">btrfs-progs-v6.17.tar.gz</a>
<a href="btrfs-progs-v6.17.tar.sign">btrfs-progs-v6.17.tar.sign</a>
<a href="btrfs-progs-v6.17.tar.xz">btrfs-progs-v6.17.tar.xz</a>
<a href="sha256sums.asc">sha256sums.asc</a>
</pre></body></html>`,

		"/pub/linux/kernel/people/tytso/e2fsprogs/": `<html><body><pre>
<a href="../">../</a>
<a href="testing/">testing/</a>
<a href="v1.47.4/">v1.47.4/</a>
</pre></body></html>`,
		"/pub/linux/kernel/people/tytso/e2fsprogs/v1.47.4/": `<html><body><pre>
<a href="../">../</a>
<a href="e2fsprogs-1.47.4.tar.gz">e2fsprogs-1.47.4.tar.gz</a>
<a href="e2fsprogs-1.47.4.tar.sign">e2fsprogs-1.47.4.tar.sign</a>
<a href="e2fsprogs-1.47.4.tar.xz">e2fsprogs-1.47.4.tar.xz</a>
<a href="sha256sums.asc">sha256sums.asc</a>
</pre></body></html>`,

		"/pub/linux/utils/util-linux/": `<html><body><pre>
<a href="../">../</a>
<a href="v2.42/">v2.42/</a>
</pre></body></html>`,
		"/pub/linux/utils/util-linux/v2.42/": `<html><body><pre>
<a href="../">../</a>
<a href="util-linux-2.42.tar.gz">util-linux-2.42.tar.gz</a>
<a href="util-linux-2.42.tar.sign">util-linux-2.42.tar.sign</a>
<a href="util-linux-2.42.tar.xz">util-linux-2.42.tar.xz</a>
<a href="util-linux-2.42.4.tar.gz">util-linux-2.42.4.tar.gz</a>
<a href="util-linux-2.42.4.tar.sign">util-linux-2.42.4.tar.sign</a>
<a href="util-linux-2.42.4.tar.xz">util-linux-2.42.4.tar.xz</a>
</pre></body></html>`,

		"/pub/linux/kernel/": `<html><body><pre>
<a href="../">../</a>
<a href="incr/">incr/</a>
<a href="v7.x/">v7.x/</a>
</pre></body></html>`,
		"/pub/linux/kernel/v7.x/": `<html><body><pre>
<a href="../">../</a>
<a href="ChangeLog-7.3.11">ChangeLog-7.3.11</a>
<a href="linux-7.3.11.tar.gz">linux-7.3.11.tar.gz</a>
<a href="linux-7.3.11.tar.sign">linux-7.3.11.tar.sign</a>
<a href="linux-7.3.11.tar.xz">linux-7.3.11.tar.xz</a>
</pre></body></html>`,

		"/pub/scm/linux/kernel/git/xiang/erofs-utils.git/refs/tags": `<html><body><table>
<tr><td><a href='/pub/scm/linux/kernel/git/xiang/erofs-utils.git/tag/?h=v1.9.4'>v1.9.4</a></td>
<td><a href='/pub/scm/linux/kernel/git/xiang/erofs-utils.git/snapshot/erofs-utils-1.9.4.tar.gz'>erofs-utils-1.9.4.tar.gz</a></td></tr>
<tr><td><a href='/pub/scm/linux/kernel/git/xiang/erofs-utils.git/tag/?h=some-tag'>some-tag</a></td>
<td><a href='/pub/scm/linux/kernel/git/xiang/erofs-utils.git/snapshot/erofs-utils-android-1.0.tar.gz'>erofs-utils-android-1.0.tar.gz</a></td></tr>
</table></body></html>`,

		"/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/refs/tags": `<html><body><table>
<tr><td><a href='/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/tag/?h=1.17.0'>1.17.0</a></td>
<td><a href='/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/snapshot/f2fs-tools-1.17.0.tar.gz'>f2fs-tools-1.17.0.tar.gz</a></td></tr>
<tr><td><a href='/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/tag/?h=v1.16.0'>v1.16.0</a></td>
<td><a href='/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/snapshot/f2fs-tools-1.16.0.tar.gz'>f2fs-tools-1.16.0.tar.gz</a></td></tr>
<tr><td><a href='/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/tag/?h=android-10.0.0_r10'>android-10.0.0_r10</a></td>
<td><a href='/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/snapshot/f2fs-tools-android-10.0.0_r10.tar.gz'>f2fs-tools-android-10.0.0_r10.tar.gz</a></td></tr>
</table></body></html>`,
	}

	var mu sync.Mutex
	requested := make(map[string]bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requested[r.URL.Path] = true
		mu.Unlock()

		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, requested
}

func TestDiscoverKernelOrg(t *testing.T) {
	srv, requested := kernelOrgTestServer(t)

	k := NewKernelOrgFromClient(srv.URL, srv.URL, srv.Client())
	if got := k.Name(); got != "kernel.org" {
		t.Errorf("Name() = %q, want kernel.org", got)
	}
	k.AddDir(KernelOrgDir{
		Name:   "btrfs-utils",
		Path:   "pub/linux/kernel/people/kdave/btrfs-progs",
		Prefix: "btrfs-progs-v",
	})
	k.AddDir(KernelOrgDir{
		Name:    "e2fsprogs",
		Path:    "pub/linux/kernel/people/tytso/e2fsprogs",
		Prefix:  "e2fsprogs-",
		Subdirs: `^v[0-9]`,
	})
	k.AddDir(KernelOrgDir{
		Name:    "util-linux",
		Path:    "pub/linux/utils/util-linux",
		Prefix:  "util-linux-",
		Subdirs: `^v[0-9]`,
	})
	k.AddDir(KernelOrgDir{
		Name:    "linux",
		Path:    "pub/linux/kernel",
		Prefix:  "linux-",
		Subdirs: `^v[0-9]+\.x$`,
	})
	k.AddGit("erofs-utils", "pub/scm/linux/kernel/git/xiang/erofs-utils.git")
	k.AddGit("f2fs-tools", "pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git")

	pkgs, err := k.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(pkgs), 6; got != want {
		t.Fatalf("got %d packages, want %d: %+v", got, want, pkgs)
	}
	byName := make(map[string]Package, len(pkgs))
	for _, p := range pkgs {
		byName[p.Name] = p
	}

	versions := func(name string) map[string]Version {
		t.Helper()
		pkg, ok := byName[name]
		if !ok {
			t.Fatalf("package %q not found", name)
		}
		m := make(map[string]Version, len(pkg.Versions))
		for _, v := range pkg.Versions {
			m[v.Version] = v
		}
		return m
	}

	btrfs := versions("btrfs-utils")
	if len(btrfs) != 1 {
		t.Fatalf("btrfs-utils versions = %+v, want 1", btrfs)
	}
	if v := btrfs["6.17"]; v.URL != srv.URL+"/pub/linux/kernel/people/kdave/btrfs-progs/btrfs-progs-v6.17.tar.xz" ||
		v.Sig != srv.URL+"/pub/linux/kernel/people/kdave/btrfs-progs/btrfs-progs-v6.17.tar.sign" {
		t.Errorf("btrfs-utils 6.17 = %+v", v)
	}

	e2fs := versions("e2fsprogs")
	if len(e2fs) != 1 {
		t.Fatalf("e2fsprogs versions = %+v, want 1", e2fs)
	}
	if v := e2fs["1.47.4"]; v.URL != srv.URL+"/pub/linux/kernel/people/tytso/e2fsprogs/v1.47.4/e2fsprogs-1.47.4.tar.xz" ||
		v.Sig != srv.URL+"/pub/linux/kernel/people/tytso/e2fsprogs/v1.47.4/e2fsprogs-1.47.4.tar.sign" {
		t.Errorf("e2fsprogs 1.47.4 = %+v", v)
	}

	utilLinux := versions("util-linux")
	if len(utilLinux) != 2 {
		t.Fatalf("util-linux versions = %+v, want 2", utilLinux)
	}
	for _, ver := range []string{"2.42", "2.42.4"} {
		if v := utilLinux[ver]; !strings.HasSuffix(v.URL, "/v2.42/util-linux-"+ver+".tar.xz") {
			t.Errorf("util-linux %s URL = %q", ver, v.URL)
		}
	}

	linux := versions("linux")
	if len(linux) != 1 {
		t.Fatalf("linux versions = %+v, want 1", linux)
	}
	if v := linux["7.3.11"]; v.URL != srv.URL+"/pub/linux/kernel/v7.x/linux-7.3.11.tar.xz" ||
		v.Sig != srv.URL+"/pub/linux/kernel/v7.x/linux-7.3.11.tar.sign" {
		t.Errorf("linux 7.3.11 = %+v", v)
	}

	erofs := versions("erofs-utils")
	if len(erofs) != 1 {
		t.Fatalf("erofs-utils versions = %+v, want 1", erofs)
	}
	if v := erofs["1.9.4"]; v.URL != srv.URL+"/pub/scm/linux/kernel/git/xiang/erofs-utils.git/snapshot/erofs-utils-1.9.4.tar.gz" {
		t.Errorf("erofs-utils 1.9.4 = %+v", v)
	}

	f2fs := versions("f2fs-tools")
	if len(f2fs) != 2 {
		t.Fatalf("f2fs-tools versions = %+v, want 2", f2fs)
	}
	if v := f2fs["1.17.0"]; v.URL != srv.URL+"/pub/scm/linux/kernel/git/jaegeuk/f2fs-tools.git/snapshot/f2fs-tools-1.17.0.tar.gz" {
		t.Errorf("f2fs-tools 1.17.0 = %+v", v)
	}

	if requested["/pub/linux/kernel/incr/"] {
		t.Error("incr/ should not be crawled")
	}
	if requested["/pub/linux/kernel/people/tytso/e2fsprogs/testing/"] {
		t.Error("testing/ should not be crawled")
	}
}

func TestKernelOrgErrors(t *testing.T) {
	t.Run("invalid subdir pattern", func(t *testing.T) {
		k := NewKernelOrgFromClient("https://example.com/", "https://example.com/", http.DefaultClient)
		k.AddDir(KernelOrgDir{Name: "foo", Path: "foo", Subdirs: "["})
		if _, err := k.Discover(context.Background()); err == nil {
			t.Error("expected error for invalid subdir pattern")
		}
	})

	t.Run("fetch error", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		defer srv.Close()
		k := NewKernelOrgFromClient(srv.URL, srv.URL, srv.Client())
		k.AddDir(KernelOrgDir{Name: "foo", Path: "foo"})
		if _, err := k.Discover(context.Background()); err == nil {
			t.Error("expected error for 404")
		}
	})

	t.Run("no matching tarballs", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `<a href="README">README</a>`)
		}))
		defer srv.Close()
		k := NewKernelOrgFromClient(srv.URL, srv.URL, srv.Client())
		k.AddDir(KernelOrgDir{Name: "foo", Path: "foo"})
		if _, err := k.Discover(context.Background()); err == nil {
			t.Error("expected error for no matching tarballs")
		}
	})
}
