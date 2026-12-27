# layout

Scaffold the standard project arrangement: a Go multi-module server with one
application module and bounded-context modules under
`server/apps/<app>/modules/<context>/<module>/`, shared infrastructure libs,
docs stubs, and optional SDK skeletons.

## Install

```bash
go install github.com/neghi14/layout@latest
```

Or download a release binary:

```bash
curl -fsSL https://raw.githubusercontent.com/neghi14/layout/main/install.sh | sh
```

The installer downloads the latest GitHub Release archive, verifies its
checksum, and installs `layout` into `~/.local/bin`. Set `LAYOUT_VERSION` to a
release tag to pin a version, or `LAYOUT_BIN_DIR` to change the destination.

Run without installing:

```bash
go run github.com/neghi14/layout@latest init --module-path github.com/org/repo --dest ../repo
```

## Usage

```bash
layout init --dest <dir> --name "<Project Name>" \
  --module-path github.com/org/repo \
  --modules platform/user,catalog/plans \
  [--app <app>] [--api] [--seedadmin] [--sdk none|go|ts|go,ts] [--skip-verify]
```

- `--modules` takes comma-separated `context/module` pairs (default `core/core`).
- `--api` adds `cmd/api`; `--seedadmin` adds `cmd/seedadmin`. Both are opt-in.
- `--sdk` adds `sdk/go` and/or `sdk/ts` skeletons (default `none`).
- Environment variables use the uppercase app prefix: app `tucked` → `TUCKED_*`.
- Existing files are never overwritten; they are reported as skipped.
- After scaffolding, each Go module (the app, every lib, and `sdk/go` when
  present) is built and tested with `go build ./... && go test ./...`.

## What it creates

```
<project>/
├── mise.toml · .env.example · .gitignore · README.md
├── docs/                     # PRODUCT_SPEC · TECHNICAL_DOC · CONTEXT_MAP · DESIGN_SYSTEM
├── resources/{openapi,infra}/
├── server/
│   ├── go.work               # ./apps/<app> + ./libs/*
│   ├── sqlc.yaml · go.work.sum
│   ├── libs/{database,httpx,session,shared,utils}/   # each its own Go module
│   ├── resources/{migrations/<context>,queries/<context>/<module>}/
│   └── apps/<app>/
│       ├── config/ · internal/bootstrap/ · doc.go · go.mod
│       ├── cmd/{console,runtime,specgen}/          # [api] [seedadmin] opt-in
│       └── modules/<context>/<module>/
│           ├── module.go · config/
│           ├── contracts/{service,dto,events}/
│           └── internal/{domain,application/{dto,ports,usecase},adapter}/
├── web/ · mobile/
└── sdk/                      # optional (go and/or ts)
```

No MCP command or library is scaffolded.

## Skills

The `project-init` and `migrate-app` skills under `~/.agents/skills/` call this
CLI; `bootstrapper` fills the generated `docs/` stubs after scaffolding.

## Development

```bash
go test ./...
go run . init --dest /tmp/sample --module-path github.com/org/sample --skip-verify
```

Template files use the `.tmpl` suffix so the Go tool does not treat embedded
templates as packages of this module and so nested module sources (`go.mod`)
are included by `//go:embed`. `scaffold.Run` strips `.tmpl` when copying.
