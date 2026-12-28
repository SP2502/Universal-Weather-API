# Changelog

This project is a public source preview. Production deployment acceptance is still pending; historical development notes remain available in Git history.

## Unreleased

- `gateway --demo` and a `demo` Docker target start a local noncommercial evaluation gateway with one command. It needs no sign-up or provider key and prints requests that are ready to paste. The default image and all other startup rules are unchanged.
- `--demo-outage` makes one forecast source fail on purpose, to show fallback to a second source.
- README rewritten around what the gateway is for, with a real fallback response and the provider order for each kind of data.
- Documentation corrected to match the code: every error code, the `/v1/datasets` format, the required astronomy `date`, and US NWS and Bright Sky as experimental sources. The cURL examples now use `UWA_API_KEY` and `UWA_BASE_URL`.

## v0.1.0-preview.1 — 19 November 2026

- Self-hosted Go gateway with a lean v1 API for current weather, forecasts, geocoding, astronomy, and combined datasets.
- Scoped client keys, canonical versioned responses, provider provenance, bounded fallback, cache validation, and explicit provider policy and quotas.
- Native Ubuntu systemd and Windows SCM delivery, Docker packaging, and release checks.
- Local acceptance exercised disposable PostgreSQL and Redis, nine upstream services across the implemented data categories, local HTTPS, native service lifecycle, and fixture-backed load. See [release status](docs/release-status.md) for scope and remaining gates.

The [OpenAPI specification](docs/openapi.yaml) and [README](README.md) describe the candidate public contract.
