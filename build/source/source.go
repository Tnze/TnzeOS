// Source package provide source code downloading and management ability
//
// To using this manager, first define a structure as the bundle of your source code list
package source

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tnze/TnzeOS/build"
	"github.com/Tnze/TnzeOS/pkgs/source"
)

type SourceManager struct {
	dl        string
	hostPkgs  build.PkgProvider
	hashCache hashCache
}

func NewSourceManager(targetDir string, hostPkgs build.PkgProvider) *SourceManager {
	return &SourceManager{
		dl:       filepath.Join(targetDir, "dl"),
		hostPkgs: hostPkgs,
		hashCache: hashCache{
			cacheFileName: filepath.Join(targetDir, "source-hash.json"),
		},
	}
}

func (s *SourceManager) Fetch(name string) (*source.SourcePkg, error) {
	entires, err := os.ReadDir(s.dl)
	if err != nil {
		return nil, fmt.Errorf("could not read dl dir: %w", err)
	}

	for _, entry := range entires {
		if strings.HasPrefix(entry.Name(), name) {
			baseName := filepath.Base(entry.Name())
			var extName string
			if dotIndex := strings.Index(baseName, ".tar"); dotIndex != -1 {
				extName = baseName[dotIndex:]
				baseName = strings.TrimSuffix(baseName, extName)
			}
			version := strings.TrimPrefix(baseName, name)
			version = strings.Trim(version, "-")

			hash, err := s.hashCache.Get(filepath.Join(s.dl, entry.Name()))
			if err != nil {
				return nil, fmt.Errorf("failed to calculate hash: %w", err)
			}

			pkg := &source.SourcePkg{
				Name:    name,
				Version: version,
				Path:    filepath.Join("dl", entry.Name()),
				Hash:    hash,
			}

			if err := build.FillDeps(s.hostPkgs, nil, pkg); err != nil {
				return nil, fmt.Errorf("failed to fill build deps: %w", err)
			}
			return pkg, nil
		}
	}

	return nil, fmt.Errorf("package %s not found", name)
}
