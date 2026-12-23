package registries

import "context"

type Registry interface {
	Name() string

	Discover(ctx context.Context) ([]Package, error)
}

type Package struct {
	Name     string
	Versions []Version
}

type Version struct {
	Version string
	URL     string
	Hash    string
	Sig     string
}
