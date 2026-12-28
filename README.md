# Universal Weather API

[![CI](https://github.com/SP2502/Universal-Weather-API/actions/workflows/ci.yml/badge.svg)](https://github.com/SP2502/Universal-Weather-API/actions/workflows/ci.yml)

**One weather API in front of many providers.** Ask for a place and the kinds of data you need. UWA picks a provider for each one, switches to a backup if it fails, and returns the same JSON format every time.

It is a gateway you host yourself, written in Go and MIT licensed. There is no UWA account, and no AI in the routing.

[Website](https://universalweather.vercel.app/) · [Quickstart](docs/quickstart.md) · [API reference](docs/api-reference.md) · [Providers](docs/provider-guide.md) · [Contribute](CONTRIBUTING.md)

> **Release status:** public source preview, tested locally with real databases and live providers. Public production checks are still pending. [See what passed and what is left](docs/release-status.md).

## Try it in one command

You need Docker. You do not need Go, a clone, a sign-up, or a provider key. The same line works in Bash and PowerShell:

```bash
docker run --rm -p 127.0.0.1:8080:8080 "$(docker build -q --target demo -f deployments/docker/Dockerfile https://github.com/SP2502/Universal-Weather-API.git)"
```

The first run builds quietly, so give it a minute or two. It then prints `curl` commands to paste into another terminal, with a random client key already filled in.

**Watch it fail over.** Add `--demo-outage open_meteo_forecast` to the end of the command. That source now fails on purpose, and another one answers the Berlin request. This is a real response, shortened to one point:

```json
{
  "data": {
    "schema_version": "forecast.v1",
    "data_kind": "model_forecast",
    "location": {"latitude": 52.52, "longitude": 13.405},
    "points": [
      {
        "valid_at": "2026-12-28T14:00:00Z",
        "temperature": {"value": 8.5, "unit": "celsius"},
        "condition": "cloudy",
        "source_condition": "cloudy"
      }
    ]
  },
  "meta": {
    "request_id": "73dff4ac4ec87b999225856e5d9539db",
    "timestamp": "2026-12-28T14:08:26.587564773Z",
    "provider": "bright_sky",
    "cached": false,
    "fallback": true,
    "attribution": [
      {
        "provider": "bright_sky",
        "text": "Data from Deutscher Wetterdienst (DWD) via Bright Sky",
        "url": "https://brightsky.dev/"
      }
    ]
  }
}
```

Your app reads the same fields whichever source answers. `meta` says who answered and whether it was a backup.

Have Go and a clone? Run `go run ./cmd/gateway --demo`. The demo is for local, noncommercial evaluation. [What it turns on, and its limits](docs/quickstart.md#one-command-demo).

## Why it exists

| Using weather providers directly | With UWA |
| --- | --- |
| A good source in one country may not cover another. | **Routing.** Each request goes only to sources that cover the place and offer that kind of data. |
| A provider goes down, or your quota runs out, and your app breaks. | **Fallback.** UWA tries the next eligible source within the same request. |
| Every provider has its own fields, units, and error messages. | **Normalization.** One versioned JSON format for each kind of data, and one error format. |
| Changing provider means changing your app. | You change the gateway's settings. Your app stays the same. |

```mermaid
flowchart LR
    A[Your app] -->|place + kinds of data| B[UWA gateway]
    B --> C{Who covers this place<br/>and this kind of data?}
    C -->|first choice| D[Provider X]
    C -.->|if X fails| E[Provider Y]
    D --> F[Check and convert]
    E --> F
    F -->|one JSON format| A
```

## Several kinds of data in one request

`GET /v1/datasets` takes one place and a list of what you need:

```text
GET /v1/datasets?datasets=weather,forecast,astronomy&lat=40.7128&lon=-74.0060&forecast.points=3&astronomy.date=2026-12-28
```

Each kind finds its own provider and has its own backups. If one part fails, the others still arrive with status `207`, and the failed part explains why. See the [response format](docs/api-reference.md#several-kinds-of-data-in-one-request).

## The provider depends on the place and the data

This is the built-in order when every listed source is turned on. You decide which ones are.

| Kind of data | New York | Berlin | Elsewhere |
| --- | --- | --- | --- |
| Current weather | OpenWeather → WeatherAPI | OpenWeather → WeatherAPI | OpenWeather → WeatherAPI |
| Forecast | MET Norway → Open-Meteo → US NWS* | MET Norway → Open-Meteo → Bright Sky* | MET Norway → Open-Meteo |
| Place search | LocationIQ → Geoapify → Open-Meteo | LocationIQ → Geoapify → Open-Meteo | LocationIQ → Geoapify → Open-Meteo |
| Sun and moon times | Sunrise-Sunset | Sunrise-Sunset | Sunrise-Sunset |
| Air quality*, history*, marine* | Open-Meteo | Open-Meteo | Open-Meteo |
| Weather alerts* | US NWS | None yet | None yet |

\* Experimental: development and test only, not in the default release profile.

- The order is a fixed priority adjusted by measured health. It is not a claim about which source is more accurate.
- Kinds of data with one source have no backup yet. [Adding a provider](CONTRIBUTING.md#add-a-provider) is a great way to contribute.
- Current weather and forecasts carry temperature, humidity, and conditions. Wind is not included yet.
- You can write your own rules, such as "do not use this provider in this area", in a [policy file](docs/provider-guide.md#configure-a-provider).

## Endpoints

| Endpoint | What you get | Client key scope |
| --- | --- | --- |
| `GET /v1/datasets` | Several kinds of data in one request | The scope of each one |
| `GET /v1/weather` | Current weather | `weather:read` |
| `GET /v1/forecast` | Forecast points | `forecast:read` |
| `GET /v1/forecast/daily` | Daily low and high from those points | `forecast:read` |
| `GET /v1/geocode` | Place name to coordinates, or the reverse | `geocode:read` |
| `GET /v1/astronomy` | Sun and moon times | `astronomy:read` |

`/health`, `/liveness`, and `/readiness` need no key. The [OpenAPI file](docs/openapi.yaml) is the public contract. Air quality, history, marine, and alerts are in the [experimental OpenAPI file](docs/openapi.experimental.yaml).

## Use your own providers

With Go 1.27.4 or newer, from a clone, in Bash:

```bash
export APP_DEV_CLIENT_KEY="$(openssl rand -hex 32)"
export OPENWEATHER_API_KEY='<your OpenWeather key>'
go run ./cmd/gateway
```

In another terminal, send the same client key:

```bash
curl -H "X-API-Key: <your APP_DEV_CLIENT_KEY>" "http://127.0.0.1:8080/v1/weather?lat=40.7128&lon=-74.0060"
```

The [quickstart](docs/quickstart.md#run-with-your-own-providers) has the PowerShell version. The [provider guide](docs/provider-guide.md) covers keys, rules, and budgets. Most sources need more than a key: UWA also checks that you allowed them, that they cover the place, and that your budget has room.

## Run it on a server

Staging and production need PostgreSQL, Redis, client keys with limited scopes, a budget for every provider, a reviewed provider policy, and HTTPS in front. The gateway refuses to start there without the essentials. Run `gateway --check-config` first: it checks your settings offline.

- **Set up:** [Configuration](docs/configuration.md) · [Client keys](docs/authentication.md) · [Windows, Linux, and Docker](docs/CROSS_PLATFORM_SERVERS.md)
- **Use:** [API reference](docs/api-reference.md) · [Errors and retries](docs/error-handling.md) · [Client examples](examples/)
- **Understand:** [Architecture](ARCHITECTURE.md) · [Security policy](SECURITY.md) · [Release security baseline](docs/RELEASE_SECURITY_BASELINE.md) · [Changelog](CHANGELOG.md)

## License

The code is [MIT licensed](LICENSE). Weather data is not covered by that license. Each provider has its own terms, and your app must show the attribution returned in `meta.attribution`. Hosted Open-Meteo's free service is for noncommercial use only. See [third-party notices](THIRD_PARTY_NOTICES.md).
