package autoconf

import (
	"slices"
	"testing"
)

func TestCrossArgs(t *testing.T) {
	tests := []struct {
		name  string
		host  string
		build string
		want  []string
	}{
		{"native", "", "", nil},
		{"cross", "aarch64-linux-gnu", "", []string{
			"--host=aarch64-linux-gnu", "CC=aarch64-linux-gnu-gcc",
		}},
		{"canadian", "aarch64-linux-gnu", "x86_64-pc-linux-gnu", []string{
			"--host=aarch64-linux-gnu", "CC=aarch64-linux-gnu-gcc",
			"--build=x86_64-pc-linux-gnu", "CC_FOR_BUILD=gcc", "BUILD_CC=gcc",
		}},
		{"host equals build", "aarch64-linux-gnu", "aarch64-linux-gnu", []string{
			"--host=aarch64-linux-gnu", "CC=aarch64-linux-gnu-gcc",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CrossArgs(tt.host, tt.build); !slices.Equal(got, tt.want) {
				t.Errorf("CrossArgs(%q, %q) = %q, want %q", tt.host, tt.build, got, tt.want)
			}
		})
	}
}
