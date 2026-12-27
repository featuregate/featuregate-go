# FeatureGate Go SDK

[![CI](https://github.com/featuregate/featuregate-go/actions/workflows/ci.yml/badge.svg)](https://github.com/featuregate/featuregate-go/actions/workflows/ci.yml)

The official server-side Go SDK for [FeatureGate](https://featuregate.dev). It loads an environment
snapshot, evaluates flags locally, and keeps serving the last usable configuration through
transient failures.

> [!CAUTION]
> **Deprecated:** FeatureGate has shut down. This SDK is no longer maintained and its API is offline.

> [!WARNING]
> **Beta status:** All `0.x` releases are unstable. Public APIs may change before `1.0.0`, and only
> the latest `0.x` release is supported.

## Requirements

- Go 1.23 or newer
- A trusted server environment for remote runtime keys

## Installation

```sh
go get github.com/featuregate/featuregate-go
```

## Quick start

Create one client for each runtime API key, start it during application startup, and close it during
shutdown:

```go
package main

import (
	"context"
	"log"
	"os"
	"time"

	featuregate "github.com/featuregate/featuregate-go"
)

func main() {
	client, err := featuregate.New(featuregate.Config{
		RuntimeAPIKey: os.Getenv("FEATUREGATE_RUNTIME_API_KEY"),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Start(ctx); err != nil {
		log.Fatal(err)
	}

	checkoutEnabled := client.Bool("checkout", false)
	_ = checkoutEnabled
}
```

`New` validates configuration and takes owned copies, but performs no I/O. `Start` loads one remote
snapshot and then starts 30-second background polling. Failed refreshes leave the last usable
snapshot available.

## Evaluation

Every evaluation requires a safe fallback:

```go
enabled := client.Bool("checkout", false)
heading := client.String("checkout-heading", "Checkout")
ratio := client.Float64("rollout-ratio", 0)
pageSize := client.Int64("page-size", 25)
theme := client.Object("theme", map[string]any{"mode": "system"})
```

Each getter has a details form with the flag key, value, reason, and whether the fallback was used:

```go
details := client.BoolDetails("checkout", false)
log.Println(details.Value, details.Reason, details.UsedDefault)
```

Evaluation reasons are `environment_default`, `targeting_match`, `kill_switch`, `flag_not_found`,
and `type_mismatch`. Object values are defensive copies.

### Targeting

Bind an immutable context once and reuse its evaluator for several flags:

```go
evaluationContext, err := featuregate.NewEvaluationContext(
	"customer-123",
	map[string]any{
		"account": map[string]any{"plan": "pro"},
		"country": "AU",
	},
)
if err != nil {
	log.Fatal(err)
}

evaluator := client.WithContext(evaluationContext)
enabled := evaluator.Bool("pro-checkout", false)
```

Context attributes must be JSON-compatible. The constructor validates, normalizes, and copies them,
so later caller mutations cannot change evaluation behavior. Targeting supports nested paths,
ordered `all`/`any` rules, equality and list operators, and deterministic percentage rollouts.

## Local and bootstrap flags

Use `Flags` without a runtime key for fully local evaluation:

```go
client, err := featuregate.New(featuregate.Config{Flags: featuregate.Flags{
	"checkout": {DefaultValue: true},
}})
```

Local clients are ready immediately and do not need `Start`. Calling `Start` or `Refresh` without a
runtime key returns a configuration error. `New` also verifies that every rule value has the same
type as its flag's default value.

Provide both `Flags` and `RuntimeAPIKey` to make bootstrap values available before a remote snapshot
loads. A successful refresh atomically replaces the complete bootstrap snapshot; failures preserve
it.

## Synchronization and health

Remote clients poll every 30 seconds by default. Set `SyncMode: featuregate.SyncManual` for only
explicit `Refresh` calls, or set `PollInterval` to change the cadence. Requests use a two-second
timeout by default and accept a custom `*http.Client` through `Config.HTTPClient`.

`Status` never performs I/O and is safe to call concurrently:

```go
status := client.Status()
log.Println(status.State)           // not_ready, ready, stale, error, or closed
log.Println(status.SnapshotSource)  // none, local, bootstrap, or remote
log.Println(status.SnapshotVersion)
```

Use `Config.OnError` to observe background polling failures. Synchronous `Start` and `Refresh`
failures are returned to their callers instead. Error callbacks should return promptly and may begin
or continue running after `Close` returns. FeatureGate never logs from the SDK.

`Close` is idempotent, cancels SDK-owned requests and polling, and leaves the last snapshot
available for local evaluation.

## Errors

Use `errors.Is` for categories and `errors.As` when structured metadata is needed:

```go
if _, err := client.Refresh(ctx); err != nil {
	switch {
	case errors.Is(err, featuregate.ErrAuthentication):
		// The runtime key was rejected.
	case errors.Is(err, featuregate.ErrRequest):
		// A transient request failure occurred.
	}

	var sdkError *featuregate.Error
	if errors.As(err, &sdkError) {
		log.Println(sdkError.StatusCode, sdkError.RetryAfter)
	}
}
```

Other categories are `ErrConfiguration`, `ErrSnapshot`, and `ErrClosed`. Error messages never
include runtime keys or response bodies.

## OpenFeature

The core API is designed to support an optional OpenFeature provider without coupling every user to
the OpenFeature module or its higher Go-version requirement. The adapter will be released as a
separate module after the core v0.1 release.

## Development

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
```

Tests use only the standard library. The root package is the supported SDK API; implementation-only
evaluation, JSON normalization, and Runtime API protocol code lives under `internal/`. See
[RELEASING.md](./RELEASING.md) for the tag-based Go module release process.

Within functions, use blank lines to separate logical phases such as setup, validation, state
mutation, branching, and return. Keep statements that form one operation together; spacing should
make control flow easier to scan rather than adding a blank line mechanically after every statement.

## Security

Runtime API keys are secrets. Keep them in trusted server environments and never include them in
browser or mobile applications. Snapshot requests reject redirects so credentials cannot be
forwarded to another origin.

Feature flags are not an authorization boundary. Continue enforcing permissions, entitlements,
billing rules, and other security-sensitive decisions in application code.

## License

MIT
