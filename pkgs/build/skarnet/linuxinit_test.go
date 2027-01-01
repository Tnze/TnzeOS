package skarnet

import (
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const s6LinuxInitVersion = "1.2.0.2"

func TestS6LinuxInitIdentity(t *testing.T) {
	p := &S6LinuxInitPkg{
		Source: &source.SourcePkg{
			PkgName:    "s6-linux-init",
			PkgVersion: s6LinuxInitVersion,
			Path:       "dl/s6-linux-init-1.2.0.2.tar.gz",
		},
	}
	if p.Name() != "s6-linux-init" {
		t.Fatalf("Name() = %q, want s6-linux-init", p.Name())
	}
	if p.Version() != s6LinuxInitVersion {
		t.Fatalf("Version() = %q, want %q", p.Version(), s6LinuxInitVersion)
	}
	if p.Category() != build.CategoryDefault {
		t.Fatalf("Category() = %v, want default", p.Category())
	}

	renamed := &S6LinuxInitPkg{Source: p.Source, PkgName: "s6-linux-init-custom"}
	if renamed.Name() != "s6-linux-init-custom" {
		t.Fatalf("Name() = %q, want s6-linux-init-custom", renamed.Name())
	}
}
