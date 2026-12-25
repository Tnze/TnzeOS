package registries

import "context"

type Local struct {
	pkgs []Package
}

func NewLocal() *Local {
	return &Local{}
}

func (l *Local) Add(pkg Package) {
	l.pkgs = append(l.pkgs, pkg)
}

func (l *Local) Name() string { return "local" }

func (l *Local) Discover(ctx context.Context) ([]Package, error) {
	return l.pkgs, nil
}
