# Local quickstart

## One-command demo

With Docker, in Bash or PowerShell:

```bash
docker run --rm -p 127.0.0.1:8080:8080 "$(docker build -q --target demo -f deployments/docker/Dockerfile https://github.com/SP2502/Universal-Weather-API.git)"
```

Or, from a clone with Go installed:

```bash
go run ./cmd/gateway --demo
```

Paste a printed request into a second terminal. In older Windows PowerShell, type `curl.exe` instead of `curl`. If port 8080 is busy, change the first `8080` in the Docker command and use that port in the printed requests; with Go, set `APP_PORT`.

| The demo | Details |
| --- | --- |
| Data | Forecast, air quality, history, marine, and geocoding from Open-Meteo; sun and moon times from Sunrise-Sunset; Bright Sky as a second forecast source for an area inside Germany that includes Berlin. |
| Current weather | Off unless you pass `OPENWEATHER_API_KEY` or `WEATHERAPI_API_KEY`. |
| MET Norway | Off unless you set `APP_MET_NORWAY_USER_AGENT` to your own app name and contact, which its terms require. It then becomes the first forecast source, with Open-Meteo as fallback everywhere. |
| Client key | Random at every start, read-only, and valid until the demo stops or 24 hours pass. |
| Limits | At most 30 calls a minute and 300 a day to each upstream service, counted in memory. These are local caps, not vendor allowances. |
| Storage | Memory only. Nothing is kept after it stops. |

`--demo-outage SOURCE` makes one forecast source fail on purpose, without contacting it, so you can see fallback. Use `open_meteo_forecast` with the printed Berlin request.

The demo uses the `full_experimental` profile and declares noncommercial use, because Open-Meteo's free hosted service is noncommercial only. Show the attribution returned in each response. The demo refuses to start with staging, production, PostgreSQL, Redis, a custom provider policy, or a custom budget. Keep the port published on `127.0.0.1`. For anything beyond evaluation, use the steps below.

**If the New York forecast returns `FORECAST_UPSTREAM_FAILED`:** Open-Meteo limits free use per network address, so a shared office, VPN, or cloud connection can run out for the day. The demo also prints a Berlin request, which has a second source, or you can set `APP_MET_NORWAY_USER_AGENT` to get a second source everywhere.

The gateway connects to providers directly and does not use `HTTP_PROXY` or `HTTPS_PROXY`, so the demo needs a network that allows direct HTTPS.

## Run with your own providers

These steps start a loopback development gateway with memory stores. A real weather response requires an approved upstream account and provider policy. See the [README](../README.md) for product scope and release status.

## Prerequisites

Install Go 1.27.4 or a newer supported security-patched release. From the repository root, run `go mod download` and `go test ./...`.

## Windows PowerShell

In the terminal where you start the gateway:

```powershell
$env:APP_DEV_CLIENT_KEY = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:OPENWEATHER_API_KEY = '<your OpenWeather key>'
go run ./cmd/gateway --check-config
go run ./cmd/gateway
```

In another terminal, check the process and make a request. Copy the generated development key from the first terminal's environment into `$env:UAP_API_KEY` locally; do not paste it into a public log.

```powershell
Invoke-RestMethod http://127.0.0.1:8080/liveness
$env:UAP_API_KEY = '<same generated development client key>'
Invoke-RestMethod -Headers @{ 'X-API-Key' = $env:UAP_API_KEY } 'http://127.0.0.1:8080/v1/weather?lat=51.5074&lon=-0.1278'
```

## Ubuntu / Bash

```bash
export APP_DEV_CLIENT_KEY="$(openssl rand -hex 32)"
export OPENWEATHER_API_KEY='<your OpenWeather key>'
go run ./cmd/gateway --check-config
go run ./cmd/gateway
```

In another terminal, check `curl http://127.0.0.1:8080/liveness`. Copy the development key into `UAP_API_KEY` in that terminal and request:

```bash
curl -H "X-API-Key: $UAP_API_KEY" 'http://127.0.0.1:8080/v1/weather?lat=51.5074&lon=-0.1278'
```

The weather call can return an unavailable-provider error when no eligible upstream is enabled. OpenWeather and WeatherAPI supply current weather; LocationIQ supplies geocoding. Forecast needs its own eligible forecast provider. Never exceed your provider plan's allowance. See [provider setup](provider-guide.md), [configuration](configuration.md), [authentication](authentication.md), and [API reference](api-reference.md).
