# PRODIGY9 Coding School

This project's AI coding environment is managed by [ACE](https://github.com/prod9/ace).
Run `ace` to start a coding session. Run `ace setup` if not yet configured.

Skills and conventions are provided by the **PRODIGY9 Coding School** school and are symlinked into
`.claude/skills/`. Skill edits go through symlinks into the school clone — propose
changes back to the school repo when ready. Run `ace config` or `ace paths` to debug
configuration issues.

## Project philosophy

**Do the simple thing where possible.** When simple isn't achievable, step back and
look at the problem from a higher level — usually means the abstraction or the scope
is wrong, not that the implementation needs to be more complex. Applies to code, to
specs, to deps, to tooling. See `docs/spec/plan.md` for how this shapes resource design.

## Project notes

- **What it is**: `discform` — private OpenTofu/Terraform provider for Discord, written
  from scratch in Go. No third-party Discord lib, no terraform-plugin-framework/SDK.
  Speaks the tfplugin6 gRPC protocol directly.
- **Stack**: Go 1.22, `hashicorp/go-plugin`, `grpc`, `protobuf`. Will need
  `zclconf/go-cty` (incl. `cty/msgpack`) for `tfplugin6.DynamicValue` encoding when
  implementing RPC methods.
- **Layout**:
  - `main.go` — thin entrypoint → `provider.Serve()`.
  - `provider/` — all provider Go code (`provider.go`, `discord.go` REST client,
    `resource_channel.go`, `schema.go`).
  - `tfplugin6/` — generated protobuf stubs (committed).
  - `bin/gen-proto`, `bin/terraform-provider-discform` — shell scripts.
  - `main.tf`, `terraform.tf`, `.tofurc.example` — HCL for dev_overrides loop.
  - `docs/{spec,decisions,notes}/` — durable artifacts, sorted by permanence
    (current intent / point-in-time / impermanent). See `docs/README.md`.
- **Status**: skeleton. tfplugin6 ProviderServer methods are TODO. REST client and
  high-level channel resource ops exist; gRPC dispatch is the gap.
- **Adding resources**: see README — struct + CRUD in `provider/resource_<name>.go`,
  endpoints in `discord.go`, schema in `schema.go`, register in
  `GetProviderSchema` and dispatch in `ApplyResourceChange`/`ReadResource`/etc.
- **Dev loop**: shim runs `go run .` per invocation; `go build -o
  bin/terraform-provider-discform .` for tight iteration. `git checkout` to restore
  shim.

## Load these skills

- `general-coding` — always.
- `go-coding` — Go is the implementation language.
- `shell` — `bin/` scripts (gen-proto, provider shim).
- `markdown-writing` — README and docs/ prose.
- `ace-docs` — docs/{spec,decisions,notes} layout already in use.
- `ace`, `ace-save`, `ace-audit`, `ace-realign` — workflow.
- `rtk` — shell-command wrapper per user global rules.
