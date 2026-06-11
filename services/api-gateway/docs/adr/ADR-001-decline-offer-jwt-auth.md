# ADR-001: JWT Auth for DeclineOffer Endpoint

**Status:** Planned (implementation deferred to Tasks 19-20)

## Context

The `/api/v1/decline-offer` HTTP endpoint accepts a `worker_id` in the request body. In the current implementation the caller supplies `worker_id` explicitly. This creates a trust gap: any authenticated client could forge another worker's ID and decline their task offer.

The intended architecture is for the api-gateway to extract `worker_id` from a signed JWT Bearer token present in the `Authorization` header, then inject it into the downstream `DeclineOffer` request — removing the caller's ability to spoof it.

## Decision

JWT extraction is tracked separately (Tasks 19-20) because:

1. The JWT issuer and key-management service are not yet implemented.
2. The business logic for decline-offer is independent of auth and should be testable without it.
3. Shipping the endpoint without auth is acceptable in the current dev-only environment.

When JWT auth is added, `handler/http.go:HandleDeclineOffer` will:
- Parse the `Authorization: Bearer <token>` header.
- Verify the token signature against the platform key.
- Extract `sub` (or `worker_id` claim) and override `body.WorkerID`.
- Return HTTP 401 if the token is absent or invalid.

## Consequences

- Until Tasks 19-20 land, the endpoint trusts the caller-supplied `worker_id`. This is acceptable for internal dev/staging traffic only.
- No code change to the downstream task-service is required when JWT auth is added — only the gateway handler changes.
