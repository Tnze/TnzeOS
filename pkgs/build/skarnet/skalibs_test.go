package skarnet

import (
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const skalibsVersion = "2.16.0.0"

func TestSkalibsIdentity(t *testing.T) {
	src := &source.SourcePkg{PkgName: "skalibs", PkgVersion: skalibsVersion}
	p := &SkalibsPkg{Source: src}
	if p.Name() != "skalibs" {
		t.Fatalf("Name() = %q, want skalibs", p.Name())
	}
	if p.Version() != skalibsVersion {
		t.Fatalf("Version() = %q, want %q", p.Version(), skalibsVersion)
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
	if args := native.args(); len(args) != 1 || args[0] != "--prefix=/usr" {
		t.Fatalf("native args = %v, want only --prefix=/usr", args)
	}
	cross := &SkalibsPkg{Target: "aarch64-linux-gnu"}
	if len(cross.args()) <= len(native.args()) {
		t.Fatalf("cross args = %v, want extra sysdeps", cross.args())
	}
}
