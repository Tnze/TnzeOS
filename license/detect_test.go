package license

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeTarGz(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "demo-1.0.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name: "demo-1.0/" + name,
			Mode: 0o644,
			Size: int64(len(content)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

const mitText = `MIT License

Copyright (c) 2024 Demo Authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`

func TestDetectLicenseFile(t *testing.T) {
	path := makeTarGz(t, map[string]string{
		"LICENSE":  mitText,
		"main.c":   "int main(void) { return 0; }\n",
		"sub/COPY": "not a license file\n",
	})
	d, err := DetectTarball(path)
	if err != nil {
		t.Fatalf("DetectTarball: %v", err)
	}
	if d.Expression != "MIT" {
		t.Fatalf("expression = %q, reason = %q", d.Expression, d.Reason)
	}
	if d.Method != MethodLicenseFile {
		t.Fatalf("method = %q", d.Method)
	}
	if len(d.Files) != 1 || d.Files[0].SourcePath != "LICENSE" {
		t.Fatalf("files = %+v", d.Files)
	}
	if d.Files[0].SHA3 != HashBytes([]byte(mitText)) {
		t.Fatal("license file hash mismatch")
	}
}

func TestDetectSourceScanFallback(t *testing.T) {
	path := makeTarGz(t, map[string]string{
		"src/main.c": "// SPDX-License-Identifier: Apache-2.0\nint main(void) { return 0; }\n",
	})
	d, err := DetectTarball(path)
	if err != nil {
		t.Fatalf("DetectTarball: %v", err)
	}
	if d.Expression != "Apache-2.0" {
		t.Fatalf("expression = %q, reason = %q", d.Expression, d.Reason)
	}
	if d.Method != MethodSourceScan {
		t.Fatalf("method = %q", d.Method)
	}
}

func TestDetectCustomLicense(t *testing.T) {
	custom := "Demo Proprietary License\nYou may only use this software for internal testing.\n"
	path := makeTarGz(t, map[string]string{"LICENSE": custom})
	d, err := DetectTarball(path)
	if err != nil {
		t.Fatalf("DetectTarball: %v", err)
	}
	if !strings.HasPrefix(d.Expression, "LicenseRef-") {
		t.Fatalf("expression = %q, want LicenseRef-*", d.Expression)
	}
	if err := ValidateExpression(d.Expression); err != nil {
		t.Fatalf("custom expression invalid: %v", err)
	}
	if len(d.Files) != 1 || string(d.Files[0].Data) != custom {
		t.Fatalf("custom license text not preserved: %+v", d.Files)
	}
}

func TestDetectUnresolved(t *testing.T) {
	path := makeTarGz(t, map[string]string{
		"main.c": "int main(void) { return 0; }\n",
	})
	d, err := DetectTarball(path)
	if err != nil {
		t.Fatalf("DetectTarball: %v", err)
	}
	if d.Expression != "" {
		t.Fatalf("expression = %q, want unresolved", d.Expression)
	}
	if d.Reason == "" {
		t.Fatal("expected a reason for unresolved license")
	}
}

func TestDetectReuseLicenseDir(t *testing.T) {
	path := makeTarGz(t, map[string]string{
		"LICENSES/MIT.txt": mitText,
		"src/main.c":       "int main(void) { return 0; }\n",
	})
	d, err := DetectTarball(path)
	if err != nil {
		t.Fatalf("DetectTarball: %v", err)
	}
	if d.Expression != "MIT" || d.Method != MethodReuse {
		t.Fatalf("expression = %q method = %q reason = %q", d.Expression, d.Method, d.Reason)
	}
}

func TestApplyHint(t *testing.T) {
	path := makeTarGz(t, map[string]string{"LICENSE": "custom\n"})
	d, err := DetectTarball(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ApplyHint(d, &Hint{Expression: "MIT", Reason: "test override"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Expression != "MIT" || got.Method != MethodOverride || got.Reason != "test override" {
		t.Fatalf("unexpected hint result: %+v", got)
	}
	if _, err := ApplyHint(d, &Hint{Expression: "MIT"}); err == nil {
		t.Fatal("hint without reason should fail")
	}
	if _, err := ApplyHint(d, &Hint{Expression: "not valid", Reason: "x"}); err == nil {
		t.Fatal("invalid hint expression should fail")
	}
}
