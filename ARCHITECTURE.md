# Architecture

Universal Weather API is one Go program: a modular monolith with no required companion services in development. Staging and production add PostgreSQL for client keys and Redis for shared limits and cache.

## What happens to a request

1. **Admit.** Assign a request ID, apply rate limits, and check the client key and its scope.
2. **Understand.** Validate coordinates or a place name. UWA never guesses a location.
3. **Route.** List the sources for this kind of data, then remove any that policy, coverage, or deployment use rules out. Order the rest by fixed priority and measured health.
4. **Fetch.** Call the first source within a time limit. A request makes at most four upstream calls for each kind of data and keeps one back for each source still waiting. Budgets are checked before every call.
5. **Check and convert.** Turn the reply into the canonical format. A reply with missing or impossible values counts as a failure, even with HTTP 200.
6. **Fall back.** On failure, try the next source. After repeated failures, a circuit breaker skips a source for a short time and then tests it again.
7. **Answer.** Return versioned JSON with the source, attribution, and fallback and cache status, or one clear error.

`/v1/datasets` runs these steps separately for each requested kind of data, so one failure does not lose the rest. Routing is [rule-based only](adr/ADR-0011-rule-based-only-geographic-routing.md): no model or LLM is involved.

## Where things live

```text
cmd/gateway/              Start-up, settings checks, provider registration, demo
cmd/uapctl/               Client key and diagnostics tool
providers/                One adapter for each upstream source
schemas/                  Public response formats, by version
internal/
  routing/                HTTP routes and /v1/datasets
  routing/decision/       Provider filtering and ordering
  capability/             One handler for each kind of data
  reliability/            Fallback, retries, circuit breakers
  normalization/          Upstream reply to canonical format
  providerpolicy/         Product, coverage, and usage rules
  quota/                  Upstream budgets
  cache/                  Memory and Redis cache
  auth/, authorization/   Client keys and scopes
  http/                   Middleware and the hardened upstream client
  observability/          Logs, metrics, traces
```

Design decisions are recorded in [`adr/`](adr/). To add a source, see [CONTRIBUTING.md](CONTRIBUTING.md#add-a-provider).
