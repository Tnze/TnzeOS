package skalibs

import (
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/pkgs/source"
)

func TestCrossDescriptorSysdeps(t *testing.T) {
	p := &SkalibsPkg{
		Source: &source.SourcePkg{Name: "skalibs", Version: Version},
		Target: "aarch64-linux-gnu",
	}
	desc := p.Descriptor()
	for _, want := range crossSysdeps {
		if !strings.Contains(desc.Config, want) {
			t.Errorf("config does not contain %q: %q", want, desc.Config)
		}
	}
}

func TestNativeDescriptorHasNoCrossSysdeps(t *testing.T) {
	p := &SkalibsPkg{
		Source: &source.SourcePkg{Name: "skalibs", Version: Version},
	}
	desc := p.Descriptor()
	for _, opt := range crossSysdeps {
		if strings.Contains(desc.Config, opt) {
			t.Errorf("native config contains cross sysdep %q: %q", opt, desc.Config)
		}
	}
}
