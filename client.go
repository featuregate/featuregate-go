package featuregate

import (
	"context"
	"sync"
	"time"

	"github.com/featuregate/featuregate-go/internal/evaluation"
)

// Client owns an immutable flag snapshot and its optional remote synchronization lifecycle.
// Its methods are safe for concurrent use.
type Client struct {
	mu sync.RWMutex

	config normalizedConfig

	engine  evaluation.Engine
	source  SnapshotSource
	version string
	etag    string

	state                   State
	lastRefreshAt           time.Time
	lastSuccessfulRefreshAt time.Time
	lastError               *ErrorSummary

	started  bool
	closed   bool
	inFlight *refreshCall

	lifecycleContext context.Context
	cancelLifecycle  context.CancelFunc
}

type refreshCall struct {
	done            chan struct{}
	result          RefreshResult
	err             error
	leaderCancelled bool
}

// New creates a client without performing I/O.
func New(config Config) (*Client, error) {
	normalized, err := normalizeConfig(config)

	if err != nil {
		return nil, err
	}

	lifecycleContext, cancel := context.WithCancel(context.Background())

	client := &Client{
		config:           normalized,
		engine:           normalized.engine,
		source:           SnapshotSourceNone,
		state:            StateNotReady,
		lifecycleContext: lifecycleContext,
		cancelLifecycle:  cancel,
	}

	if normalized.hasFlags {
		client.state = StateReady

		if !normalized.hasRuntimeAPIKey {
			client.source = SnapshotSourceLocal
		} else {
			client.source = SnapshotSourceBootstrap
		}
	}

	return client, nil
}

// Start loads one remote snapshot and starts configured background synchronization.
// Successful starts are idempotent; a failed start may be retried.
func (c *Client) Start(ctx context.Context) error {
	if ctx == nil {
		return configurationError("start", "context must not be nil")
	}

	c.mu.RLock()

	if c.closed {
		c.mu.RUnlock()

		return closedError("start")
	}

	if !c.config.hasRuntimeAPIKey {
		c.mu.RUnlock()

		return configurationError("start", "RuntimeAPIKey is required to start remote synchronization")
	}

	if c.started {
		c.mu.RUnlock()

		return nil
	}

	c.mu.RUnlock()

	if _, err := c.Refresh(ctx); err != nil {
		return err
	}

	c.mu.Lock()

	if c.closed {
		c.mu.Unlock()

		return closedError("start")
	}

	if c.started {
		c.mu.Unlock()

		return nil
	}

	c.started = true
	shouldPoll := c.config.syncMode == SyncPolling

	c.mu.Unlock()

	if shouldPoll {
		go c.pollLoop()
	}

	return nil
}

// Close idempotently cancels background work and in-flight SDK requests.
// The last snapshot remains available for evaluation.
func (c *Client) Close() error {
	c.mu.Lock()

	if c.closed {
		c.mu.Unlock()

		return nil
	}

	c.closed = true
	c.state = StateClosed

	c.mu.Unlock()

	c.cancelLifecycle()

	return nil
}

// Status returns a race-safe snapshot of client health.
func (c *Client) Status() Status {
	c.mu.RLock()

	defer c.mu.RUnlock()

	status := Status{
		State:                   c.state,
		SnapshotSource:          c.source,
		SnapshotVersion:         c.version,
		LastRefreshAt:           c.lastRefreshAt,
		LastSuccessfulRefreshAt: c.lastSuccessfulRefreshAt,
	}

	if c.lastError != nil {
		copy := *c.lastError

		status.LastError = &copy
	}

	return status
}

// currentEngine returns the current immutable evaluation handle without
// holding the client lock during flag resolution.
func (c *Client) currentEngine() evaluation.Engine {
	c.mu.RLock()

	defer c.mu.RUnlock()

	return c.engine
}
