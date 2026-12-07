package utillinux

import (
	"testing"

	"github.com/Tnze/TnzeOS/pkgs/source"
)

func TestDescriptor(t *testing.T) {
	p := &UtilLinuxPkg{
		Source: &source.SourcePkg{Name: "util-linux", Version: "2.42.4"},
		Build:  "x86_64-pc-linux-gnu",
		Host:   "aarch64-linux-gnu",
	}
	desc := p.Descriptor()
	if desc.Name != "util-linux" {
		t.Fatalf("name = %q, want util-linux", desc.Name)
	}
	if desc.Version != "2.42.4" {
		t.Fatalf("version = %q, want 2.42.4", desc.Version)
	}
}
