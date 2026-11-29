package bootstrap

import "github.com/Tnze/TnzeOS/bundles/common"

// New builds and fills the bootstrap package set. It returns the packages
// together with the prebuilt identities they are published under. Packing
// those outputs into a tarball is the caller's job.
func New(prebuilts *common.HostPrebuiltPkgs) ([]Publication, error) {
	pkgs := newPackages()
	if err := pkgs.Fill(prebuilts); err != nil {
		return nil, err
	}
	return pkgs.publications(prebuilts), nil
}
