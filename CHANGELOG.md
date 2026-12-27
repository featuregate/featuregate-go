# Changelog

All notable changes to the FeatureGate Go SDK are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and releases use
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2026-12-27

### Deprecated

- FeatureGate has shut down. This module is no longer maintained. No code changes since 0.1.0.

## [0.1.0] - 2026-07-22

### Added

- Local Boolean, string, float64, int64, and JSON object evaluation with safe fallbacks and details.
- Immutable targeting contexts, ordered rules, kill switches, nested attributes, and deterministic
  percentage rollouts.
- Remote snapshot startup and manual refresh with bearer authentication, strict validation, ETag
  revalidation, request timeouts, and last-known-good behavior.
- Default background polling with jitter, `Retry-After` support, status snapshots, and an optional
  background error hook.
- Race-safe client lifecycle, cancellation, coalesced refreshes, and idempotent shutdown.

[Unreleased]: https://github.com/featuregate/featuregate-go/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/featuregate/featuregate-go/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/featuregate/featuregate-go/releases/tag/v0.1.0
