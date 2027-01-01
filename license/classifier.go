package license

import (
	"sort"
	"sync"

	classifier "github.com/google/licenseclassifier/v2"
	"github.com/google/licenseclassifier/v2/assets"
)

var (
	classifierOnce sync.Once
	classifierInst *classifier.Classifier
	classifierErr  error
)

func defaultClassifier() (*classifier.Classifier, error) {
	classifierOnce.Do(func() {
		classifierInst, classifierErr = assets.DefaultClassifier()
	})
	return classifierInst, classifierErr
}

type classifiedLicense struct {
	name       string
	confidence float64
}

// classifyLicenseText identifies standard licenses in a license text file.
func classifyLicenseText(data []byte) ([]classifiedLicense, error) {
	c, err := defaultClassifier()
	if err != nil {
		return nil, err
	}
	results := c.Match(data)
	byName := make(map[string]float64)
	for _, m := range results.Matches {
		if m.MatchType != "License" {
			continue
		}
		if prev, ok := byName[m.Name]; !ok || m.Confidence > prev {
			byName[m.Name] = m.Confidence
		}
	}
	out := make([]classifiedLicense, 0, len(byName))
	for name, conf := range byName {
		out = append(out, classifiedLicense{name: name, confidence: conf})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].confidence != out[j].confidence {
			return out[i].confidence > out[j].confidence
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

type licenseTemplate struct {
	direct    string
	gnuBase   string
	exception string
}

var classifierTemplates = map[string]licenseTemplate{
	// GNU licenses need -only / -or-later resolution from source headers.
	"GPL-1.0":  {gnuBase: "GPL-1.0"},
	"GPL-2.0":  {gnuBase: "GPL-2.0"},
	"GPL-3.0":  {gnuBase: "GPL-3.0"},
	"LGPL-2.0": {gnuBase: "LGPL-2.0"},
	"LGPL-2.1": {gnuBase: "LGPL-2.1"},
	"LGPL-3.0": {gnuBase: "LGPL-3.0"},
	"AGPL-1.0": {gnuBase: "AGPL-1.0"},
	"AGPL-3.0": {gnuBase: "AGPL-3.0"},

	"GPL-2.0-with-GCC-exception":       {gnuBase: "GPL-2.0", exception: "GCC-exception-2.0"},
	"GPL-2.0-with-autoconf-exception":  {gnuBase: "GPL-2.0", exception: "Autoconf-exception-2.0"},
	"GPL-2.0-with-bison-exception":     {gnuBase: "GPL-2.0", exception: "Bison-exception-2.2"},
	"GPL-2.0-with-classpath-exception": {gnuBase: "GPL-2.0", exception: "Classpath-exception-2.0"},
	"GPL-2.0-with-font-exception":      {gnuBase: "GPL-2.0", exception: "Font-exception-2.0"},
	"GPL-3.0-with-GCC-exception":       {gnuBase: "GPL-3.0", exception: "GCC-exception-3.1"},
	"GPL-3.0-with-autoconf-exception":  {gnuBase: "GPL-3.0", exception: "Autoconf-exception-3.0"},
	"GPL-3.0-with-bison-exception":     {gnuBase: "GPL-3.0", exception: "Bison-exception-2.2"},

	"Apache-with-LLVM-Exception": {direct: "Apache-2.0 WITH LLVM-exception"},
	"BSD-0-Clause":               {direct: "0BSD"},
	"bzip2":                      {direct: "bzip2-1.0.6"},
	"Python-2.0-complete":        {direct: "Python-2.0"},
	"cURL":                       {direct: "curl"},
	"tcl_tk":                     {direct: "TCL"},
	"SQLite":                     {direct: "blessing"},
}

// lookupLicenseTemplate maps a classifier license name to an SPDX license
// template. Unknown names are reported as ok == false.
func lookupLicenseTemplate(name string) (licenseTemplate, bool) {
	if tpl, ok := classifierTemplates[name]; ok {
		return tpl, true
	}
	if _, ok := spdxLicenseIDs[name]; ok {
		return licenseTemplate{direct: name}, true
	}
	return licenseTemplate{}, false
}

// applyTemplate turns a template into an expression. For GNU templates,
// resolveOnlyOrLater is called to determine the -only/-or-later suffix.
func applyTemplate(tpl licenseTemplate, resolveOnlyOrLater func(base string) (orLater bool, ok bool)) string {
	if tpl.direct != "" {
		return tpl.direct
	}
	if tpl.gnuBase == "" {
		return ""
	}
	orLater, ok := resolveOnlyOrLater(tpl.gnuBase)
	if !ok {
		return ""
	}
	expr := tpl.gnuBase
	if orLater {
		expr += "-or-later"
	} else {
		expr += "-only"
	}
	if tpl.exception != "" {
		expr += " WITH " + tpl.exception
	}
	return expr
}
