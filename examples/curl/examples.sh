#!/usr/bin/env bash
# Universal Weather API: cURL examples.
# Requests 1 to 3 work with the keyless demo: go run ./cmd/gateway --demo
# Copy the key it prints into UWA_API_KEY.

set -euo pipefail

BASE_URL="${UWA_BASE_URL:-http://127.0.0.1:8080}"
: "${UWA_API_KEY:?Set UWA_API_KEY to a gateway client key}"
TODAY="$(date -u +%F)"

request() {
  echo "=== $1 ==="
  curl -sS -H "X-API-Key: ${UWA_API_KEY}" "${BASE_URL}$2"
  echo
}

request "1. Forecast (New York)" "/v1/forecast?lat=40.7128&lon=-74.0060&points=3"
request "2. Forecast and sun times in one request" "/v1/datasets?datasets=forecast,astronomy&lat=40.7128&lon=-74.0060&forecast.points=3&astronomy.date=${TODAY}"
request "3. Place search (Paris, France)" "/v1/geocode?q=Paris,+France&limit=1"

# These need a provider key: OpenWeather or WeatherAPI for current weather,
# LocationIQ or Geoapify for coordinates to place name.
request "4. Current weather (New York)" "/v1/weather?lat=40.7128&lon=-74.0060"
request "5. Coordinates to place name" "/v1/geocode?lat=48.85837&lon=2.29448"
