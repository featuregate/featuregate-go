// Package runtimeapi implements the private FeatureGate Runtime API protocol.
package runtimeapi

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/featuregate/featuregate-go/internal/evaluation"
)

const maxSnapshotBytes = 10 * 1024 * 1024

// Config configures a Runtime API client.
type Config struct {
	RuntimeAPIKey string
	APIBaseURL    string
	HTTPClient    *http.Client
	Timeout       time.Duration
}

// Client is an HTTP client for the FeatureGate Runtime API.
type Client struct {
	runtimeAPIKey string
	baseURL       string
	httpClient    *http.Client
	timeout       time.Duration
}

// New validates config and creates a Runtime API client without performing I/O.
func New(config Config) (*Client, error) {
	parsed, err := url.Parse(config.APIBaseURL)

	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return nil, configurationError("create client", "APIBaseURL must be an absolute HTTP(S) URL without credentials")
	}

	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, configurationError("create client", "APIBaseURL must not contain a query string or fragment")
	}

	if config.Timeout <= 0 {
		return nil, configurationError("create client", "request timeout must be positive")
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	httpClient := config.HTTPClient

	if httpClient == nil {
		httpClient = &http.Client{}
	} else {
		clone := *httpClient

		httpClient = &clone
	}

	// Never mutate the caller's client, and never forward the bearer token to a
	// redirect target. Redirect responses are handled as non-success statuses.
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	return &Client{
		runtimeAPIKey: config.RuntimeAPIKey,
		baseURL:       parsed.String(),
		httpClient:    httpClient,
		timeout:       config.Timeout,
	}, nil
}

// Cursor identifies the snapshot currently held by the SDK.
type Cursor struct {
	Version string
	ETag    string
}

// FetchStatus describes whether Fetch returned a replacement snapshot.
type FetchStatus uint8

const (
	FetchUpdated FetchStatus = iota
	FetchNotModified
)

// FetchResult is the canonical result of one Runtime API request. Engine is
// populated only when Status is FetchUpdated.
type FetchResult struct {
	Status  FetchStatus
	Version string
	ETag    string
	Engine  evaluation.Engine
}

// Fetch retrieves and validates the latest runtime snapshot.
func (c *Client) Fetch(ctx context.Context, cursor Cursor) (FetchResult, error) {
	requestContext, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, c.baseURL+"/v1/snapshot", nil)

	if err != nil {
		return FetchResult{}, configurationError("create snapshot request", "APIBaseURL could not be used")
	}

	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.runtimeAPIKey)

	if cursor.ETag != "" {
		request.Header.Set("If-None-Match", cursor.ETag)
	}

	response, err := c.httpClient.Do(request)

	if err != nil {
		return FetchResult{}, &Error{
			Kind:      ErrorRequest,
			Operation: "fetch snapshot",
			Message:   "snapshot request failed",
			Err:       err,
		}
	}

	defer response.Body.Close()

	retryAfter := parseRetryAfter(response.Header.Get("Retry-After"), time.Now())

	if response.StatusCode == http.StatusNotModified {
		// A 304 is meaningful only when the caller already has a usable snapshot.
		// Accepting one during initial load would leave the client falsely ready.
		if cursor.Version == "" {
			return FetchResult{}, &Error{
				Kind:       ErrorConfiguration,
				Operation:  "fetch snapshot",
				Message:    "server returned 304 before a snapshot was available",
				StatusCode: response.StatusCode,
			}
		}

		return FetchResult{Status: FetchNotModified, Version: cursor.Version, ETag: cursor.ETag}, nil
	}

	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return FetchResult{}, &Error{
			Kind:       ErrorAuthentication,
			Operation:  "fetch snapshot",
			Message:    fmt.Sprintf("runtime API key was rejected with status %d", response.StatusCode),
			StatusCode: response.StatusCode,
		}
	}

	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
		return FetchResult{}, &Error{
			Kind:       ErrorRequest,
			Operation:  "fetch snapshot",
			Message:    fmt.Sprintf("snapshot request failed with status %d", response.StatusCode),
			StatusCode: response.StatusCode,
			RetryAfter: retryAfter,
		}
	}

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return FetchResult{}, &Error{
			Kind:       ErrorConfiguration,
			Operation:  "fetch snapshot",
			Message:    fmt.Sprintf("snapshot request failed with status %d", response.StatusCode),
			StatusCode: response.StatusCode,
		}
	}

	// Read one byte beyond the limit so an exactly-at-limit response remains
	// valid without trusting Content-Length.
	body, err := io.ReadAll(io.LimitReader(response.Body, maxSnapshotBytes+1))

	if err != nil {
		return FetchResult{}, &Error{
			Kind:      ErrorRequest,
			Operation: "read snapshot",
			Message:   "snapshot response could not be read",
			Err:       err,
		}
	}

	if len(body) > maxSnapshotBytes {
		return FetchResult{}, snapshotError("response", "response exceeds the maximum supported size")
	}

	snapshot, err := decodeRuntimeSnapshot(body)

	if err != nil {
		return FetchResult{}, err
	}

	etag := response.Header.Get("ETag")

	if etag == "" {
		// Version is an opaque stable validator and is safe as a fallback ETag.
		etag = strconv.Quote(snapshot.version)
	}

	return FetchResult{
		Status:  FetchUpdated,
		Version: snapshot.version,
		ETag:    etag,
		Engine:  snapshot.engine,
	}, nil
}

// parseRetryAfter supports both forms defined by HTTP: delay-seconds and an
// absolute HTTP date. Invalid and past values intentionally impose no delay.
func parseRetryAfter(value string, now time.Time) time.Duration {
	if value == "" {
		return 0
	}

	if seconds, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && seconds >= 0 && !math.IsInf(seconds, 0) && !math.IsNaN(seconds) {
		return time.Duration(seconds * float64(time.Second))
	}

	when, err := http.ParseTime(value)

	if err != nil {
		return 0
	}

	delay := when.Sub(now)

	if delay < 0 {
		return 0
	}

	return delay
}
