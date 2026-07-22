package featuregate

import (
	"net/http"
	"strings"
	"time"

	"github.com/featuregate/featuregate-go/internal/evaluation"
	"github.com/featuregate/featuregate-go/internal/runtimeapi"
)

const (
	defaultAPIBaseURL     = "https://api.featuregate.dev"
	defaultRequestTimeout = 2 * time.Second
	defaultPollInterval   = 30 * time.Second
)

// SyncMode controls remote snapshot synchronization after Start succeeds.
type SyncMode uint8

const (
	// SyncDefault selects polling for remote clients.
	SyncDefault SyncMode = iota
	// SyncManual disables background synchronization.
	SyncManual
	// SyncPolling refreshes the snapshot periodically.
	SyncPolling
)

// Config configures a Client. RuntimeAPIKey, Flags, or both must be provided.
// The zero values for APIBaseURL, RequestTimeout, PollInterval, and SyncMode
// select their documented defaults.
type Config struct {
	// RuntimeAPIKey authenticates snapshot requests. It is optional when Flags
	// provides a fully local snapshot and must be kept server-side and secret.
	RuntimeAPIKey string
	// Flags provides local-only or bootstrap definitions. New validates and
	// copies the complete snapshot; nil means no local snapshot was provided.
	Flags Flags

	// APIBaseURL overrides the FeatureGate Runtime API endpoint. The empty value
	// uses the production endpoint.
	APIBaseURL string
	// HTTPClient performs snapshot requests. New shallow-copies a supplied
	// client and disables redirects so credentials cannot cross origins.
	HTTPClient *http.Client
	// RequestTimeout bounds each snapshot request. Zero selects two seconds.
	RequestTimeout time.Duration
	// SyncMode controls background synchronization after Start. Zero selects
	// polling.
	SyncMode SyncMode
	// PollInterval is the base polling cadence. Zero selects 30 seconds; each
	// actual interval is jittered to avoid synchronized clients.
	PollInterval time.Duration

	// OnError receives background polling failures. Synchronous Start and
	// Refresh failures are returned directly instead. The callback must return
	// promptly and may begin or continue running after Close returns.
	OnError func(error)
}

type normalizedConfig struct {
	hasRuntimeAPIKey bool
	engine           evaluation.Engine
	hasFlags         bool
	remote           *runtimeapi.Client
	syncMode         SyncMode
	pollInterval     time.Duration
	onError          func(error)
}

// normalizeConfig is the only place where public zero values become concrete
// runtime policy. It also constructs owned internal dependencies so Client can
// treat its configuration as immutable after New returns.
func normalizeConfig(config Config) (normalizedConfig, error) {
	if config.RuntimeAPIKey != "" && strings.TrimSpace(config.RuntimeAPIKey) == "" {
		return normalizedConfig{}, configurationError("create client", "RuntimeAPIKey must not be blank")
	}

	hasRuntimeKey := config.RuntimeAPIKey != ""
	hasFlags := config.Flags != nil

	if !hasRuntimeKey && !hasFlags {
		return normalizedConfig{}, configurationError("create client", "RuntimeAPIKey or Flags is required")
	}

	baseURL := config.APIBaseURL

	if baseURL == "" {
		baseURL = defaultAPIBaseURL
	}

	requestTimeout := config.RequestTimeout

	if requestTimeout == 0 {
		requestTimeout = defaultRequestTimeout
	}

	if requestTimeout < 0 {
		return normalizedConfig{}, configurationError("create client", "RequestTimeout must be positive")
	}

	pollInterval := config.PollInterval

	if pollInterval == 0 {
		pollInterval = defaultPollInterval
	}

	if pollInterval < 0 {
		return normalizedConfig{}, configurationError("create client", "PollInterval must be positive")
	}

	syncMode := config.SyncMode

	if syncMode == SyncDefault {
		syncMode = SyncPolling
	}

	if syncMode != SyncManual && syncMode != SyncPolling {
		return normalizedConfig{}, configurationError("create client", "SyncMode is not supported")
	}

	engine, err := normalizeFlags(config.Flags)

	if err != nil {
		return normalizedConfig{}, err
	}

	// Construct the adapter for local-only clients too. This keeps New's
	// validation deterministic when optional HTTP settings are supplied, while
	// still performing no network I/O.
	remote, err := runtimeapi.New(runtimeapi.Config{
		RuntimeAPIKey: config.RuntimeAPIKey,
		APIBaseURL:    baseURL,
		HTTPClient:    config.HTTPClient,
		Timeout:       requestTimeout,
	})

	if err != nil {
		return normalizedConfig{}, runtimeAPIError(err)
	}

	return normalizedConfig{
		hasRuntimeAPIKey: hasRuntimeKey,
		engine:           engine,
		hasFlags:         hasFlags,
		remote:           remote,
		syncMode:         syncMode,
		pollInterval:     pollInterval,
		onError:          config.OnError,
	}, nil
}
