package license

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	spdxDirectiveRe = regexp.MustCompile(`(?i)SPDX-License-Identifier:\s*([^\r\n]+)`)
	laterGrantRe    = regexp.MustCompile(`(?i)(?:either\s+)?version\s+([0-9]+(?:\.[0-9]+)?)(?:\s+of\s+the\s+license)?,?\s*(?:or\s+)?\(?at\s+your\s+option\)?\s+any\s+later\s+version`)
	onlyGrantRe     = regexp.MustCompile(`(?i)version\s+([0-9]+(?:\.[0-9]+)?)\s+(?:of\s+the\s+license\s+)?only`)
)

func cleanDirectiveValue(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "*/")
	s = strings.TrimSuffix(s, "-->")
	s = strings.TrimSpace(s)
	return NormalizeExpression(s)
}

func spdxDirectives(data []byte) []string {
	var out []string
	for _, m := range spdxDirectiveRe.FindAllStringSubmatch(string(data), -1) {
		value := cleanDirectiveValue(m[1])
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func normalizeVersion(v string) string {
	parts := strings.Split(v, ".")
	for len(parts) > 1 && parts[len(parts)-1] == "0" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, ".")
}

func sameVersion(a, b string) bool {
	return normalizeVersion(a) == normalizeVersion(b)
}

func gnuFamilyAndVersion(base string) (family, version string, ok bool) {
	for _, f := range []string{"AGPL", "LGPL", "GPL"} {
		if version, ok := strings.CutPrefix(base, f+"-"); ok {
			return f, version, true
		}
	}
	return "", "", false
}

func detectFamilyNear(sample string, idx int) string {
	start := max(idx-300, 0)
	end := min(idx+300, len(sample))
	part := strings.ToLower(sample[start:end])
	switch {
	case strings.Contains(part, "affero"):
		return "AGPL"
	case strings.Contains(part, "lesser") || strings.Contains(part, "library general public"):
		return "LGPL"
	case strings.Contains(part, "general public license"):
		return "GPL"
	default:
		return ""
	}
}

// cleanSampleText strips line-leading comment markers so wrapped license
// notices can be matched as plain sentences.
func cleanSampleText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for line := range strings.SplitSeq(s, "\n") {
		line = strings.TrimSpace(line)
		for {
			changed := false
			for _, prefix := range []string{"//", "/*", "*/", "--", "#", "*", ";"} {
				if rest, ok := strings.CutPrefix(line, prefix); ok {
					line = strings.TrimSpace(rest)
					changed = true
				}
			}
			if !changed {
				break
			}
		}
		line = strings.TrimSpace(strings.TrimSuffix(line, "*/"))
		b.WriteString(line)
		b.WriteByte(' ')
	}
	return b.String()
}

// resolveOnlyOrLater inspects a bounded source sample to resolve whether a
// GNU family license is -only or -or-later.
func resolveOnlyOrLater(base string, samples []string) (orLater bool, ok bool) {
	family, version, ok := gnuFamilyAndVersion(base)
	if !ok {
		return false, false
	}

	var laterVotes, onlyVotes int
	for _, raw := range samples {
		sample := cleanSampleText(raw)
		for _, expr := range spdxDirectives([]byte(sample)) {
			if strings.Contains(expr, base+"-or-later") {
				laterVotes++
			}
			if strings.Contains(expr, base+"-only") {
				onlyVotes++
			}
		}
		for _, m := range laterGrantRe.FindAllStringSubmatchIndex(sample, -1) {
			v := sample[m[2]:m[3]]
			if !sameVersion(v, version) {
				continue
			}
			if f := detectFamilyNear(sample, m[0]); f != "" && f != family {
				continue
			}
			laterVotes++
		}
		for _, m := range onlyGrantRe.FindAllStringSubmatchIndex(sample, -1) {
			v := sample[m[2]:m[3]]
			if !sameVersion(v, version) {
				continue
			}
			if f := detectFamilyNear(sample, m[0]); f != "" && f != family {
				continue
			}
			onlyVotes++
		}
	}
	switch {
	case laterVotes > 0 && onlyVotes == 0:
		return true, true
	case onlyVotes > 0 && laterVotes == 0:
		return false, true
	default:
		return false, false
	}
}

func customLicenseRef(data []byte) string {
	return "LicenseRef-" + HashBytes(data)[:16]
}

type fileExprResult struct {
	expr   string
	method Method
	reason string
}

func expressionFromLicenseFile(f scannedFile, samples []string, reuse bool) fileExprResult {
	if reuse {
		base := strings.TrimSuffix(f.rel[strings.LastIndex(f.rel, "/")+1:], ".txt")
		expr := base
		if err := ValidateExpression(expr); err == nil {
			return fileExprResult{expr: expr, method: MethodReuse}
		}
	}

	directives := spdxDirectives(f.data)
	if len(directives) > 0 {
		unique := make(map[string]struct{})
		var exprs []string
		for _, expr := range directives {
			if err := ValidateExpression(expr); err != nil {
				return fileExprResult{reason: err.Error()}
			}
			if _, ok := unique[expr]; !ok {
				unique[expr] = struct{}{}
				exprs = append(exprs, expr)
			}
		}
		if len(exprs) == 1 {
			return fileExprResult{expr: exprs[0], method: MethodLicenseFile}
		}
		sort.Strings(exprs)
		return fileExprResult{reason: fmt.Sprintf("%s has conflicting SPDX-License-Identifier directives: %s", f.rel, strings.Join(exprs, ", "))}
	}

	matches, err := classifyLicenseText(f.data)
	if err != nil {
		return fileExprResult{reason: fmt.Sprintf("classify %s: %v", f.rel, err)}
	}
	if len(matches) > 0 {
		name := matches[0].name
		tpl, ok := lookupLicenseTemplate(name)
		if !ok {
			return fileExprResult{expr: customLicenseRef(f.data), method: MethodLicenseFile}
		}
		expr := applyTemplate(tpl, func(base string) (bool, bool) {
			return resolveOnlyOrLater(base, samples)
		})
		if expr == "" {
			return fileExprResult{reason: fmt.Sprintf("%s matches %s but -only/-or-later could not be determined", f.rel, name)}
		}
		if err := ValidateExpression(expr); err != nil {
			return fileExprResult{reason: fmt.Sprintf("%s: %v", f.rel, err)}
		}
		return fileExprResult{expr: expr, method: MethodLicenseFile}
	}

	return fileExprResult{expr: customLicenseRef(f.data), method: MethodLicenseFile}
}

func sourceScanExpression(samples []string) fileExprResult {
	unique := make(map[string]struct{})
	var exprs []string
	for _, sample := range samples {
		for _, expr := range spdxDirectives([]byte(sample)) {
			if err := ValidateExpression(expr); err != nil {
				return fileExprResult{reason: fmt.Sprintf("invalid SPDX-License-Identifier in source scan: %v", err)}
			}
			if _, ok := unique[expr]; !ok {
				unique[expr] = struct{}{}
				exprs = append(exprs, expr)
			}
		}
	}
	if len(exprs) == 1 {
		return fileExprResult{expr: exprs[0], method: MethodSourceScan}
	}
	if len(exprs) > 1 {
		sort.Strings(exprs)
		return fileExprResult{reason: fmt.Sprintf("source scan found multiple licenses: %s", strings.Join(exprs, ", "))}
	}
	return fileExprResult{reason: "no license file found and source scan found no SPDX-License-Identifier"}
}

func materialFiles(lists ...[]scannedFile) []MaterialFile {
	seen := make(map[string]struct{})
	var files []MaterialFile
	for _, list := range lists {
		for _, f := range list {
			if _, ok := seen[f.rel]; ok {
				continue
			}
			seen[f.rel] = struct{}{}
			files = append(files, MaterialFile{
				SourcePath: f.rel,
				SHA3:       HashBytes(f.data),
				Size:       int64(len(f.data)),
				Kind:       f.kind,
				Data:       f.data,
			})
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].SourcePath < files[j].SourcePath
	})
	return files
}

// DetectTarball extracts license evidence and determines a license expression
// from a source tarball.
func DetectTarball(path string) (*Detection, error) {
	scan, err := scanTarball(path)
	if err != nil {
		return nil, err
	}

	var licenseFiles []scannedFile
	reuse := false
	switch {
	case len(scan.primaryLicenses) > 0 || len(scan.reuseLicenses) > 0:
		licenseFiles = append(licenseFiles, scan.primaryLicenses...)
		licenseFiles = append(licenseFiles, scan.reuseLicenses...)
		reuse = len(scan.primaryLicenses) == 0 && len(scan.reuseLicenses) > 0
	case len(scan.fallback) > 0:
		licenseFiles = append(licenseFiles, scan.fallback...)
	}

	files := materialFiles(
		licenseFiles,
		scan.rootMaterials,
		scan.fallbackMat,
		scan.auxLicenses,
	)
	d := &Detection{Files: files}

	if len(licenseFiles) == 0 {
		res := sourceScanExpression(scan.samples)
		d.Expression = res.expr
		d.Method = res.method
		d.Reason = res.reason
		return d, nil
	}

	unique := make(map[string]struct{})
	var exprs []string
	var failures []string
	for _, f := range licenseFiles {
		res := expressionFromLicenseFile(f, scan.samples, reuse)
		if res.expr == "" {
			if res.reason != "" {
				failures = append(failures, res.reason)
			}
			continue
		}
		if _, ok := unique[res.expr]; !ok {
			unique[res.expr] = struct{}{}
			exprs = append(exprs, res.expr)
		}
	}
	if len(failures) > 0 {
		d.Reason = strings.Join(failures, "; ")
		return d, nil
	}
	if len(exprs) == 1 {
		d.Expression = exprs[0]
		if reuse {
			d.Method = MethodReuse
		} else {
			d.Method = MethodLicenseFile
		}
		return d, nil
	}
	sort.Strings(exprs)
	d.Reason = "multiple licenses found in source package: " + strings.Join(exprs, ", ")
	return d, nil
}
