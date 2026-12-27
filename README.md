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
