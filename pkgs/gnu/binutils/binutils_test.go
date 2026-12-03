package binutils

import (
	"slices"
	"testing"
)

func TestArgs(t *testing.T) {
	tests := []struct {
		name string
		pkg  BinutilsPkg
		want []string
	}{
		{
			name: "native",
			pkg:  BinutilsPkg{},
			want: []string{"--prefix=/usr", "--disable-multilib", "--disable-nls", "--disable-werror"},
		},
		{
			name: "cross",
			pkg:  BinutilsPkg{Target: "aarch64-linux-gnu"},
			want: []string{
				"--prefix=/usr", "--disable-multilib", "--disable-nls", "--disable-werror",
				"--target=aarch64-linux-gnu",
			},
		},
		{
			name: "canadian",
			pkg: BinutilsPkg{
				Target: "aarch64-linux-gnu",
				Host:   "aarch64-linux-gnu",
				Build:  "x86_64-pc-linux-gnu",
			},
			want: []string{
				"--prefix=/usr", "--disable-multilib", "--disable-nls", "--disable-werror",
				"--target=aarch64-linux-gnu",
				"--host=aarch64-linux-gnu", "CC=aarch64-linux-gnu-gcc",
				"--build=x86_64-pc-linux-gnu", "CC_FOR_BUILD=gcc", "BUILD_CC=gcc",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pkg.args(); !slices.Equal(got, tt.want) {
				t.Errorf("args() = %q, want %q", got, tt.want)
			}
		})
	}
}
