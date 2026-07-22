// Package featuregate provides FeatureGate's server-side Go SDK.
//
// A Client evaluates flags locally from an immutable snapshot. Remote clients
// can load snapshots from FeatureGate and keep them current with background
// polling, while local clients can be constructed entirely from in-memory
// flags.
package featuregate
