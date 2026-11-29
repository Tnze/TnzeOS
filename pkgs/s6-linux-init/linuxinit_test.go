package s6linuxinit

import (
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/pkgs/source"
)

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
	if !strings.Contains(desc.Config, "--with-sysdeps=/sysroot/usr/lib/skalibs/sysdeps") {
		t.Fatalf("config does not contain the skalibs sysdeps path: %q", desc.Config)
	}
}
