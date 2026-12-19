package skalibs

import (
	"crypto/sha3"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const Version = "2.16.0.0"

func hashDesc(desc *build.PkgDesc) string {
	h := sha3.New256()
	desc.Hash(h)
	return string(h.Sum(nil))
}

// The cross sysdeps are selected by Target inside Descriptor, so a cross build
// must have a different hash from a native one, and the hash must be stable.
func TestDescriptorHash(t *testing.T) {
	src := func() *source.SourcePkg {
		return &source.SourcePkg{Name: "skalibs", Version: Version}
	}
	native := &SkalibsPkg{Source: src()}
	cross := &SkalibsPkg{Source: src(), Target: "aarch64-linux-gnu"}

	nativeHash := hashDesc(native.Descriptor())
	if nativeHash != hashDesc(native.Descriptor()) {
		t.Error("native descriptor hash is not stable")
	}
	crossHash := hashDesc(cross.Descriptor())
	if crossHash != hashDesc(cross.Descriptor()) {
		t.Error("cross descriptor hash is not stable")
	}
	if nativeHash == crossHash {
		t.Error("cross build has the same hash as native build")
	}
}

// Two cross builds with the same target must have the same hash, even though
// the same target may also select different dependencies. Here we only check
// that the configuration part is deterministic.
func TestSameTargetSameHash(t *testing.T) {
	src := func() *source.SourcePkg {
		return &source.SourcePkg{Name: "skalibs", Version: Version}
	}
	a := &SkalibsPkg{Source: src(), Target: "aarch64-linux-gnu"}
	b := &SkalibsPkg{Source: src(), Target: "aarch64-linux-gnu"}
	if hashDesc(a.Descriptor()) != hashDesc(b.Descriptor()) {
		t.Error("same configuration produced different hashes")
	}
}
