package main

import (
	"testing"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/bundles/bootstrap"
	"github.com/Tnze/TnzeOS/bundles/common"
)

func TestPackPkg(t *testing.T) {
	tests := []struct {
		name string
		opts bootstrap.Options
	}{
		{"native", bootstrap.Options{Arch: "aarch64"}},
		{"cross", bootstrap.Options{Arch: "aarch64", Build: "x86_64-pc-linux-gnu"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prebuilts := common.Prebuilt()
			pubs, err := bootstrap.New(prebuilts, tt.opts)
			if err != nil {
				t.Fatalf("bootstrap.New: %v", err)
			}

			items := make([]Item, 0, len(pubs))
			for _, p := range pubs {
				items = append(items, Item{Built: p.Built, As: p.As})
			}
			pack := &PackPkg{Packages: items, Name: "bootstrap"}
			if err := build.Fill(pack, prebuilts); err != nil {
				t.Fatalf("Fill: %v", err)
			}
			if got := pack.Descriptor().Name; got != "bootstrap" {
				t.Fatalf("descriptor name = %q, want bootstrap", got)
			}
			if len(pack.Descriptor().InputDeps) != len(items) {
				t.Fatalf("input deps = %d, want %d", len(pack.Descriptor().InputDeps), len(items))
			}
		})
	}
}
