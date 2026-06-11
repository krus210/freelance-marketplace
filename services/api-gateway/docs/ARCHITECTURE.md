<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# api-gateway — Architecture

**Domain:** gateway
**Team:** platform
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace/tree/master/services/api-gateway
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- serve as the single HTTP and gRPC entry point for all external clients
- route task-management requests to task-service via gRPC
- expose REST API at /api/v1/tasks for create, get, and list operations
- expose GatewayService gRPC API mirroring the same operations
- hold no domain state — delegate all persistence to downstream services
- route offer-decline requests to task-service

## Invariants
- no PII or business state is stored in this service
- every request is forwarded to task-service; no local mutations
- all endpoints are stateless and horizontally scalable

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GatewayService/CreateTask | gRPC | no | not-measured |
| GatewayService/GetTask | gRPC | no | not-measured |
| GatewayService/ListTasks | gRPC | no | not-measured |
| GET /api/v1/tasks (ListTasks) | HTTP | no | not-measured |
| GET /api/v1/tasks/{task_id} (GetTask) | HTTP | no | not-measured |
| POST /api/v1/tasks (CreateTask) | HTTP | no | not-measured |
| POST /api/v1/tasks/{task_id}/decline-offer (DeclineOffer) | HTTP | no | not-measured |

## Dependencies
### Sync downstream
- **task-service** — timeout 5s, retries 0, fallback `none`

### Async downstream
_None._

### Storage
_None._

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** api-gateway
- **Write path:** direct
- **Read path:** eventual

## Concurrency
_No aggregates declared._

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
