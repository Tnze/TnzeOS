package skalibs

import (
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const Version = "2.16.0.0"

func TestIdentity(t *testing.T) {
	src := &source.SourcePkg{PkgName: "skalibs", PkgVersion: Version}
	p := &SkalibsPkg{Source: src}
	if p.Name() != "skalibs" {
		t.Fatalf("Name() = %q, want skalibs", p.Name())
	}
	if p.Version() != Version {
		t.Fatalf("Version() = %q, want %q", p.Version(), Version)
	}
	if p.Category() != build.CategoryDefault {
		t.Fatalf("Category() = %v, want default", p.Category())
	}

	renamed := &SkalibsPkg{Source: src, PkgName: "skalibs-custom"}
	if renamed.Name() != "skalibs-custom" {
		t.Fatalf("Name() = %q, want skalibs-custom", renamed.Name())
	}
}

func TestCrossArgs(t *testing.T) {
	native := &SkalibsPkg{}
	if len(native.args()) != len(configureArgs) {
		t.Fatalf("native args = %v, want only configureArgs", native.args())
	}
	cross := &SkalibsPkg{Target: "aarch64-linux-gnu"}
	if len(cross.args()) <= len(configureArgs) {
		t.Fatalf("cross args = %v, want extra sysdeps", cross.args())
	}
}
