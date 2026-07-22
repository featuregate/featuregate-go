package featuregate

import (
	"errors"
	"math/rand"
	"time"
)

// pollLoop refreshes until the client lifecycle ends, applying jitter on every
// interval and honoring a longer server-provided Retry-After delay.
func (c *Client) pollLoop() {
	// Jitter spreads synchronized application starts across the polling window.
	delay := jitterDuration(c.config.pollInterval, 0.1)

	for {
		timer := time.NewTimer(delay)

		select {
		case <-c.lifecycleContext.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		_, err := c.Refresh(c.lifecycleContext)

		if c.lifecycleContext.Err() != nil {
			return
		}

		delay = jitterDuration(c.config.pollInterval, 0.1)

		if err != nil {
			// Retry-After is a lower bound; it must never make polling more
			// aggressive than the configured jittered interval.
			if retryAfter := retryAfterFromError(err); retryAfter > delay {
				delay = retryAfter
			}

			c.emitBackgroundError(err)
		}
	}
}

func retryAfterFromError(err error) time.Duration {
	var sdkError *Error

	if errors.As(err, &sdkError) {
		return sdkError.RetryAfter
	}

	return 0
}

func jitterDuration(value time.Duration, ratio float64) time.Duration {
	minimum := float64(value) * (1 - ratio)
	span := float64(value) * ratio * 2

	return time.Duration(minimum + rand.Float64()*span)
}

// emitBackgroundError isolates application-owned callbacks from polling. It
// deliberately does not wait for callbacks during Close.
func (c *Client) emitBackgroundError(err error) {
	c.mu.RLock()

	closed := c.closed
	handler := c.config.onError

	c.mu.RUnlock()

	if closed || handler == nil {
		return
	}

	// Close is cancellation-first: it does not wait for application callbacks.
	// The callback may therefore already be running, or begin after Close returns.

	// Application callbacks are outside the SDK's trust boundary. A panic must
	// not terminate the polling goroutine or the host process.
	defer func() {
		_ = recover()
	}()

	handler(err)
}
