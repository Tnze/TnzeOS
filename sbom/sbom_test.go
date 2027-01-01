package sbom

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Tnze/TnzeOS/license"
)

func TestWriteSPDX23JSONDeterministic(t *testing.T) {
	components := []Component{
		{
			Name:       "zeta",
			Version:    "2.0",
			Expression: "LicenseRef-custom-1",
			Source:     license.SourceRef{Filename: "zeta-2.0.tar.gz", URL: "https://example.invalid/zeta-2.0.tar.gz", SHA3: strings.Repeat("a", 64)},
			Method:     license.MethodLicenseFile,
		},
		{
			Name:       "alpha",
			Version:    "1.0",
			Expression: "MIT",
			Source:     license.SourceRef{Filename: "alpha-1.0.tar.gz", URL: "https://example.invalid/alpha-1.0.tar.gz", SHA3: strings.Repeat("b", 64)},
			Method:     license.MethodLicenseFile,
		},
	}
	m := &Manifest{
		SchemaVersion: SchemaVersion,
		Artifact:      Artifact{Name: "demo", Kind: "source-bundle"},
		Components:    components,
		ExtractedLicenses: []ExtractedLicense{{
			ID:   "LicenseRef-custom-1",
			Name: "LICENSE",
			Text: "custom license text",
		}},
	}

	var first, second bytes.Buffer
	if err := WriteSPDX23JSON(&first, m); err != nil {
		t.Fatalf("WriteSPDX23JSON: %v", err)
	}
	// Reversed input must still produce identical output.
	m2 := *m
	m2.Components = []Component{components[1], components[0]}
	if err := WriteSPDX23JSON(&second, &m2); err != nil {
		t.Fatalf("WriteSPDX23JSON reversed: %v", err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("SPDX output is not deterministic across component ordering")
	}

	var doc struct {
		SPDXVersion       string `json:"spdxVersion"`
		SPDXID            string `json:"spdxID"`
		DocumentNamespace string `json:"documentNamespace"`
		CreationInfo      struct {
			Created            string   `json:"created"`
			Creators           []string `json:"creators"`
			LicenseListVersion string   `json:"licenseListVersion"`
		} `json:"creationInfo"`
		Packages []struct {
			SPDXID           string `json:"SPDXID"`
			Name             string `json:"name"`
			LicenseConcluded string `json:"licenseConcluded"`
		} `json:"packages"`
		Relationships []struct {
			SPDXElementID      string `json:"spdxElementId"`
			RelationshipType   string `json:"relationshipType"`
			RelatedSpdxElement string `json:"relatedSpdxElement"`
		} `json:"relationships"`
		HasExtractedLicensingInfos []struct {
			LicenseID     string `json:"licenseId"`
			ExtractedText string `json:"extractedText"`
		} `json:"hasExtractedLicensingInfos"`
	}
	if err := json.Unmarshal(first.Bytes(), &doc); err != nil {
		t.Fatalf("parse SPDX JSON: %v", err)
	}
	if doc.SPDXVersion != "SPDX-2.3" || doc.SPDXID != "SPDXRef-DOCUMENT" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.CreationInfo.Created != "1970-01-01T00:00:00Z" {
		t.Fatalf("created = %q, want fixed deterministic value", doc.CreationInfo.Created)
	}
	if doc.CreationInfo.LicenseListVersion != license.LicenseListVersion() {
		t.Fatalf("licenseListVersion = %q", doc.CreationInfo.LicenseListVersion)
	}
	if !strings.Contains(doc.DocumentNamespace, "demo") {
		t.Fatalf("documentNamespace = %q", doc.DocumentNamespace)
	}
	if len(doc.Packages) != 3 {
		t.Fatalf("packages = %d, want 3", len(doc.Packages))
	}
	if doc.Packages[1].Name != "alpha" || doc.Packages[2].Name != "zeta" {
		t.Fatalf("components not sorted: %+v", doc.Packages)
	}
	if doc.Packages[2].LicenseConcluded != "LicenseRef-custom-1" {
		t.Fatalf("custom licenseConcluded = %q", doc.Packages[2].LicenseConcluded)
	}
	if len(doc.Relationships) != 3 {
		t.Fatalf("relationships = %+v", doc.Relationships)
	}
	if len(doc.HasExtractedLicensingInfos) != 1 ||
		doc.HasExtractedLicensingInfos[0].LicenseID != "LicenseRef-custom-1" ||
		doc.HasExtractedLicensingInfos[0].ExtractedText != "custom license text" {
		t.Fatalf("extracted licenses = %+v", doc.HasExtractedLicensingInfos)
	}
}

func TestComputeDigestStable(t *testing.T) {
	components := []Component{
		{Name: "b", Version: "2", Expression: "MIT"},
		{Name: "a", Version: "1", Expression: "Apache-2.0"},
	}
	d1 := ComputeDigest(components)
	d2 := ComputeDigest([]Component{components[1], components[0]})
	if d1 != d2 || len(d1) != 64 {
		t.Fatalf("digest not stable: %s vs %s", d1, d2)
	}
}
