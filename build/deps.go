package build

import (
	"errors"
	"fmt"
	"iter"
	"regexp"
)

type PkgProvider interface {
	AllPkgs() iter.Seq[Pkg]
}

type SimpleProvider []Pkg

func (s SimpleProvider) AllPkgs() iter.Seq[Pkg] {
	return func(yield func(Pkg) bool) {
		for _, pkg := range s {
			if !yield(pkg) {
				break
			}
		}
	}
}

type MultiProvider []PkgProvider

func (m MultiProvider) AllPkgs() iter.Seq[Pkg] {
	return func(yield func(Pkg) bool) {
		for _, provider := range m {
			for pkg := range provider.AllPkgs() {
				if !yield(pkg) {
					return
				}
			}
		}
	}
}

var errPkgNotFound = errors.New("package not found")

func ErrPkgNotFound() error { return errPkgNotFound }

func findPkg[T Pkg](provider PkgProvider, pattern string) (T, bool, error) {
	var zero T
	re, err := regexp.Compile(`\A(?:` + pattern + `)\z`)
	if err != nil {
		return zero, false, fmt.Errorf("invalid package name pattern %q: %w", pattern, err)
	}
	if provider == nil {
		return zero, false, nil
	}
	for pkg := range provider.AllPkgs() {
		if !re.MatchString(pkg.Name()) {
			continue
		}
		out, ok := any(pkg).(T)
		if !ok {
			return zero, false, fmt.Errorf("package %q (%T) does not implement %T", pkg.Name(), pkg, zero)
		}
		return out, true, nil
	}
	return zero, false, nil
}

// Require returns the first package in provider whose Name matches pattern.
// pattern is a regular expression anchored at both ends.
func Require[T Pkg](provider PkgProvider, pattern string) (T, error) {
	var zero T
	pkg, found, err := findPkg[T](provider, pattern)
	if err != nil {
		return zero, err
	}
	if !found {
		return zero, fmt.Errorf("cannot find package %q: %w", pattern, errPkgNotFound)
	}
	return pkg, nil
}

// Optional is like Require, but returns the zero value and a nil error when no
// package matches.
func Optional[T Pkg](provider PkgProvider, pattern string) (T, error) {
	var zero T
	pkg, found, err := findPkg[T](provider, pattern)
	if err != nil {
		return zero, err
	}
	if !found {
		return zero, nil
	}
	return pkg, nil
}

// Assign resolves a required dependency into *dst.
func Assign[T Pkg](dst *T, provider PkgProvider, pattern string) error {
	pkg, found, err := findPkg[T](provider, pattern)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("cannot find package %q: %w", pattern, errPkgNotFound)
	}
	*dst = pkg
	return nil
}

// AssignOptional resolves an optional dependency into *dst. If no package
// matches, *dst is left unchanged.
func AssignOptional[T Pkg](dst *T, provider PkgProvider, pattern string) error {
	pkg, found, err := findPkg[T](provider, pattern)
	if err != nil {
		return err
	}
	if found {
		*dst = pkg
	}
	return nil
}
