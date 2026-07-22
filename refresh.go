package featuregate

import (
	"context"
	"errors"
	"time"

	"github.com/featuregate/featuregate-go/internal/runtimeapi"
)

// Refresh fetches and atomically applies the latest remote snapshot.
// Overlapping refreshes share one request. If the leading caller cancels,
// remaining callers retry with their own contexts.
func (c *Client) Refresh(ctx context.Context) (RefreshResult, error) {
	if ctx == nil {
		return RefreshResult{}, configurationError("refresh", "context must not be nil")
	}

	for {
		c.mu.Lock()

		if c.closed {
			c.mu.Unlock()

			return RefreshResult{}, closedError("refresh")
		}

		if !c.config.hasRuntimeAPIKey {
			c.mu.Unlock()

			return RefreshResult{}, configurationError("refresh", "RuntimeAPIKey is required to refresh remote configuration")
		}

		if existing := c.inFlight; existing != nil {
			// Refreshes are coalesced, but each waiter keeps its own cancellation.
			// If the leader cancels, a surviving waiter loops and becomes leader.
			done := existing.done
			c.mu.Unlock()

			select {
			case <-ctx.Done():
				return RefreshResult{}, ctx.Err()
			case <-done:
				if err := ctx.Err(); err != nil {
					return RefreshResult{}, err
				}

				if existing.leaderCancelled {
					continue
				}

				return existing.result, existing.err
			}
		}

		call := &refreshCall{done: make(chan struct{})}
		c.inFlight = call

		c.mu.Unlock()

		result, err := c.refreshOnce(ctx)

		call.result = result
		call.err = err
		call.leaderCancelled = ctx.Err() != nil && !errors.Is(err, ErrClosed)

		c.mu.Lock()

		if c.inFlight == call {
			c.inFlight = nil
		}

		close(call.done)

		c.mu.Unlock()

		return result, err
	}
}

// refreshOnce performs network I/O without the client lock, then commits the
// complete result atomically. It is called only by the elected refresh leader.
func (c *Client) refreshOnce(callerContext context.Context) (RefreshResult, error) {
	c.mu.RLock()
	currentVersion := c.version
	currentETag := c.etag
	c.mu.RUnlock()

	// A request ends when either its caller gives up or the client is closed.
	// Keeping those lifetimes separate lets us report the correct public error.
	requestContext, cancel := context.WithCancel(callerContext)
	stopCancellation := context.AfterFunc(c.lifecycleContext, cancel)
	defer func() {
		stopCancellation()
		cancel()
	}()

	result, err := c.config.remote.Fetch(requestContext, runtimeapi.Cursor{
		Version: currentVersion,
		ETag:    currentETag,
	})

	if err != nil {
		err = runtimeAPIError(err)
	}

	now := time.Now().UTC()

	c.mu.Lock()

	defer c.mu.Unlock()

	if c.closed {
		return RefreshResult{}, closedError("refresh")
	}

	if callerContext.Err() != nil {
		return RefreshResult{}, callerContext.Err()
	}

	c.lastRefreshAt = now

	if err != nil {
		c.recordRefreshFailureLocked(err, now)

		return RefreshResult{}, err
	}

	// Commit all observable snapshot state under one lock. Evaluators therefore
	// see either the previous complete engine or the new complete engine.
	c.lastSuccessfulRefreshAt = now
	c.lastError = nil
	c.state = StateReady
	c.etag = result.ETag

	if result.Status == runtimeapi.FetchUpdated {
		c.engine = result.Engine
		c.source = SnapshotSourceRemote
		c.version = result.Version

		return RefreshResult{Status: RefreshUpdated, Version: result.Version}, nil
	}

	return RefreshResult{Status: RefreshNotModified, Version: result.Version}, nil
}

// recordRefreshFailureLocked updates health without discarding a usable
// snapshot. Authentication, configuration, and snapshot failures mark the
// client as errored; transient failures become stale when cached flags exist.
// The caller must hold c.mu for writing.
func (c *Client) recordRefreshFailureLocked(err error, occurredAt time.Time) {
	kind := ErrorKindRequest
	statusCode := 0
	var sdkError *Error

	if errors.As(err, &sdkError) {
		kind = sdkError.Kind
		statusCode = sdkError.StatusCode
	}

	c.lastError = &ErrorSummary{
		Kind:       kind,
		Message:    err.Error(),
		OccurredAt: occurredAt,
		StatusCode: statusCode,
	}

	if kind == ErrorKindAuthentication || kind == ErrorKindConfiguration || kind == ErrorKindSnapshot || c.source == SnapshotSourceNone {
		c.state = StateError
	} else {
		c.state = StateStale
	}
}
