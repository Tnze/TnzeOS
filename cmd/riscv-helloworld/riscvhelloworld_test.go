package main

import (
	"testing"

	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestNew(t *testing.T) {
	pkg, err := newRISCVHelloWorld(common.Prebuilt())
	if err != nil {
		t.Fatalf("newRISCVHelloWorld: %v", err)
	}
	if pkg.Descriptor().Name != "riscv-helloworld" {
		t.Fatalf("descriptor name = %q, want riscv-helloworld", pkg.Descriptor().Name)
	}
}
