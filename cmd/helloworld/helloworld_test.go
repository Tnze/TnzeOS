package main

import (
	"testing"

	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestNew(t *testing.T) {
	pkg, err := newHelloWorld(common.Prebuilt())
	if err != nil {
		t.Fatalf("newHelloWorld: %v", err)
	}
	if pkg.Descriptor().Name != "helloworld" {
		t.Fatalf("descriptor name = %q, want helloworld", pkg.Descriptor().Name)
	}
}
