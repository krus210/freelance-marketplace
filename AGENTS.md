# AGENTS.md

Guidance for AI coding agents (Claude Code, Codex, opencode) working in this
repository. Per-service guidance lives in `services/<name>/AGENTS.md` — read the
one for every service a change touches.

## Repository

Go monorepo `github.com/sskorolev/freelance-marketplace` (Go 1.25) with 12
microservices. A single `go.mod` lives at the repo root; **run every `go`
command from the repo root**, never from a service directory.

```
proto/            Protobuf sources, one directory per service (buf)
gen/              Generated Go code from proto — never edit by hand
services/<name>/  the 12 microservices
deploy/           docker/, k8s/, network-policies/
openspec/         OpenSpec specs and change proposals
```

Services and default gRPC ports: `api-gateway` 50051 (plus HTTP 8080),
`task-service` 50052, `matching-service` 50053, `worker-facade` 50054,
`worker-profile` 50055, `portfolio-service` 50056, `verification-service` 50057,
`review-service` 50058, `skill-analyzer` 50059, `geo-service` 50060,
`config-service` 50061, `notification-service` 50062.

Every service follows the same Clean Architecture / DDD layering: `domain/`,
`usecase/`, `gateway/`, `handler/`, `repository/`, `infra/`. Outer layers depend
on inner layers through interfaces declared in the inner layer; concrete types
are wired in `main.go`.

Services talk over gRPC (sync, generated clients in `gen/`) and NATS (async
domain events; `nats-server` must run on `:4222` for `make run-local`).

### Commands (from the repo root)

```bash
make proto        # regenerate gen/ from proto/ via buf
make build        # build all 12 services into bin/
make test         # go test ./...
make run-local    # start all services (needs nats-server on :4222)
make stop         # kill all running service processes

go build -o bin/<svc> ./services/<svc>
go test ./services/<svc>/...
go test ./services/<svc>/... -run TestName
```

After editing `proto/`, run `make proto` and commit `proto/` and `gen/` together.

## OpenSpec workflow

This repository uses [OpenSpec](https://github.com/Fission-AI/OpenSpec) for
spec-driven development. Plans and specs live under `openspec/`; project context
and per-artifact rules live in `openspec/config.yaml` (schema: `spec-driven`).

**Do not write feature code before a change has its OpenSpec artifacts.**

### CLI

The `openspec` CLI is required. If `openspec --version` fails:

```bash
npm install -g @fission-ai/openspec@latest
```

### Change lifecycle

A change lives in `openspec/changes/<change-name>/` and produces four artifacts
in dependency order:

| Artifact | File | Content |
|---|---|---|
| `proposal` | `proposal.md` | why, what changes, which capabilities |
| `specs` | `specs/<capability>/spec.md` | requirement deltas (`## ADDED/MODIFIED/REMOVED Requirements`) |
| `design` | `design.md` | how — technical decisions (conditional; skip for trivial changes) |
| `tasks` | `tasks.md` | ordered implementation checklist |

Archived changes move to `openspec/changes/archive/`; accepted specs land in
`openspec/specs/<capability>/spec.md`.

### Agent entry points

The six workflow skills are committed under `.claude/skills/`, `.codex/skills/`,
`.opencode/skills/` and the vendor-neutral `.agents/skills/`; the slash commands
live in `.claude/commands/opsx/` and `.opencode/commands/`. Codex has no command
files by design — it drives the workflow through skills.

Same six steps, three front ends. Skills also trigger from plain language.

| Step | Claude Code | Codex | opencode |
|---|---|---|---|
| Explore an idea | `/opsx:explore` | `$openspec-explore` | `/opsx-explore` |
| Create change + all artifacts | `/opsx:propose` | `$openspec-propose` | `/opsx-propose` |
| Revise the plan | `/opsx:update` | `$openspec-update-change` | `/opsx-update` |
| Implement the tasks | `/opsx:apply` | `$openspec-apply-change` | `/opsx-apply` |
| Fold deltas into main specs | `/opsx:sync` | `$openspec-sync-specs` | `/opsx-sync` |
| Archive the finished change | `/opsx:archive` | `$openspec-archive-change` | `/opsx-archive` |

### Useful CLI calls

```bash
openspec list                              # active changes
openspec list --specs                      # accepted specs
openspec status --change <name>            # artifact progress for one change
openspec status --change <name> --json     # machine-readable, drives the skills
openspec instructions <artifact> --change <name> --json
openspec show <name>                       # render a change or spec
openspec validate --all --strict           # validate every change and spec
openspec validate --all --strict --json    # same, machine-readable (exit 1 on error)
openspec doctor                            # check the OpenSpec root is healthy
openspec archive <name> -y                 # archive and update main specs (non-interactive)
openspec update                            # refresh generated skills/commands
```

Run `openspec validate --all --strict` before handing a change off. `openspec
archive` stops and exits 1 without a TTY, so always pass `-y` from an agent.

This repo uses the default `core` workflow profile (explore, propose, apply,
update, sync, archive). The extra workflows — `verify`, `new`, `continue`, `ff`,
`bulk-archive`, `onboard` — are opt-in through `openspec config profile`
(interactive) followed by `openspec update`.
