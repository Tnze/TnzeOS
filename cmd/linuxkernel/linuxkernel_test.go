package main

import (
	"testing"

	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestNew(t *testing.T) {
	pkg, err := newKernel(common.Prebuilt(), kernelOptions{
		Arch:      "x86",
		Defconfig: "tinyconfig",
	})
	if err != nil {
		t.Fatalf("newKernel: %v", err)
	}
	if pkg.Descriptor().Name != "linux" {
		t.Fatalf("descriptor name = %q, want linux", pkg.Descriptor().Name)
	}
}
