// Package sbom defines the internal SBOM model and its exporters.
package sbom

import (
	"encoding/json"
	"io"
	"regexp"
	"sort"
	"strings"

	"github.com/Tnze/TnzeOS/license"
)

const SchemaVersion = 1

type Artifact struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Digest  string `json:"digest,omitempty"`
}

type Component struct {
	Name       string            `json:"name"`
	Version    string            `json:"version,omitempty"`
	Expression string            `json:"expression"`
	Source     license.SourceRef `json:"source"`
	Files      []license.File    `json:"files,omitempty"`
	Method     license.Method    `json:"method,omitempty"`
	Reason     string            `json:"reason,omitempty"`
}

type ExtractedLicense struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Text string `json:"text"`
}

type Manifest struct {
	SchemaVersion     int                `json:"schema_version"`
	Artifact          Artifact           `json:"artifact"`
	Components        []Component        `json:"components"`
	ExtractedLicenses []ExtractedLicense `json:"extracted_licenses,omitempty"`
}

// Exporter writes a Manifest in an external SBOM format.
type Exporter interface {
	Write(w io.Writer, m *Manifest) error
}

// FromLicenseComponent converts a license.Component to an SBOM component.
func FromLicenseComponent(c license.Component) Component {
	return Component{
		Name:       c.Name,
		Version:    c.Version,
		Expression: c.Expression,
		Source:     c.Source,
		Files:      append([]license.File(nil), c.Files...),
		Method:     c.Method,
		Reason:     c.Reason,
	}
}

// Normalize sorts components and drops duplicates by identity.
func Normalize(components []Component) []Component {
	byKey := make(map[string]Component)
	for _, c := range components {
		key := c.Name + "\x00" + c.Version + "\x00" + c.Source.SHA3 + "\x00" + c.Expression
		if _, ok := byKey[key]; !ok {
			c.Files = append([]license.File(nil), c.Files...)
			sort.Slice(c.Files, func(i, j int) bool {
				return c.Files[i].SourcePath < c.Files[j].SourcePath
			})
			byKey[key] = c
		}
	}
	out := make([]Component, 0, len(byKey))
	for _, c := range byKey {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].Version != out[j].Version {
			return out[i].Version < out[j].Version
		}
		if out[i].Source.SHA3 != out[j].Source.SHA3 {
			return out[i].Source.SHA3 < out[j].Source.SHA3
		}
		return out[i].Expression < out[j].Expression
	})
	return out
}

// ComputeDigest returns a deterministic digest of a component set.
func ComputeDigest(components []Component) string {
	normalized := Normalize(components)
	data, _ := json.Marshal(normalized)
	return license.HashBytes(data)
}

var licenseRefRe = regexp.MustCompile(`LicenseRef-[A-Za-z0-9.-]+`)

// LicenseRefs returns the unique LicenseRef-* identifiers in a set of
// expressions, sorted.
func LicenseRefs(expressions ...string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, expr := range expressions {
		for _, id := range licenseRefRe.FindAllString(expr, -1) {
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return out
}

func expressionsOf(m *Manifest) []string {
	out := make([]string, 0, len(m.Components))
	for _, c := range m.Components {
		out = append(out, c.Expression)
	}
	return out
}

// CleanID turns an arbitrary string into a valid SPDX element identifier
// suffix.
func CleanID(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}
