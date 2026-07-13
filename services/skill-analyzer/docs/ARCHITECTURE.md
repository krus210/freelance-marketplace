<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# skill-analyzer — Architecture

**Domain:** skill-analysis
**Team:** platform
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace/tree/master/services/skill-analyzer
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- analyze freelance task description text and extract required skills
- detect experience level (senior/middle) from text keywords
- classify task category (backend/frontend/devops) from skill keywords
- detect urgency, city, and gender preference signals from text

## Invariants
- all analysis is stateless — no writes, no side effects
- output depends only on the input text — same text always yields the same result
- no PII is stored or logged

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| AnalyzeText | gRPC | no | not-measured |

## Dependencies
### Sync downstream
_None._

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
- **Bounded aggregate:** skill-analyzer
- **Write path:** direct
- **Read path:** eventual

## Concurrency
_No aggregates declared._

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
