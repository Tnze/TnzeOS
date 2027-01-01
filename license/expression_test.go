package license

import "testing"

func TestValidateExpression(t *testing.T) {
	valid := []string{
		"MIT",
		"Apache-2.0 WITH LLVM-exception",
		"GPL-3.0-or-later WITH GCC-exception-3.1",
		"GPL-2.0-or-later OR LGPL-3.0-or-later",
		"(MIT AND BSD-3-Clause) OR Apache-2.0",
		"LicenseRef-custom-1",
		"LicenseRef-custom-1+",
		"GPL-2.0+",
	}
	for _, expr := range valid {
		if err := ValidateExpression(expr); err != nil {
			t.Errorf("ValidateExpression(%q) unexpected error: %v", expr, err)
		}
	}

	invalid := []string{
		"",
		"MIT OR",
		"OR MIT",
		"MIT AND (Apache-2.0",
		"MIT WITH",
		"Not-A-Real-License",
		"Apache-2.0 WITH Not-An-Exception",
		"MIT mit",
	}
	for _, expr := range invalid {
		if err := ValidateExpression(expr); err == nil {
			t.Errorf("ValidateExpression(%q) expected error", expr)
		}
	}
}

func TestNormalizeExpression(t *testing.T) {
	got := NormalizeExpression("  MIT   OR\tApache-2.0  ")
	if got != "MIT OR Apache-2.0" {
		t.Fatalf("NormalizeExpression = %q", got)
	}
}
