package musl

import (
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const Version = "1.2.6"

func TestIdentity(t *testing.T) {
	p := &MuslPkg{
		Source: &source.SourcePkg{
			PkgName:    "musl",
			PkgVersion: Version,
			Path:       "dl/musl-1.2.6.tar.gz",
		},
	}
	if p.Name() != "musl" {
		t.Fatalf("Name() = %q, want musl", p.Name())
	}
	if p.Version() != Version {
		t.Fatalf("Version() = %q, want %q", p.Version(), Version)
	}
	if p.Category() != build.CategoryDefault {
		t.Fatalf("Category() = %v, want default", p.Category())
	}

	renamed := &MuslPkg{Source: p.Source, PkgName: "musl-custom"}
	if renamed.Name() != "musl-custom" {
		t.Fatalf("Name() = %q, want musl-custom", renamed.Name())
	}
}

// The default prefix and syslibdir must resolve to the same values as the
// explicit configuration.
func TestDefaultConfigFlags(t *testing.T) {
	a := &MuslPkg{}
	b := &MuslPkg{Prefix: "/usr", Syslibdir: "/lib"}
	if a.prefix() != b.prefix() {
		t.Errorf("prefix() = %q, want %q", a.prefix(), b.prefix())
	}
	if a.syslibdir() != b.syslibdir() {
		t.Errorf("syslibdir() = %q, want %q", a.syslibdir(), b.syslibdir())
	}
}
