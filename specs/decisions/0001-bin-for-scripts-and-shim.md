# 0001 — `bin/` holds both the provider shim and dev scripts

Date: 2026-05-02
Status: Accepted

## Context

The repo needs two executables:

- `terraform-provider-discform` — the shim OpenTofu loads via `dev_overrides`.
  It execs `go run .` so edits to `provider/` take effect immediately.
- `gen-proto` — wraps `protoc` to regenerate `tfplugin6/*.pb.go` from the
  upstream OpenTofu `.proto`. Run rarely (only on protocol version bumps).

Question was where to put them. Options considered:

| Option              | Notes                                                       |
| ------------------- | ----------------------------------------------------------- |
| `scripts/`          | Conventional for dev scripts. But the shim isn't a "script" |
|                     | semantically — it's the provider binary OpenTofu loads.     |
| `bin/` for shim,    | Splits two executables across two dirs for no real reason.  |
| `scripts/` for rest |                                                             |
| `bin/` for both     | Both are executables; `bin/` is the universal Unix          |
|                     | convention for executables regardless of language.          |

## Decision

Use `bin/` for both. No `scripts/` directory until there's a non-executable
helper that doesn't fit.

## Consequences

- `dev_overrides` in `~/.tofurc` points at `<repo>/bin` — same dir as
  `gen-proto`. OpenTofu only loads files matching `terraform-provider-*`,
  so the extra `gen-proto` file is ignored.
- If a future helper isn't an executable (e.g. a config template, a SQL
  seed), revisit — likely add `scripts/` then.
