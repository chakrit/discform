# discform

Private OpenTofu provider for Discord, written from scratch.
No third-party Discord lib, no terraform-plugin-framework/SDK.

## Layout

    discform/
    ├── main.tf, terraform.tf       OpenTofu code that uses the provider
    ├── .tofurc.example             dev_overrides snippet
    ├── main.go                     thin entrypoint -> provider.Serve()
    ├── provider/                   all provider Go code
    │   ├── provider.go               Provider struct, registry, Serve()
    │   ├── server.go                 tfplugin6.ProviderServer dispatcher
    │   ├── resource.go               Resource interface
    │   ├── codec.go                  cty.Value ↔ DynamicValue (msgpack)
    │   ├── schema.go                 internal Schema + per-resource defs
    │   ├── discord.go                stdlib-only Discord REST client
    │   ├── positions.go              bulk-PATCH reconciliation per ADR
    │   └── <type>.go                 one file per resource type
    ├── tfplugin6/                  generated protobuf stubs (committed)
    ├── docs/                       durable artifacts (spec / decisions / notes)
    └── bin/
        ├── terraform-provider-discform   shim: exec go run .
        └── gen-proto                     regen tfplugin6/*.pb.go

## First-time setup

0. Install codegen toolchain (one-time):

       brew install protobuf
       go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
       go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

   Make sure `$(go env GOPATH)/bin` is on `PATH`.

1. Generate protocol stubs:

       chmod +x bin/gen-proto bin/terraform-provider-discform
       ./bin/gen-proto

2. Wire dev_overrides:

       cp .tofurc.example ~/.tofurc
       # edit ~/.tofurc, replace ABSOLUTE_PATH_TO_REPO with `pwd`

3. Set bot credentials:

       export DISCORD_TOKEN="..."
       export DISCORD_GUILD_ID="..."

4. Run:

       tofu plan

   No `tofu init` needed — dev_overrides skips it.

## Resources

| Resource                     | Purpose                                     |
| ---------------------------- | ------------------------------------------- |
| `discord_role`               | Guild role + position                       |
| `discord_category`           | Channel category (Discord channel type=4)   |
| `discord_text_channel`       | Text channel (type=0), nestable in category |
| `discord_voice_channel`      | Voice channel (type=2), nestable            |
| `discord_channel_overwrite`  | Per-channel role/member permission entry    |
| `discord_webhook`            | Channel webhook (URL is sensitive)          |
| `discord_role_assignment`    | Assign one role to one user                 |

Position handling for roles and channels uses Discord's atomic bulk-PATCH
endpoint per `docs/decisions/2026-05-10-position-reordering.md` — every apply
of a position-bearing resource issues one bulk reconciliation per scope.

## Dev loop

The shim runs `go run .` on every invocation, which recompiles each time.
For tight iteration:

    go build -o bin/terraform-provider-discform .

That replaces the shim with a real binary. Restore via `git checkout` when
going back to edit-test mode.

## Adding a new resource

1. Append the schema definition to `provider/schema.go` as `<X>Schema`.
2. Add any missing REST methods to `provider/discord.go`.
3. Create `provider/<x>.go` with a struct implementing the `Resource`
   interface from `provider/resource.go` (and the unexported
   `internalSchema()` method so `PlanResourceChange` sees ForceNew metadata).
   Optionally implement `ImportableResource` for `tofu import` support.
4. Register the constructor in `provider.allResources(p)` in
   `provider/provider.go`. The dispatcher (`server.go`) handles the rest.
