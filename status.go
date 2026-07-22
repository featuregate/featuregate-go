package featuregate

import "time"

// State describes the client's lifecycle and snapshot freshness.
type State string

const (
	StateNotReady State = "not_ready"
	StateReady    State = "ready"
	StateStale    State = "stale"
	StateError    State = "error"
	StateClosed   State = "closed"
)

// SnapshotSource describes where the active flags came from.
type SnapshotSource string

const (
	SnapshotSourceNone      SnapshotSource = "none"
	SnapshotSourceLocal     SnapshotSource = "local"
	SnapshotSourceBootstrap SnapshotSource = "bootstrap"
	SnapshotSourceRemote    SnapshotSource = "remote"
)

// ErrorSummary is a safe snapshot of the most recent synchronization error.
type ErrorSummary struct {
	// Kind is the stable failure category.
	Kind ErrorKind
	// Message is a credential-safe description of the failure.
	Message string
	// OccurredAt records when the failed refresh completed.
	OccurredAt time.Time
	// StatusCode is the HTTP response status, or zero when unavailable.
	StatusCode int
}

// Status is an immutable snapshot of client health and synchronization state.
// Zero timestamps mean that the corresponding event has not occurred.
type Status struct {
	// State is the client's current lifecycle and health state.
	State State
	// SnapshotSource identifies where the active flags came from.
	SnapshotSource SnapshotSource
	// SnapshotVersion is the opaque remote version, or empty for local and
	// bootstrap snapshots that have not been refreshed successfully.
	SnapshotVersion string
	// LastRefreshAt records the latest completed remote refresh attempt.
	LastRefreshAt time.Time
	// LastSuccessfulRefreshAt records the latest successful remote refresh.
	LastSuccessfulRefreshAt time.Time
	// LastError describes the latest failed refresh and is cleared after a
	// successful refresh.
	LastError *ErrorSummary
}

// RefreshStatus describes the result of a snapshot refresh.
type RefreshStatus string

const (
	RefreshUpdated     RefreshStatus = "updated"
	RefreshNotModified RefreshStatus = "not_modified"
)

// RefreshResult reports whether a refresh changed the cached snapshot.
type RefreshResult struct {
	// Status reports whether the server supplied a replacement snapshot.
	Status RefreshStatus
	// Version is the active opaque snapshot version after the refresh.
	Version string
}
