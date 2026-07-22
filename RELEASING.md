# Releasing the FeatureGate Go SDK

Go module releases are source tags. There is no package archive or registry upload step.

## Prepare a release

1. Choose the exact Semantic Version based on consumer impact.
2. Move entries from `Unreleased` into a dated section in `CHANGELOG.md`.
3. Confirm the repository is public so the Go module proxy and pkg.go.dev can read it.
4. Run the release checks:

   ```sh
   gofmt -w *.go
   go vet ./...
   go test ./...
   go test -race ./...
   ```

5. Merge the reviewed release commit through the normal pull request process.

The Git tag is the SDK version source of truth. Do not add or update a version constant in source.

## Publish a release

Create and push an annotated tag on the reviewed commit:

```sh
git tag -a v0.1.0 -m "FeatureGate Go SDK v0.1.0"
git push origin v0.1.0
```

The release workflow validates the tag and changelog entry, runs the full quality suite, and creates
the matching GitHub Release from the curated changelog. All `v0.*` GitHub Releases are marked as
prereleases.

After the workflow succeeds, verify public module discovery:

```sh
GOPROXY=https://proxy.golang.org go list -m github.com/featuregate/featuregate-go@v0.1.0
```

Then request or verify indexing at
`https://pkg.go.dev/github.com/featuregate/featuregate-go@v0.1.0`.

## Maintenance lines

Create a `release/0.x` branch only when an older line needs a supported fix. Apply and review the
change there, tag it normally, and forward-port it to newer supported lines when applicable.
