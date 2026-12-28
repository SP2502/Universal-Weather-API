# Errors and retries

Every error uses the same format, whichever provider was involved:

```json
{
  "error": {
    "code": "FORECAST_UPSTREAM_FAILED",
    "message": "All eligible forecast providers failed",
    "status": 502,
    "request_id": "41bd04d8ebc2db1ff6d32f811282fa67",
    "retryable": true
  }
}
```

| Field | Meaning |
| --- | --- |
| `code` | Stable name for your code to check. |
| `message` | Explanation for people. It never includes credentials. |
| `status` | The HTTP status. |
| `request_id` | Matches the `X-Request-ID` response header. Quote it when you report a problem. |
| `retryable` | `true` when the same request may work later. |

UWA has already tried every eligible provider before it returns an "all providers failed" error.

## Client key

| Status | Code | Meaning | Retry? |
| --- | --- | --- | --- |
| 401 | `UNAUTHORIZED` | The key is missing or not valid. | No |
| 401 | `KEY_REVOKED` | The key was revoked. | No |
| 401 | `KEY_EXPIRED` | The key has expired. | No |
| 403 | `FORBIDDEN` | The key lacks a required scope. | No |
| 503 | `AUTH_BACKEND_UNAVAILABLE` | Keys cannot be checked right now. | Yes |

## Request

| Status | Code | Meaning | Retry? |
| --- | --- | --- | --- |
| 400 | `INVALID_QUERY_PARAMETER` | Weather request with a missing, unknown, or malformed parameter. | No |
| 400 | `INVALID_FORECAST_REQUEST` | The same, for forecasts. | No |
| 400 | `FORECAST_COORDINATES_REQUIRED` | Forecasts need `lat` and `lon` unless strict place names are on. | No |
| 400 | `GEOCODING_INVALID_REQUEST` | Place search text or coordinates are not valid. | No |
| 400 | `INVALID_astronomy_REQUEST` | Astronomy request not valid, for example no `date`. | No |
| 400 | `COORDINATES_REQUIRED` | This kind of data needs `lat` and `lon`. | No |
| 400 | `INVALID_DATASETS` | The `datasets` list is empty, too long, repeated, or has an unknown name. | No |
| 400 | `INVALID_LOCATION` | A datasets request needs one place name or one coordinate pair. | No |
| 400 | `INVALID_DATASET_OPTION` | An option such as `forecast.points` names a dataset you did not request, or is ambiguous. | No |
| 422 | `AMBIGUOUS_LOCATION` | The place name matches more than one place. Use coordinates. | No |
| 429 | `RATE_LIMIT_EXCEEDED` | Too many requests from this client. | Yes |
| 503 | `RATE_LIMIT_BACKEND_UNAVAILABLE` | Shared limits cannot be checked right now. | Yes |

## Providers

| Status | Code | Meaning | Retry? |
| --- | --- | --- | --- |
| 503 | `PROVIDER_NOT_AVAILABLE` | No allowed provider for this place and kind of data. Check the gateway's settings. | Yes |
| 503 | `FORECAST_PROVIDER_NOT_AVAILABLE` | The same, for forecasts. | Yes |
| 503 | `PROVIDER_POLICY_CHANGED` | The rules changed during the request. | Yes |
| 502 | `UPSTREAM_ERROR` | Every weather provider failed. | Yes |
| 502 | `FORECAST_UPSTREAM_FAILED` | Every forecast provider failed. | Yes |
| 502 | `FORECAST_DAILY_INVALID` | Not enough valid points for a daily summary. | Yes |
| 502 | `FORECAST_INVALID_RESULT` | The gateway could not use its own forecast result. | Yes |
| 502 | `GEOCODING_PROVIDER_ERROR` | Every place search provider failed. | Yes |
| 502 | `UPSTREAM_astronomy_FAILED` | The astronomy provider failed. A timeout returns the same code with status 504. | Yes |
| 502 | `PLACE_RESOLUTION_FAILED` | The place name could not be turned into coordinates. | No |
| 504 | `UPSTREAM_TIMEOUT` | Weather or place search ran out of time. | Yes |
| 504 | `FORECAST_TIMEOUT` | Forecast ran out of time. | Yes |

## Gateway

| Status | Code | Meaning | Retry? |
| --- | --- | --- | --- |
| 500 | `INTERNAL_ERROR`, `INTERNAL_SERVER_ERROR`, `SERIALIZATION_ERROR` | A fault in the gateway. Report it with the `request_id`. | No |
| 503 | `SERVICE_UNAVAILABLE` | `/readiness` only: the gateway is not ready for traffic. | Yes |

## Datasets requests

`/v1/datasets` can succeed in part. Status `207` means some data arrived: read `data` as usual and look in `errors` for the rest. Each entry there holds the error that kind of data would have returned alone, or `DATASET_TIMEOUT` or `DATASET_UNAVAILABLE`. If nothing arrived, the status is `503`.

Experimental routes follow the same pattern, with codes such as `AIR_QUALITY_UPSTREAM_FAILED` and `UPSTREAM_marine_FAILED`.

## Retrying well

1. Retry only when `retryable` is `true`.
2. Wait at least as long as the `Retry-After` header says, when there is one.
3. Double the wait each time and add some randomness, so many clients do not retry together.
4. Stop after three or four attempts.
