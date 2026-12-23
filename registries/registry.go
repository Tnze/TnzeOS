// Package registries provides upstream source-code registry adapters.
//
// A Registry is a pure "discovery + normalization" library: it queries an
// upstream release server and returns normalized Package/Version data. It
// never downloads anything, and it holds no global instances — instance
// creation and network parameter assembly (mirrors, credentials, proxies)
// are the responsibility of the caller (e.g. cmd/index).
package registries

import "context"

// Registry is the interface implemented by all upstream adapters.
type Registry interface {
	// Name returns a unique name, used for logging and de-duplication.
	Name() string

	// Discover queries the upstream and returns all packages available
	// from this registry.
	Discover(ctx context.Context) ([]Package, error)
}

// Package is the normalized representation of a software package:
// an authoritative name plus all available versions.
type Package struct {
	// Name is the authoritative identifier, i.e. the Fetch name used by
	// the build graph (case preserved as-is).
	Name string

	// Versions lists all available versions of this package.
	Versions []Version
}

// Version is the normalized representation of a single package version.
type Version struct {
	// Version is the version string as declared upstream.
	Version string

	// URL is the tarball download address.
	URL string

	// Hash is the upstream-declared checksum, if any (optional).
	Hash string

	// Sig is the upstream signature file address, if any (optional).
	Sig string
}
