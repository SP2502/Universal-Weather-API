# ADR-0003: Canonical Response Envelope & Error Format

## Context
Downstream providers use diverse, inconsistent error formats, status codes, and payload envelopes.

## Decision
Enforce a uniform public envelope:

- Success: `{"data": {...}, "meta": {"request_id": "...", "timestamp": "...", "provider": "...", "cached": false, "fallback": false}}`
- Error: `{"error": {"code": "...", "message": "...", "status": 500, "request_id": "...", "retryable": false}}`
