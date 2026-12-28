# Contributing

Thanks for helping improve Universal Weather API.

## Set up

Use Go 1.27.4 or a newer supported security-patched release. The Go 1.22 line in `go.mod` is the language compatibility floor.

```bash
go mod download
```

```bash
go run ./cmd/gateway --demo
```

The demo needs no provider key, so you can see a change working straight away.

## Before you open a pull request

```bash
gofmt -l .
```

```bash
go vet ./...
```

```bash
go test ./...
```

`gofmt` should print nothing. Tests use local stand-ins, not live providers. CI also runs race tests, Staticcheck, a vulnerability scan, Windows tests, and a Docker build.

- Add tests when behavior changes.
- Update [OpenAPI](docs/openapi.yaml) and the user docs when a route or response changes.
- Keep existing response formats and the lean v1 contract compatible.
- Write an [ADR](adr/) for a significant architecture change.
- Never commit credentials, private logs, or customer data.

In the pull request, say what changed, which tests you ran, and any limits that remain.

## Add a provider

Air quality, history, marine, alerts, and sun and moon times have only one source each, so a second source there gives people real failover.

1. **Check the terms first:** permitted use, attribution, caching, and rate limits.
2. **Adapter:** add a package in `providers/` that fetches data and reports its name, priority, and attribution. Keep everything specific to the provider here.
3. **Format:** convert the reply in `internal/normalization/`, and add it to `catalog.go`. Reject missing or impossible values. See the [conformance rules](docs/PROVIDER_SCHEMA_CONFORMANCE.md).
4. **Rules:** add a disabled entry to `DefaultDocument` in `internal/providerpolicy/catalog.go` and to `configs/provider-policy.example.json`.
5. **Switch:** register it behind an `APP_ENABLE_...` setting in `cmd/gateway/providers.go`.
6. **Tests and docs:** test with a local stand-in server, then update the [provider guide](docs/provider-guide.md).

## Report a security issue

Follow [SECURITY.md](SECURITY.md). Do not open a public issue.
