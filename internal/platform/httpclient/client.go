// Package httpclient provides shared outbound HTTP transport configuration.
package httpclient

import (
	"crypto/tls"
	"net/http"
	"time"
)

// New creates an isolated transport with the process-wide proxy policy.
// Each engine adapter gets its own connection pools and TLS configuration.
func New(insecureSkipVerify bool, timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	configureProxy(transport)
	if insecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &http.Client{Transport: transport, Timeout: timeout}
}
