---
name: layout
description: Extend this layout-scaffolded project with the layout CLI. Use when adding modules, shared libraries, SDKs, domain/application/contract artifacts, HTTP or MCP handlers, runtime event handlers, or workers in this repository.
---

# Using layout in __PROJECT_NAME__

This repository was scaffolded by `layout`. App folder: `server/apps/__APP__/`.
Environment prefix: `__ENV_PREFIX__`.

Prefer the `layout` CLI over hand-writing boilerplate. It detects this project
from `--dest` (default `.`), fills module paths/app metadata automatically, and
patches wiring files for you. Generated artifacts are minimal skeletons: fill in
the bodies and run the Go build/test loop afterward.

If `layout version` fails, install it with:

```bash
go install github.com/neghi14/layout@latest
```

## Follow-up commands

```bash
layout list [libs|sdks|artifacts|commands]  # discover available values
layout doctor --dest .                      # check structure, wiring, stray tokens
layout add module [--dest DIR] <context/module>
layout add lib [--dest DIR] <name>
layout add sdk [--dest DIR] <go|ts|go,ts>
```

- `add module` creates `server/apps/__APP__/modules/<context>/<module>/` with
  `module.go`, `config/`, `contracts/`, `internal/...`, migration/query folders,
  wires `config.go` and `bootstrap.go`, updates `docs/CONTEXT_MAP.MD` and the
  `mise.toml` migrate task, then runs `go build`/`go test` unless
  `--skip-verify`. Module names must be unique across contexts.
- `add lib` copies a library from `layout list libs` into `server/libs/<name>`
  and adds it to `server/go.work`. Libs are shared infrastructure only.
- `add sdk` adds `sdk/go` and/or `sdk/ts` plus matching mise tasks.
- Do not run `layout init` on an existing project; use the add commands.

## Module artifacts

All require `--module <context/module>` and `--dest DIR` (default `.`).

### Domain

```bash
layout module add domain --module billing/invoice \
  [--aggregate Name] [--entity Name] [--vo Name] [--error Name] \
  [--kind invalid|unauthorized|forbidden|not_found|conflict|rate_limited|payload_too_large]
```

- `--aggregate Invoice` writes four files in `internal/domain/`:
  `aggregate_invoice.go` (`Invoice`), `entity_invoice.go` (`InvoiceEntity`),
  `error_invoice.go` (`ErrInvoice`) and `event_invoice.go` (`InvoiceEvent`).
- `--entity InvoiceLine` writes `InvoiceLineEntity` in
  `entity_invoice_line.go`; fails if the entity file already exists.
- `--vo Money` writes `vo_money.go` (`Money`).
- `--error InvoiceNotFound` writes `error_invoice_not_found.go`
  (`ErrInvoiceNotFound`); `--kind` sets `kernel.DomainError.Kind` (default
  `invalid`). Existing error/event/aggregate/VO files are skipped, but a request
  that conflicts with an existing Go declaration fails before writing.
- Domain files are prefixed `aggregate_*`, `entity_*`, `vo_*`, `error_*`,
  `event_*`.

### Application and contracts

```bash
layout module add usecase --module billing/invoice --name IssueInvoice
layout module add port --module billing/invoice --name InvoiceRepository
layout module add port --acl --module billing/invoice [--name PaymentGateway]
layout module add dto --module billing/invoice --name InvoiceSummary
layout module add contract-service --module billing/invoice --name InvoiceService
layout module add contract-dto --module billing/invoice --name InvoiceDTO
layout module add contract-event --module billing/invoice --name InvoiceIssued
```

- `usecase` → `internal/application/usecase/<snake>.go` with
  `<Name>Input`, `<Name>Output`, `New<Name>()`, `Execute`.
- `port` → `internal/application/ports/<snake>.go`; with `--acl` it writes
  `ports/acl.go` (interface named by `--name`, or only `package ports` if
  omitted) and fails if `acl.go` already exists.
- `dto` → `internal/application/dto/<snake>.go`.
- `contract-service` → `contracts/service/<snake>.go`.
- `contract-dto` → `contracts/dto/<snake>.go`.
- `contract-event` → `contracts/events/<snake>.go` implementing `Name()` and
  `Payload()` (an integration event).

### Transports and runtime

```bash
layout module add http --module billing/invoice --name IssueInvoice \
  [--transport console|api] [--method POST] --path /invoices/issue
layout module add mcp --module billing/invoice --name IssueInvoice
layout module add event --module billing/invoice --name InvoiceIssued
layout module add worker --module billing/invoice --name ReconcileInvoices --interval 1m
```

- `http` writes `cmd/<transport>/handlers/<snake>.go` and registers the route in
  that transport's `router.go`. `--transport api` requires `cmd/api` (scaffolded
  with `--api`). `POST`/`PUT`/`PATCH` handlers parse a JSON body.
- `mcp` writes `cmd/mcp/handlers/<snake>.go` and registers a typed tool on the
  MCP server. Requires `cmd/mcp` (scaffolded with `--mcp`).
- `event` subscribes to a contract integration event. Create the contract event
  first (`contract-event`); it writes `cmd/runtime/events/<snake>.go` and adds
  the subscription to `cmd/runtime/wire.go`.
- `worker` writes `cmd/runtime/worker/<snake>.go` implementing `worker.Work`
  and registers it in `cmd/runtime/wire.go` with the given `--interval`.
- Existing handler/worker files fail instead of being overwritten. Transport
  generators require the corresponding `cmd/*` entrypoint to exist.

## Architecture rules

- `server/apps/__APP__/` is the single application Go module. Modules under
  `modules/<context>/<module>/` are packages, never separate `go.mod` files or
  `server/go.work` entries. `server/go.work` lists only `./apps/__APP__` and
  `./libs/*`.
- Keep module layering: `contracts/` is the exported facade (service, DTO,
  integration events); `internal/domain` holds business rules;
  `internal/application/{dto,ports,usecase}` orchestrates; `internal/adapter`
  implements ports. Transports live in `cmd/*` and consume only
  `bootstrap.Capabilities` + module contracts.
- Never import another module's `internal/` and never query another module's
  tables. Cross-module calls go through contracts/integration events; domain
  events stay inside their module.
- Env vars use the `__ENV_PREFIX__` prefix; module config uses
  `__ENV_PREFIX__<MODULE>_*`. Process config lives in
  `server/apps/__APP__/config/config.go` and embeds module configs.
- Migrations: `server/resources/migrations/<context>/` (goose, one version table
  per context). Queries: `server/resources/queries/<context>/<module>/` (sqlc).
  Do not add queried code outside a module's adapter when a port/usecase should
  own it.
- Optional surfaces are opt-in: only use `cmd/api`, `cmd/mcp`, `sdk/*` when they
  exist in the project.

## Verify changes

```bash
cd server/apps/__APP__ && go build ./... && go test ./...
```

Also run `layout doctor --dest .` after structural changes and
`mise run specgen` when routes/operations change. Keep docs (`CONTEXT_MAP.MD`,
`docs/`) in sync; `layout add module` updates `CONTEXT_MAP.MD` automatically.
