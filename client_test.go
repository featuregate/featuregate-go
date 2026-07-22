package featuregate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

func TestStartRefreshAndClose(t *testing.T) {
	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requestNumber := requests.Add(1)

		if request.URL.Path != "/v1/snapshot" || request.Method != http.MethodGet {
			t.Errorf("request = %s %s", request.Method, request.URL.Path)
		}

		if got := request.Header.Get("Authorization"); got != "Bearer runtime-key" {
			t.Errorf("Authorization = %q", got)
		}

		if got := request.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}

		if requestNumber == 1 {
			response.Header().Set("ETag", `"etag-1"`)
			_, _ = response.Write([]byte(snapshotResponse("version-1", true)))

			return
		}

		if got := request.Header.Get("If-None-Match"); got != `"etag-1"` {
			t.Errorf("If-None-Match = %q", got)
		}

		response.WriteHeader(http.StatusNotModified)
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "runtime-key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if requests.Load() != 0 {
		t.Fatal("New() performed I/O")
	}

	if status := client.Status(); status.State != StateNotReady || status.SnapshotSource != SnapshotSourceNone {
		t.Fatalf("initial status = %#v", status)
	}

	if err := client.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if !client.Bool("checkout", false) {
		t.Fatal("Bool() did not use remote snapshot")
	}

	status := client.Status()

	if status.State != StateReady || status.SnapshotSource != SnapshotSourceRemote || status.SnapshotVersion != "version-1" {
		t.Fatalf("status after Start = %#v", status)
	}

	result, err := client.Refresh(context.Background())

	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}

	if result.Status != RefreshNotModified || result.Version != "version-1" {
		t.Fatalf("Refresh() = %#v", result)
	}

	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2", requests.Load())
	}

	if err := client.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}

	if status := client.Status(); status.State != StateClosed {
		t.Fatalf("closed status = %#v", status)
	}

	if !client.Bool("checkout", false) {
		t.Fatal("Close() removed the last snapshot")
	}

	if _, err := client.Refresh(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("Refresh() after close error = %v", err)
	}
}

func TestFailedRefreshKeepsBootstrapSnapshot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.WriteHeader(http.StatusServiceUnavailable)
	}))

	defer server.Close()

	client, err := New(Config{
		RuntimeAPIKey: "runtime-key",
		APIBaseURL:    server.URL,
		SyncMode:      SyncManual,
		Flags:         Flags{"checkout": {DefaultValue: true}},
	})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	err = client.Start(context.Background())

	if !errors.Is(err, ErrRequest) {
		t.Fatalf("Start() error = %v, want request error", err)
	}

	if !client.Bool("checkout", false) {
		t.Fatal("failed refresh discarded bootstrap flags")
	}

	status := client.Status()

	if status.State != StateStale || status.SnapshotSource != SnapshotSourceBootstrap || status.LastError == nil {
		t.Fatalf("status = %#v", status)
	}

	status.LastError.Message = "mutated"

	if client.Status().LastError.Message == "mutated" {
		t.Fatal("Status() exposed client-owned state")
	}
}

func TestConcurrentEvaluationAndStatus(t *testing.T) {
	client, err := New(Config{Flags: Flags{"flag": {DefaultValue: true}}})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	var wait sync.WaitGroup

	for range 20 {
		wait.Add(1)

		go func() {
			defer wait.Done()

			for range 100 {
				_ = client.Bool("flag", false)
				_ = client.Status()
			}
		}()
	}

	wait.Wait()
}
