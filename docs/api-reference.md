# API reference

This page covers the default `lean_v1` release profile. [Release status](release-status.md) lists what was tested. A route being present does **not** mean a provider is turned on for it. To try these requests without a provider key, start the [one-command demo](quickstart.md#one-command-demo).

The authoritative machine-readable **lean-v1** contract is [openapi.yaml](openapi.yaml). The separate [experimental API specification](openapi.experimental.yaml) describes deferred routes available only through `APP_RELEASE_PROFILE=full_experimental` in development/test. Deferred products are not part of the initial release.

UWA is a deterministic, self-hosted API gateway. Coordinates are accepted directly; place-name weather/forecast resolution needs `APP_WEATHER_PLACE_RESOLVER=strict` and a permitted, configured geocoding provider. A provider's geographic, product, licensing, quota and credential restrictions are enforced regardless of route availability.

## Authentication

Protected routes require a provisioned gateway client key with the appropriate `*:read` scope. Use `X-API-Key: <client-key>` or the supported bearer authorization. Client keys are **not** upstream provider keys. Do not put keys in URLs or published demos.

| Method | Route | Required scope | Availability |
|---|---|---|---|
| GET | `/v1/datasets` | Scope for each requested dataset | Lean v1; combines independent product results |
| GET | `/v1/weather` | `weather:read` | Lean v1; requires eligible current-weather provider |
| GET | `/v1/forecast` | `forecast:read` | Lean v1; requires eligible forecast provider |
| GET | `/v1/forecast/daily` | `forecast:read` | Lean v1; summaries derived from available samples |
| GET | `/v1/geocode` | `geocode:read` | Lean v1; depends on an eligible geocoder |
| GET | `/v1/astronomy` | `astronomy:read` | Lean v1; optional, requires approved provider |
| GET | `/health` | None | Process health; not upstream acceptance proof |
| GET | `/readiness` | None | Configured dependencies/capabilities |
| GET | `/liveness` | None | Process liveness |

`/metrics` is **not public by default**. It is disabled unless explicitly enabled with `APP_METRICS_MODE=loopback`, bound to loopback, and protected using a bearer token (`APP_METRICS_TOKEN`). The metrics endpoint is documented in the experimental/operational specification, not the public lean-v1 contract.

## Several kinds of data in one request

`/v1/datasets` takes one place and up to eight dataset names. Each dataset finds its own provider, with its own backups, budget, and cache.

```http
GET /v1/datasets?datasets=weather,forecast,astronomy&lat=40.7128&lon=-74.0060&forecast.points=3&astronomy.date=2026-12-28
X-API-Key: <provisioned-client-key>
```

| Part | How it works |
| --- | --- |
| `datasets` | Comma-separated: `weather`, `forecast`, `forecast-daily`, `geocode`, `astronomy`. The experimental profile adds `air-quality`, `history`, `marine`, and `alerts`. |
| Place | Either `lat` and `lon`, or one place name in `location` or `q`. Some datasets accept only coordinates, so coordinates are the safest choice. |
| Options | Put the dataset name first, as in `forecast.points=3`, `forecast-daily.days=3`, `geocode.limit=1`, or `astronomy.date=2026-12-28`. |

**Shape of the response.** Each part has its own `data` and `meta`, exactly as its own route would return them. This shortened example shows a partial result:

```json
{
  "data": {
    "astronomy": {
      "data": {"schema_version": "astronomy.v1", "date": "2026-12-28", "sunrise": "2026-12-28T07:19:17-05:00", "sunset": "2026-12-28T16:36:07-05:00"},
      "meta": {"provider": "sunrise_sunset", "cached": false, "fallback": false}
    }
  },
  "errors": {
    "forecast": {
      "status": 502,
      "error": {"code": "FORECAST_UPSTREAM_FAILED", "message": "All eligible forecast providers failed", "status": 502, "retryable": true}
    }
  },
  "meta": {"request_id": "b45a968118dd951b19784db6e432b669", "timestamp": "2026-12-28T14:08:25Z", "partial": true}
}
```

| Status | Meaning |
| --- | --- |
| `200` | Every dataset arrived. |
| `207` | Some arrived. Read `errors` for the others. |
| `403` | The key lacks a scope for at least one dataset. Nothing was fetched. |
| `503` | None arrived. |

## Current weather

```http
GET /v1/weather?lat=21.25&lon=81.63
X-API-Key: <provisioned-client-key>
```

**Illustrative schema example — not live weather:**

```json
{
  "data": {
    "schema_version": "weather.v1",
    "location": {"latitude": 21.25, "longitude": 81.63},
    "temperature": {"value": 25.5, "unit": "celsius"},
    "humidity": {"value": 65, "unit": "percent"},
    "condition": "partly_cloudy",
    "observed_at": "2026-01-01T12:00:00Z"
  },
  "meta": {
    "request_id": "illustrative-request-id",
    "timestamp": "2026-01-01T12:00:01Z",
    "provider": "openweather",
    "cached": false,
    "fallback": false
  }
}
```

Required fields and optional values are defined in [OpenAPI](openapi.yaml) and the Go schema `schemas/weather/v1/weather.go`. Humidity can be absent; absence does not mean 0%. `observed_at` is the observation time supplied or justified by the data source, not the HTTP request time. The example metadata is illustrative, not evidence of a completed upstream request.

## Forecasts

```http
GET /v1/forecast?lat=21.25&lon=81.63&points=48
X-API-Key: <provisioned-client-key>
```

The default `points` count is 24; accepted bounds are 1–168. Points are **available forecast samples**, not guaranteed consecutive clock-hours. Each point includes `valid_at`, temperature, and normalized condition; the response uses `forecast.v1` and a model-forecast data kind. This is distinct from the current-weather observation endpoint.

```http
GET /v1/forecast/daily?lat=21.25&lon=81.63
X-API-Key: <provisioned-client-key>
```

Use `days` to ask for 1–7 UTC dates; the default is 7. Daily summaries aggregate available forecast samples by UTC date; reported minimum/maximum are **sampled values**, not certified daily extremes.

## Geocoding

```http
GET /v1/geocode?q=Raipur%2C%20Chhattisgarh%2C%20India
X-API-Key: <provisioned-client-key>
```

For reverse geocoding, supply supported `lat` and `lon` parameters. Returned results use `location.v1` with validated coordinates. Geographic confidence is only present if justified by provider data; ambiguous place names must not be silently treated as a verified match.

## Astronomy

```http
GET /v1/astronomy?lat=21.25&lon=81.63&date=2026-12-28
X-API-Key: <provisioned-client-key>
```

`date` is required, as `YYYY-MM-DD`. This is an optional calculated-data product. Specific events may be null or unavailable, including for polar locations, and should not be fabricated.

## Options shared by data routes

| Option | Use |
| --- | --- |
| `provider` | Use only this source, for example `provider=open_meteo_forecast`. This turns fallback off for the request. |
| `policy` | `AVAILABILITY_FIRST` (default), `LATENCY_FIRST`, `COST_FIRST`, or `PRIORITY_FIRST`. The `lean_v1` profile accepts these but always orders by fixed priority and measured health. |

## Errors, attribution, and deployment

The [error guide](error-handling.md) lists every code and when to retry. Protected endpoints can return authentication/authorization failures, invalid requests, quota rejections, unavailable providers, invalid upstream data, and timeouts. Consult the [OpenAPI specification](openapi.yaml) for each documented error response. Successful replies preserve provenance, provider attribution and fallback/cache metadata as applicable.

For production, configure genuine PostgreSQL, shared Redis, explicit provider budgets and operator-approved policy/credentials. Use `gateway --check-config` for **offline** validation. Use `uapctl doctor --json` for offline diagnostics; neither command contacts live upstream services or certifies the installation.

Additional deployment information: [Quickstart](quickstart.md) · [Authentication](authentication.md) · [Configuration](configuration.md).
