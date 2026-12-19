package s6linuxinit

import (
	"crypto/sha3"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const Version = "1.2.0.2"

func hashDesc(desc *build.PkgDesc) string {
	h := sha3.New256()
	desc.Hash(h)
	return string(h.Sum(nil))
}

func TestDescriptor(t *testing.T) {
	p := &S6LinuxInitPkg{
		Source: &source.SourcePkg{
			Name:    "s6-linux-init",
			Version: Version,
			Path:    "dl/s6-linux-init-1.2.0.2.tar.gz",
		},
	}
	desc := p.Descriptor()
	if desc.Name != "s6-linux-init" {
		t.Fatalf("name = %q, want s6-linux-init", desc.Name)
	}
	if desc.Version != Version {
		t.Fatalf("version = %q, want %q", desc.Version, Version)
	}
	if desc.ExtraConfig == nil {
		t.Fatal("ExtraConfig is nil")
	}
	// The hash must be stable and must change with the target.
	nativeHash := hashDesc(desc)
	if nativeHash != hashDesc(p.Descriptor()) {
		t.Error("descriptor hash is not stable")
	}
	cross := &S6LinuxInitPkg{
		Source: p.Source,
		Target: "aarch64-linux-gnu",
	}
	if hashDesc(cross.Descriptor()) == nativeHash {
		t.Error("cross build has the same hash as native build")
	}
}
