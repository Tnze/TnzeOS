package gcc

import "testing"

func TestCanadian(t *testing.T) {
	tests := []struct {
		name string
		pkg  GCCPkg
		want bool
	}{
		{"native", GCCPkg{}, false},
		{"target only", GCCPkg{Target: "aarch64-linux-gnu"}, false},
		{"canadian", GCCPkg{Target: "aarch64-linux-gnu", Build: "x86_64-pc-linux-gnu"}, true},
		{"same triplet", GCCPkg{Target: "aarch64-linux-gnu", Build: "aarch64-linux-gnu"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pkg.canadian(); got != tt.want {
				t.Errorf("canadian() = %v, want %v", got, tt.want)
			}
		})
	}
}
