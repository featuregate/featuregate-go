package featuregate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPollingReportsBackgroundError(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			_, _ = response.Write([]byte(snapshotResponse("version-1", true)))

			return
		}

		response.Header().Set("Retry-After", "0")
		response.WriteHeader(http.StatusServiceUnavailable)
	}))

	defer server.Close()

	backgroundErrors := make(chan error, 1)

	client, err := New(Config{
		RuntimeAPIKey: "key",
		APIBaseURL:    server.URL,
		PollInterval:  10 * time.Millisecond,
		OnError: func(err error) {
			backgroundErrors <- err
		},
	})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	defer client.Close()

	if err := client.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	select {
	case err := <-backgroundErrors:
		if !errors.Is(err, ErrRequest) {
			t.Fatalf("OnError error = %v", err)
		}

	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OnError")
	}

	if status := client.Status(); status.State != StateStale || status.LastError == nil {
		t.Fatalf("status = %#v", status)
	}

	if !client.Bool("checkout", false) {
		t.Fatal("poll failure discarded last-known-good snapshot")
	}
}

func TestOnErrorPanicIsIsolated(t *testing.T) {
	client, err := New(Config{Flags: Flags{}, OnError: func(error) { panic("boom") }})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	client.emitBackgroundError(errors.New("test"))
}
