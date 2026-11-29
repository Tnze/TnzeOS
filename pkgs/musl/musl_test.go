package musl

import (
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/pkgs/source"
)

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
	if !strings.Contains(desc.Config, "--syslibdir=/lib") {
		t.Fatalf("config does not contain the dynamic linker directory: %q", desc.Config)
	}
}
