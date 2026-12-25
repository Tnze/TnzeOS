package registries

import "context"

type Registry interface {
	Name() string

	Discover(ctx context.Context) ([]Package, error)
}

type Package struct {
	Name     string    `json:"name"`
	Versions []Version `json:"versions"`
}

type Version struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Hash    string `json:"hash,omitempty"`
	Sig     string `json:"sig,omitempty"`
}
