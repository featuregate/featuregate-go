package runtimeapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, time.July, 22, 0, 0, 0, 0, time.UTC)

	if got := parseRetryAfter("2.5", now); got != 2500*time.Millisecond {
		t.Fatalf("seconds Retry-After = %v", got)
	}

	date := now.Add(5 * time.Second).Format(http.TimeFormat)

	if got := parseRetryAfter(date, now); got != 5*time.Second {
		t.Fatalf("date Retry-After = %v", got)
	}
}

func TestFetchRejectsRedirectWithoutForwardingCredentials(t *testing.T) {
	var targetRequests atomic.Int32

	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		targetRequests.Add(1)
	}))

	defer target.Close()

	redirect := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Location", target.URL)
		response.WriteHeader(http.StatusFound)
	}))

	defer redirect.Close()

	client, err := New(Config{
		RuntimeAPIKey: "secret",
		APIBaseURL:    redirect.URL,
		Timeout:       time.Second,
	})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	_, err = client.Fetch(context.Background(), Cursor{})

	var apiError *Error

	if !errors.As(err, &apiError) || apiError.Kind != ErrorConfiguration {
		t.Fatalf("Fetch() error = %v", err)
	}

	if targetRequests.Load() != 0 {
		t.Fatal("snapshot request followed a redirect")
	}
}
