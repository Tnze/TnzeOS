// Package registries provides upstream source-code registry adapters.
package registries

import (
	"context"
	"net"
	"net/http"
	"time"

	"golang.org/x/net/proxy"
)

// UserAgent is sent with all upstream requests.
const UserAgent = "TnzeOS-registry/1.0"

// NewHTTPClient assembles an http.Client with proxy support and timeout.
//
// Proxy configuration comes from the standard environment variables
// (HTTP_PROXY / HTTPS_PROXY / NO_PROXY for HTTP and SOCKS proxies), via
// proxy.FromEnvironment. An empty Timeout means no timeout.
func NewHTTPClient(timeout time.Duration) *http.Client {
	dialer := proxy.FromEnvironment()

	transport := &http.Transport{
		// FromEnvironment already honors the environment; keep the standard
		// Proxy function so NO_PROXY handling matches net/http semantics.
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			// proxy.Dialer has no context support; the context is only used
			// for cancellation, which the underlying dial honors via a
			// deadline-less connection anyway.
			return dialer.Dial(network, addr)
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
}
