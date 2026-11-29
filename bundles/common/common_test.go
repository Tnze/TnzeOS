package common

import "testing"

func TestPrebuiltBundles(t *testing.T) {
	p := Prebuilt()
	if p.Base == nil {
		t.Fatal("base bundle is nil")
	}
	if p.Sysroot == nil {
		t.Fatal("sysroot bundle is nil")
	}

	// A bundle resolves its own name to itself, and member names to members.
	if pkg, ok := p.Base.Provide("base"); !ok || pkg != p.Base {
		t.Fatalf("base does not provide itself")
	}
	if pkg, ok := p.Base.Provide("bash"); !ok || pkg.Descriptor().Name != "bash" {
		t.Fatalf("base does not provide bash")
	}
	if pkg, ok := p.Sysroot.Provide("sysroot"); !ok || pkg != p.Sysroot {
		t.Fatalf("sysroot does not provide itself")
	}
	if pkg, ok := p.Sysroot.Provide("glibc"); !ok || pkg.Descriptor().Name != "glibc" {
		t.Fatalf("sysroot does not provide glibc")
	}
}
