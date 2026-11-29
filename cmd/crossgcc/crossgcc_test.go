package main

import (
	"testing"

	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestNew(t *testing.T) {
	pkg, err := newCrossGCC(common.Prebuilt(), crossOptions{
		Target:     "aarch64-linux-gnu",
		KernelArch: "arm64",
		Build:      "x86_64-pc-linux-gnu",
	})
	if err != nil {
		t.Fatalf("newCrossGCC: %v", err)
	}
	if pkg.Descriptor().Name != "gcc" {
		t.Fatalf("descriptor name = %q, want gcc", pkg.Descriptor().Name)
	}
}
