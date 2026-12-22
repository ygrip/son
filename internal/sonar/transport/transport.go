// Package transport is the shared Sonar HTTP transport used by every
// backend adapter (the scan-oriented internal/sonar.Client, and the
// query-oriented internal/sonar/server and internal/sonar/cloud adapters).
// It owns authentication, retry/backoff, and Cloud organization-parameter
// injection in one place so every caller gets identical behavior.
package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

// Transport is the shared HTTP core for talking to one Sonar instance.
type Transport struct {
	base         *url.URL
	token        string
	http         *http.Client
	provider     domain.Provider
	organization string
}

// New builds a Transport. organization is sent as the "organization" query
// parameter on every request when provider is Cloud and organization is
// non-empty — the single fix point for the confirmed gap where Cloud
// requests never carried it.
func New(baseURL *url.URL, token string, provider domain.Provider, organization string) *Transport {
	return &Transport{base: baseURL, token: token, provider: provider, organization: organization, http: &http.Client{Timeout: 30 * time.Second}}
}

// Base returns the configured Sonar base URL.
func (t *Transport) Base() *url.URL { return t.base }

// Get performs a GET request with retry/backoff on transient failures and
// returns the raw response body.
func (t *Transport) Get(ctx context.Context, endpoint string, query url.Values) ([]byte, error) {
	var last error
	for attempt, delay := range []time.Duration{0, 250 * time.Millisecond, 500 * time.Millisecond, time.Second} {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
		request, err := t.NewRequest(ctx, http.MethodGet, endpoint, query, nil)
		if err != nil {
			return nil, err
		}
		response, err := t.http.Do(request)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if retriableNetwork(err) {
				last = err
				continue
			}
			return nil, errs.Wrap(errs.API, "Sonar request failed", "Check the organization's URL and network connectivity.", err)
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<20))
		response.Body.Close()
		if readErr != nil {
			return nil, errs.Wrap(errs.API, "cannot read Sonar response", "Retry the request.", readErr)
		}
		if response.StatusCode >= 200 && response.StatusCode < 300 {
			return body, nil
		}
		if (response.StatusCode == 429 || response.StatusCode >= 500) && attempt < 3 {
			last = fmt.Errorf("HTTP %d", response.StatusCode)
			continue
		}
		return nil, errs.New(errs.API, fmt.Sprintf("Sonar request returned HTTP %d", response.StatusCode), "Check Sonar permissions, project configuration, and server availability.", nil)
	}
	return nil, errs.Wrap(errs.API, "Sonar request failed after retries", "Check server availability and retry.", last)
}

// PostForm performs a POST with an x-www-form-urlencoded body and returns
// the raw *http.Response for the caller to inspect (some endpoints, like
// branch deletion, treat non-2xx as a soft warning rather than a hard
// error).
func (t *Transport) PostForm(ctx context.Context, endpoint string, form url.Values) (*http.Response, error) {
	request, err := t.NewRequest(ctx, http.MethodPost, endpoint, nil, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := t.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return response, nil
}

// NewRequest builds an authenticated request against endpoint, injecting
// the Cloud organization query parameter when applicable without mutating
// the caller's query map.
func (t *Transport) NewRequest(ctx context.Context, method, endpoint string, query url.Values, body io.Reader) (*http.Request, error) {
	cloned := make(url.Values, len(query)+1)
	maps.Copy(cloned, query)
	if t.provider == domain.ProviderCloud && t.organization != "" && cloned.Get("organization") == "" {
		cloned.Set("organization", t.organization)
	}
	target := *t.base
	target.Path = path.Join(t.base.Path, endpoint)
	target.RawQuery = cloned.Encode()
	request, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, errs.Wrap(errs.API, "cannot build Sonar request", "Check the organization's URL.", err)
	}
	request.Header.Set("Authorization", "Bearer "+t.token)
	request.Header.Set("Accept", "application/json")
	return request, nil
}

func retriableNetwork(err error) bool {
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, io.ErrUnexpectedEOF)
}
