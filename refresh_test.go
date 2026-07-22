package featuregate

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRefreshAppliesSameVersionResponse(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch requests.Add(1) {
		case 1:
			response.Header().Set("ETag", `"etag-1"`)
			_, _ = response.Write([]byte(snapshotResponse("version-1", false)))

		case 2:
			if got := request.Header.Get("If-None-Match"); got != `"etag-1"` {
				t.Errorf("second If-None-Match = %q", got)
			}

			response.Header().Set("ETag", `"etag-2"`)

			_, _ = response.Write([]byte(snapshotResponse("version-1", true)))

		default:
			if got := request.Header.Get("If-None-Match"); got != `"etag-2"` {
				t.Errorf("third If-None-Match = %q", got)
			}

			response.WriteHeader(http.StatusNotModified)
		}
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := client.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if client.Bool("checkout", true) {
		t.Fatal("initial snapshot value = true, want false")
	}

	result, err := client.Refresh(context.Background())

	if err != nil {
		t.Fatalf("second Refresh() error = %v", err)
	}

	if result.Status != RefreshUpdated || result.Version != "version-1" {
		t.Fatalf("second Refresh() = %#v", result)
	}

	if !client.Bool("checkout", false) {
		t.Fatal("same-version response did not replace flags")
	}

	result, err = client.Refresh(context.Background())

	if err != nil {
		t.Fatalf("third Refresh() error = %v", err)
	}

	if result.Status != RefreshNotModified {
		t.Fatalf("third Refresh() = %#v", result)
	}
}

func TestStartRetriesAfterFailure(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			response.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		_, _ = response.Write([]byte(snapshotResponse("version-1", true)))
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := client.Start(context.Background()); !errors.Is(err, ErrRequest) {
		t.Fatalf("first Start() error = %v, want request error", err)
	}

	if err := client.Start(context.Background()); err != nil {
		t.Fatalf("second Start() error = %v", err)
	}

	if err := client.Start(context.Background()); err != nil {
		t.Fatalf("idempotent Start() error = %v", err)
	}

	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2", requests.Load())
	}
}

func TestConcurrentStartsShareRefresh(t *testing.T) {
	var requests atomic.Int32

	entered := make(chan struct{})
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		close(entered)
		<-release
		_, _ = response.Write([]byte(snapshotResponse("version-1", true)))
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	errorsByStart := make(chan error, 2)

	go func() { errorsByStart <- client.Start(context.Background()) }()

	<-entered

	waiterContext := &doneObservedContext{Context: context.Background(), observed: make(chan struct{})}

	go func() { errorsByStart <- client.Start(waiterContext) }()

	<-waiterContext.observed

	close(release)

	for range 2 {
		if err := <-errorsByStart; err != nil {
			t.Fatalf("Start() error = %v", err)
		}
	}

	if requests.Load() != 1 {
		t.Fatalf("requests = %d, want 1", requests.Load())
	}
}

func TestCloseCancelsInFlightRefreshAndKeepsBootstrap(t *testing.T) {
	requestStarted := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		close(requestStarted)
		<-request.Context().Done()
	}))

	defer server.Close()

	client, err := New(Config{
		RuntimeAPIKey: "key",
		APIBaseURL:    server.URL,
		SyncMode:      SyncManual,
		Flags:         Flags{"checkout": {DefaultValue: true}},
	})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	refreshDone := make(chan error, 1)

	go func() {
		_, err := client.Refresh(context.Background())

		refreshDone <- err
	}()

	<-requestStarted

	if err := client.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if err := <-refreshDone; !errors.Is(err, ErrClosed) {
		t.Fatalf("Refresh() error = %v, want closed error", err)
	}

	if !client.Bool("checkout", false) {
		t.Fatal("Close() discarded bootstrap snapshot")
	}

	if status := client.Status(); status.State != StateClosed || status.SnapshotSource != SnapshotSourceBootstrap {
		t.Fatalf("Status() = %#v", status)
	}
}

func TestRefreshRejectsOversizedSnapshot(t *testing.T) {
	body := bytes.Repeat([]byte{'x'}, 10*1024*1024+1)

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		_, _ = response.Write(body)
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	_, err = client.Refresh(context.Background())

	if !errors.Is(err, ErrSnapshot) {
		t.Fatalf("Refresh() error = %v, want snapshot error", err)
	}
}

func TestRefreshMapsAuthenticationFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusUnauthorized)
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "bad-key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	_, err = client.Refresh(context.Background())

	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("Refresh() error = %v", err)
	}

	var sdkError *Error

	if !errors.As(err, &sdkError) || sdkError.StatusCode != http.StatusUnauthorized {
		t.Fatalf("Refresh() error = %#v", err)
	}

	if status := client.Status(); status.State != StateError {
		t.Fatalf("status = %#v", status)
	}
}

func TestRefreshHonorsRequestTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	}))

	defer server.Close()

	client, err := New(Config{
		RuntimeAPIKey:  "key",
		APIBaseURL:     server.URL,
		SyncMode:       SyncManual,
		RequestTimeout: 10 * time.Millisecond,
	})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	_, err = client.Refresh(context.Background())

	if !errors.Is(err, ErrRequest) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Refresh() error = %v", err)
	}

	if status := client.Status(); status.State != StateError || status.LastError == nil {
		t.Fatalf("status = %#v", status)
	}
}

func TestCloseDoesNotWaitForRunningErrorHook(t *testing.T) {
	hookStarted := make(chan struct{})
	releaseHook := make(chan struct{})

	client, err := New(Config{
		Flags: Flags{},
		OnError: func(error) {
			close(hookStarted)
			<-releaseHook
		},
	})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	hookDone := make(chan struct{})

	go func() {
		client.emitBackgroundError(errors.New("test"))

		close(hookDone)
	}()

	<-hookStarted

	closeDone := make(chan error, 1)

	go func() { closeDone <- client.Close() }()

	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}

	case <-time.After(time.Second):
		close(releaseHook)

		t.Fatal("Close() waited for OnError")
	}

	close(releaseHook)

	<-hookDone
}

var _ context.Context = (*doneObservedContext)(nil)
