# layout

Scaffold a new Go project with the standard repository arrangement.

## Install

```bash
go install github.com/neghi14/layout@latest
```

Or download a release binary:

```bash
curl -fsSL https://raw.githubusercontent.com/neghi14/layout/main/install.sh | sh
```

The installer puts `layout` in `~/.local/bin`. Use `LAYOUT_VERSION` to pin a
release tag or `LAYOUT_BIN_DIR` to choose another directory.

Run without installing:

```bash
go run github.com/neghi14/layout@latest init --module-path github.com/org/repo --dest ../repo
```

## Usage

```bash
layout init --module-path <path> [options]
```

| Option | Description |
| --- | --- |
| `--dest DIR` | Target directory, created if missing. Default: `.` |
| `--name NAME` | Project display name. Default: basename of `--dest` |
| `--module-path PATH` | Go module path, e.g. `github.com/org/repo`. Required |
| `--app NAME` | App folder under `server/apps/`. Default: project slug. Env variables use its uppercase name as prefix (`tucked` → `TUCKED_*`) |
| `--modules LIST` | Comma-separated `context/module` pairs. Default: `core/core` |
| `--api` | Add `cmd/api` (public API entrypoint) |
| `--mcp` | Add `cmd/mcp` and `server/libs/mcpx` (MCP server over Streamable HTTP at `/mcp`) |
| `--seedadmin` | Add `cmd/seedadmin` |
| `--sdk LIST` | Add SDK skeletons: `go`, `ts`, or `go,ts`. Default: `none` |
| `--skip-verify` | Skip the Go build and test check |
| `-h, --help` | Show help |

### Example

```bash
layout init \
  --dest ../tucked \
  --name "Tucked" \
  --module-path github.com/neghi14/tucked \
  --modules platform/user,catalog/plans \
  --sdk go,ts
```

### Working with an existing project

All follow-up commands detect the project from `--dest` (default `.`) and read
the app name and module path from the project. New files are never overwritten;
wiring commands merge into existing `config.go`, `bootstrap.go`, `go.work`,
`mise.toml` and `CONTEXT_MAP.MD` files.

```bash
layout add module <context/module>          # create module and wire config/bootstrap
layout add lib <name>                       # copy a shared lib and update go.work
layout add sdk <go|ts|go,ts>                # add SDK skeletons and mise tasks
layout doctor                               # check project structure and wiring
layout list [libs|sdks|artifacts|commands]  # list what layout can generate
```

Generate module artifacts inside an existing module:

```bash
layout module add domain --module <context/module> \
  [--aggregate Name] [--entity Name] [--vo Name] [--error Name] \
  [--kind invalid|unauthorized|forbidden|not_found|conflict|rate_limited|payload_too_large]
layout module add usecase --module <context/module> --name Name
layout module add port --module <context/module> --name Name
layout module add port --acl --module <context/module> [--name Name]
layout module add dto --module <context/module> --name Name
layout module add contract-service --module <context/module> --name Name
layout module add contract-dto --module <context/module> --name Name
layout module add contract-event --module <context/module> --name Name
layout module add http --module <context/module> --name Name \
  [--transport console|api] [--method POST] --path /path
layout module add mcp --module <context/module> --name Name
layout module add event --module <context/module> --name EventName
layout module add worker --module <context/module> --name Name [--interval 1m]
```

`layout add ...` accepts `--dest DIR` (default `.`) and `--skip-verify` to skip
the `go build`/`go test` check. `layout module add ...` accepts `--dest DIR`
and `--module <context/module>`.

`--aggregate Invoice` generates `Invoice`, `InvoiceEntity`, `ErrInvoice` and
`InvoiceEvent` in `aggregate_invoice.go`, `entity_invoice.go`,
`error_invoice.go` and `event_invoice.go`. `--entity InvoiceLine` creates
`InvoiceLineEntity` in `entity_invoice_line.go` and fails if that file already
exists. Value objects use `vo_<name>.go`; existing errors, events and other
domain files are skipped, while requests that would collide with an existing
Go declaration fail before anything is written. `--kind` sets the
`kernel.DomainError` kind used by generated errors (default `invalid`).
`--acl` on `port` writes `internal/application/ports/acl.go` (and fails if it
already exists); with `--name Foo` it declares `type Foo interface{}`, without
`--name` it contains only the package declaration.

`module add http` writes `cmd/<transport>/handlers/<name>.go` and registers the
route in that transport's `router.go`. `module add mcp` writes
`cmd/mcp/handlers/<name>.go` and registers the tool on the MCP server. The `api`
transport requires `--api` at init; MCP requires `--mcp`.

`module add event` writes `cmd/runtime/events/<name>.go` for an existing contract
event (create it with `contract-event` first) and registers its subscription in
`cmd/runtime/wire.go`. `module add worker` writes
`cmd/runtime/worker/<name>.go` and registers it in `cmd/runtime/wire.go`; the
runtime runs workers on their interval and subscribes event handlers on startup.

### After scaffolding

```bash
cd ../tucked
cp .env.example .env
mise install
mise run migrate   # after adding goose migrations
mise run dev
```

## What gets created

- `server/apps/<app>/cmd/`: `console`, `runtime`, `specgen`; plus `api`, `mcp`,
  and `seedadmin` when requested
- `server/apps/<app>/modules/<context>/<module>/`: module skeletons with
  `module.go`, `config/`, `contracts/`, and `internal/`
- `server/libs/`: shared infrastructure modules (`database`, `httpx`,
  `mcpx` with `--mcp`, `session`, `shared`, `utils`)
- `server/resources/`: migration and query folders per context/module
- `resources/openapi/`: generated OpenAPI schemas
- `docs/`: project document stubs
- `web/`, `mobile/`: placeholders
- `sdk/`: Go and/or TypeScript SDK skeletons when requested

Existing files are never overwritten; they are skipped and reported. After
scaffolding, each Go module is built and tested automatically.
