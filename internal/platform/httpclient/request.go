package httpclient

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Auth contains the credentials needed by a single engine connection.
// It deliberately lives in the platform transport package, not in a vendor adapter.
type Auth struct {
	Type     string
	Username string
	Password string
	APIKey   string
}

type Response struct {
	StatusCode int
	Status     string
	Body       []byte
	Elapsed    time.Duration
}

// Requester owns URL resolution, authentication, transport execution and bounded reads.
// Product adapters remain responsible for endpoint semantics and response decoding.
type Requester struct {
	base *url.URL
	http *http.Client
	auth Auth
}

func NewRequester(endpoint string, client *http.Client, auth Auth) (*Requester, error) {
	base, err := url.Parse(strings.TrimRight(endpoint, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, fmt.Errorf("endpoint must be an http or https URL")
	}
	if client == nil {
		return nil, fmt.Errorf("HTTP client is required")
	}
	return &Requester{base: base, http: client, auth: auth}, nil
}

func (r *Requester) Do(ctx context.Context, method, path string, body []byte, limit int64) (Response, error) {
	start := time.Now()
	rel, err := url.Parse(path)
	if err != nil || rel.IsAbs() || rel.Host != "" || !strings.HasPrefix(rel.Path, "/") || strings.HasPrefix(rel.Path, "//") {
		return Response{Elapsed: time.Since(start)}, fmt.Errorf("request path must be a cluster-relative API path")
	}
	u := *r.base
	u.Path = strings.TrimRight(r.base.Path, "/") + rel.Path
	u.RawPath = ""
	u.RawQuery = rel.RawQuery
	var payload io.Reader
	if body != nil {
		payload = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), payload)
	if err != nil {
		return Response{Elapsed: time.Since(start)}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch r.auth.Type {
	case "basic":
		req.SetBasicAuth(r.auth.Username, r.auth.Password)
	case "api_key":
		req.Header.Set("Authorization", "ApiKey "+r.auth.APIKey)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return Response{Elapsed: time.Since(start)}, fmt.Errorf("cluster request failed: %w", err)
	}
	defer resp.Body.Close()
	if limit <= 0 {
		limit = 16 << 20
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	elapsed := time.Since(start)
	if readErr != nil {
		return Response{StatusCode: resp.StatusCode, Status: resp.Status, Body: data, Elapsed: elapsed}, readErr
	}
	if int64(len(data)) > limit {
		return Response{StatusCode: resp.StatusCode, Status: resp.Status, Body: data[:limit], Elapsed: elapsed}, fmt.Errorf("response exceeded %d byte limit", limit)
	}
	return Response{StatusCode: resp.StatusCode, Status: resp.Status, Body: data, Elapsed: elapsed}, nil
}
