package musl

import (
	"crypto/sha3"
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/autoconf"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

// Version is a test fixture: the production recipe derives the version from
// the source tarball.
const Version = "1.2.6"

func hashDesc(desc *build.PkgDesc) string {
	h := sha3.New256()
	desc.Hash(h)
	return string(h.Sum(nil))
}

func TestDescriptor(t *testing.T) {
	p := &MuslPkg{
		Source: &source.SourcePkg{
			Name:    "musl",
			Version: Version,
			Path:    "dl/musl-1.2.6.tar.gz",
		},
	}
	desc := p.Descriptor()
	if desc.Name != "musl" {
		t.Fatalf("name = %q, want musl", desc.Name)
	}
	if desc.Version != Version {
		t.Fatalf("version = %q, want %q", desc.Version, Version)
	}
	if desc.ExtraConfig == nil {
		t.Fatal("ExtraConfig is nil")
	}
}

// The default prefix and syslibdir are resolved inside Descriptor, so the
// configure flags are identical for default and explicit configuration. The
// identity hash also covers the raw fields, which the reflection hashes as
// written, so only the flags part can be compared here.
func TestDefaultConfigFlags(t *testing.T) {
	src := func() *source.SourcePkg {
		return &source.SourcePkg{Name: "musl", Version: Version}
	}
	h := sha3.New256()
	autoconf.Config(h, []string{
		"--prefix=" + (&MuslPkg{Source: src()}).prefix(),
		"--syslibdir=" + (&MuslPkg{Source: src()}).syslibdir(),
	}, nil)
	want := string(h.Sum(nil))

	h.Reset()
	autoconf.Config(h, []string{
		"--prefix=" + (&MuslPkg{Source: src(), Prefix: "/usr", Syslibdir: "/lib"}).prefix(),
		"--syslibdir=" + (&MuslPkg{Source: src(), Prefix: "/usr", Syslibdir: "/lib"}).syslibdir(),
	}, nil)
	if got := string(h.Sum(nil)); got != want {
		t.Errorf("resolved configure flags differ:\n got %x\nwant %x", got, want)
	}
}

// Different configuration must produce different hashes.
func TestConfigAffectsHash(t *testing.T) {
	src := func() *source.SourcePkg {
		return &source.SourcePkg{Name: "musl", Version: Version}
	}
	native := &MuslPkg{Source: src()}
	cross := &MuslPkg{Source: src(), Target: "aarch64-linux-gnu"}
	crossSyslib := &MuslPkg{Source: src(), Syslibdir: "/lib64"}
	nativeHash := hashDesc(native.Descriptor())
	if crossHash := hashDesc(cross.Descriptor()); nativeHash == crossHash {
		t.Error("cross build has the same hash as native build")
	}
	if syslibHash := hashDesc(crossSyslib.Descriptor()); nativeHash == syslibHash {
		t.Error("different syslibdir has the same hash")
	}
}
