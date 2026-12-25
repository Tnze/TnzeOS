package index

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const SchemaVersion = 1

const FileName = "index.json"

type Index struct {
	SchemaVersion int            `json:"schema_version"`
	Generated     string         `json:"generated"`
	Packages      []IndexPackage `json:"packages"`
}

type IndexPackage struct {
	Name     string         `json:"name"`
	Versions []IndexVersion `json:"versions"`
}

type IndexVersion struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Hash    string `json:"hash,omitempty"`
}

func Load(path string) (*Index, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &idx, nil
}

func (i *Index) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(i, "", "\t")
	if err != nil {
		return fmt.Errorf("marshal index: %w", err)
	}
	data = append(data, '\n')

	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func (i *Index) Package(name string) (*IndexPackage, bool) {
	pkgIdx := slices.IndexFunc(i.Packages, func(p IndexPackage) bool { return p.Name == name })
	if pkgIdx == -1 {
		return nil, false
	}
	return &i.Packages[pkgIdx], true
}

func (p *IndexPackage) Version(version string) (*IndexVersion, bool) {
	vIdx := slices.IndexFunc(p.Versions, func(v IndexVersion) bool { return v.Version == version })
	if vIdx == -1 {
		return nil, false
	}
	return &p.Versions[vIdx], true
}

func CompareVersions(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			if an != bn {
				return an - bn
			}
			continue
		}
		if aerr == nil {
			return 1
		}
		if berr == nil {
			return -1
		}
		if c := strings.Compare(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}
