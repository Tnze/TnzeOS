package sbom

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Tnze/TnzeOS/license"
)

const (
	spdxVersion      = "SPDX-2.3"
	spdxDataLicense  = "CC0-1.0"
	spdxFixedCreated = "1970-01-01T00:00:00Z"
)

type spdxDocument struct {
	SPDXVersion                string                 `json:"spdxVersion"`
	DataLicense                string                 `json:"dataLicense"`
	SPDXID                     string                 `json:"SPDXID"`
	Name                       string                 `json:"name"`
	DocumentNamespace          string                 `json:"documentNamespace"`
	CreationInfo               spdxCreationInfo       `json:"creationInfo"`
	Packages                   []spdxPackage          `json:"packages"`
	Relationships              []spdxRelationship     `json:"relationships"`
	HasExtractedLicensingInfos []spdxExtractedLicense `json:"hasExtractedLicensingInfos,omitempty"`
}

type spdxCreationInfo struct {
	Created            string   `json:"created"`
	Creators           []string `json:"creators"`
	LicenseListVersion string   `json:"licenseListVersion,omitempty"`
}

type spdxPackage struct {
	SPDXID           string `json:"SPDXID"`
	Name             string `json:"name"`
	VersionInfo      string `json:"versionInfo,omitempty"`
	DownloadLocation string `json:"downloadLocation"`
	FilesAnalyzed    bool   `json:"filesAnalyzed"`
	LicenseConcluded string `json:"licenseConcluded"`
	LicenseDeclared  string `json:"licenseDeclared"`
	CopyrightText    string `json:"copyrightText"`
	SourceInfo       string `json:"sourceInfo,omitempty"`
}

type spdxRelationship struct {
	SPDXElementID      string `json:"spdxElementId"`
	RelationshipType   string `json:"relationshipType"`
	RelatedSpdxElement string `json:"relatedSpdxElement"`
}

type spdxExtractedLicense struct {
	LicenseID     string `json:"licenseId"`
	Name          string `json:"name,omitempty"`
	ExtractedText string `json:"extractedText"`
}

// WriteSPDX23JSON writes m as an SPDX 2.3 JSON document.
func WriteSPDX23JSON(w io.Writer, m *Manifest) error {
	components := Normalize(m.Components)
	digest := m.Artifact.Digest
	if digest == "" {
		digest = ComputeDigest(components)
	}

	doc := spdxDocument{
		SPDXVersion:       spdxVersion,
		DataLicense:       spdxDataLicense,
		SPDXID:            "SPDXRef-DOCUMENT",
		Name:              m.Artifact.Name,
		DocumentNamespace: fmt.Sprintf("https://github.com/Tnze/TnzeOS/spdx/%s-%s-%s", CleanID(m.Artifact.Name), CleanID(m.Artifact.Version), digest),
		CreationInfo: spdxCreationInfo{
			Created:            spdxFixedCreated,
			Creators:           []string{"Tool: TnzeOS"},
			LicenseListVersion: license.LicenseListVersion(),
		},
	}

	doc.Packages = append(doc.Packages, spdxPackage{
		SPDXID:           "SPDXRef-Artifact",
		Name:             m.Artifact.Name,
		VersionInfo:      m.Artifact.Version,
		DownloadLocation: "NOASSERTION",
		FilesAnalyzed:    false,
		LicenseConcluded: "NOASSERTION",
		LicenseDeclared:  "NOASSERTION",
		CopyrightText:    "NOASSERTION",
	})
	doc.Relationships = append(doc.Relationships, spdxRelationship{
		SPDXElementID:      "SPDXRef-DOCUMENT",
		RelationshipType:   "DESCRIBES",
		RelatedSpdxElement: "SPDXRef-Artifact",
	})

	usedIDs := map[string]bool{"SPDXRef-Artifact": true}
	for _, c := range components {
		idBase := "SPDXRef-Package-" + CleanID(c.Name) + "-" + CleanID(c.Version)
		if len(c.Source.SHA3) >= 8 {
			idBase += "-" + c.Source.SHA3[:8]
		}
		id := idBase
		for n := 1; usedIDs[id]; n++ {
			id = fmt.Sprintf("%s-%d", idBase, n)
		}
		usedIDs[id] = true

		expr := c.Expression
		if expr == "" {
			expr = "NOASSERTION"
		}
		doc.Packages = append(doc.Packages, spdxPackage{
			SPDXID:           id,
			Name:             c.Name,
			VersionInfo:      c.Version,
			DownloadLocation: downloadLocation(c),
			FilesAnalyzed:    false,
			LicenseConcluded: expr,
			LicenseDeclared:  expr,
			CopyrightText:    "NOASSERTION",
			SourceInfo:       sourceInfo(c),
		})
		doc.Relationships = append(doc.Relationships, spdxRelationship{
			SPDXElementID:      "SPDXRef-Artifact",
			RelationshipType:   "CONTAINS",
			RelatedSpdxElement: id,
		})
	}

	extracted := make(map[string]spdxExtractedLicense)
	for _, l := range m.ExtractedLicenses {
		if l.ID == "" {
			continue
		}
		extracted[l.ID] = spdxExtractedLicense{
			LicenseID:     l.ID,
			Name:          l.Name,
			ExtractedText: l.Text,
		}
	}
	for _, id := range LicenseRefs(expressionsOf(m)...) {
		if _, ok := extracted[id]; !ok {
			extracted[id] = spdxExtractedLicense{LicenseID: id, ExtractedText: ""}
		}
	}
	for _, l := range extracted {
		doc.HasExtractedLicensingInfos = append(doc.HasExtractedLicensingInfos, l)
	}
	sort.Slice(doc.HasExtractedLicensingInfos, func(i, j int) bool {
		return doc.HasExtractedLicensingInfos[i].LicenseID < doc.HasExtractedLicensingInfos[j].LicenseID
	})

	data, err := json.MarshalIndent(doc, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal SPDX document: %w", err)
	}
	data = append(data, '\n')
	if _, err := w.Write(data); err != nil {
		return err
	}
	return nil
}

func downloadLocation(c Component) string {
	if c.Source.URL != "" {
		return c.Source.URL
	}
	return "NOASSERTION"
}

func sourceInfo(c Component) string {
	var parts []string
	if c.Source.Filename != "" || c.Source.SHA3 != "" {
		parts = append(parts, fmt.Sprintf("source: %s sha3:%s", c.Source.Filename, c.Source.SHA3))
	}
	if c.Method != "" {
		parts = append(parts, "method: "+string(c.Method))
	}
	if c.Reason != "" {
		parts = append(parts, "reason: "+c.Reason)
	}
	if len(c.Files) > 0 {
		var files []string
		for _, f := range c.Files {
			files = append(files, fmt.Sprintf("%s (%s)", f.SourcePath, f.SHA3))
		}
		parts = append(parts, "license-files: "+strings.Join(files, ", "))
	}
	return strings.Join(parts, "\n")
}
