package featuregate

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRefreshCoalescesConcurrentCalls(t *testing.T) {
	var requests atomic.Int32

	entered := make(chan struct{})
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requests.Add(1)

		select {
		case <-entered:

		default:
			close(entered)
		}

		<-release

		_, _ = response.Write([]byte(snapshotResponse("version-1", true)))
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	errorsByCall := make(chan error, 2)

	go func() {
		_, err := client.Refresh(context.Background())

		errorsByCall <- err
	}()

	<-entered

	waiterContext := newDoneObservedContext(context.Background())

	go func() {
		_, err := client.Refresh(waiterContext)

		errorsByCall <- err
	}()

	<-waiterContext.observed

	close(release)

	for range 2 {
		if err := <-errorsByCall; err != nil {
			t.Fatalf("Refresh() error = %v", err)
		}
	}

	if requests.Load() != 1 {
		t.Fatalf("requests = %d, want 1", requests.Load())
	}
}

func TestCallerCancellationDoesNotPoisonStatus(t *testing.T) {
	started := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		close(started)
		<-request.Context().Done()
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual, RequestTimeout: time.Second})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		_, err := client.Refresh(ctx)

		done <- err
	}()

	<-started

	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Refresh() error = %v", err)
	}

	status := client.Status()

	if status.State != StateNotReady || status.LastError != nil || !status.LastRefreshAt.IsZero() {
		t.Fatalf("cancelled refresh changed status: %#v", status)
	}
}

func TestRefreshWaiterRetriesAfterLeaderCancellation(t *testing.T) {
	var requests atomic.Int32

	firstStarted := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if requests.Add(1) == 1 {
			close(firstStarted)
			<-request.Context().Done()

			return
		}

		_, _ = response.Write([]byte(snapshotResponse("version-1", true)))
	}))

	defer server.Close()

	client, err := New(Config{RuntimeAPIKey: "key", APIBaseURL: server.URL, SyncMode: SyncManual})

	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	leaderContext, cancelLeader := context.WithCancel(context.Background())
	leaderDone := make(chan error, 1)

	go func() {
		_, err := client.Refresh(leaderContext)

		leaderDone <- err
	}()

	<-firstStarted

	waiterBase, cancelWaiter := context.WithTimeout(context.Background(), time.Second)

	defer cancelWaiter()

	waiterContext := newDoneObservedContext(waiterBase)
	waiterDone := make(chan error, 1)

	go func() {
		_, err := client.Refresh(waiterContext)

		waiterDone <- err
	}()

	<-waiterContext.observed

	cancelLeader()

	if err := <-leaderDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("leader Refresh() error = %v", err)
	}

	if err := <-waiterDone; err != nil {
		t.Fatalf("waiter Refresh() error = %v", err)
	}

	if requests.Load() != 2 {
		t.Fatalf("requests = %d, want 2", requests.Load())
	}

	if !client.Bool("checkout", false) {
		t.Fatal("waiter did not apply retried snapshot")
	}
}

type doneObservedContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func newDoneObservedContext(ctx context.Context) *doneObservedContext {
	return &doneObservedContext{Context: ctx, observed: make(chan struct{})}
}

func (c *doneObservedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.observed) })

	return c.Context.Done()
}

var _ context.Context = (*doneObservedContext)(nil)
