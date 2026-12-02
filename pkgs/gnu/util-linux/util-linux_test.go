package utillinux

import (
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/pkgs/source"
)

func TestRootfsDescriptor(t *testing.T) {
	p := &RootfsPkg{
		Source: &source.SourcePkg{Name: "util-linux", Version: Version},
		Target: "aarch64-linux-gnu",
		Build:  "x86_64-pc-linux-gnu",
	}
	desc := p.Descriptor()
	if desc.Name != "util-linux-rootfs" {
		t.Fatalf("name = %q, want util-linux-rootfs", desc.Name)
	}
	if desc.Version != Version {
		t.Fatalf("version = %q, want %q", desc.Version, Version)
	}
	for _, want := range []string{
		"--enable-mount", "--enable-agetty",
		"--disable-makeinstall-chown", "--disable-makeinstall-setuid",
		"--host=aarch64-linux-gnu", "--build=x86_64-pc-linux-gnu",
	} {
		if !strings.Contains(desc.Config, want) {
			t.Errorf("config does not contain %q: %q", want, desc.Config)
		}
	}
}
