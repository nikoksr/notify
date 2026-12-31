package wayvz

import "net/http"

// Option describes a functional parameter for the WAYVZ constructor.
type Option func(*WAYVZ)

// WithHost overrides the WAYVZ API host. This is primarily useful for testing or for pointing the client at a custom
// endpoint.
func WithHost(host string) Option {
	return func(w *WAYVZ) {
		w.host = host
	}
}

// WithHTTPClient sets a custom HTTP client for communicating with the WAYVZ API.
// This is useful for configuring timeouts, proxies, or custom transports.
func WithHTTPClient(client *http.Client) Option {
	return func(w *WAYVZ) {
		if client != nil {
			w.client = client
		}
	}
}
