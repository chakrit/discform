# discform

Private OpenTofu provider for Discord, written from scratch.
No third-party Discord lib, no terraform-plugin-framework/SDK.

## Layout

    discform/
    ├── main.tf, terraform.tf       OpenTofu code that uses the provider
    ├── .tofurc.example             dev_overrides snippet
    ├── main.go                     thin entrypoint -> provider.Serve()
    ├── provider/                   all provider Go code
    ├── tfplugin6/                  generated protobuf stubs (committed)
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

3. Set bot token:

       export DISCORD_TOKEN="..."

4. Run:

       tofu plan

   No `tofu init` needed — dev_overrides skips it.

## Implementation status

Skeleton only. The tfplugin6 ProviderServer methods are not yet
implemented — see TODOs in `provider/provider.go`. You'll need:

- Generated `tfplugin6/*.pb.go` (run `bin/gen-proto`).
- `github.com/zclconf/go-cty` + its `cty/msgpack` package for encoding
  resource state into `tfplugin6.DynamicValue`. Add to go.mod when
  implementing the RPC methods.

What works today:
- `provider/discord.go` — full stdlib-only Discord REST client (channels CRUD).
- `provider/resource_channel.go` — high-level resource ops calling the client.
- `bin/terraform-provider-discform` — provider shim.

## Dev loop

The shim runs `go run .` on every invocation, which recompiles each time.
For tight iteration:

    go build -o bin/terraform-provider-discform .

That replaces the shim with a real binary. Restore via `git checkout` when
going back to edit-test mode.

## Adding resources

1. Add Go struct + CRUD methods in `provider/resource_<name>.go`
   (call `p.client.*` for HTTP).
2. Extend `provider/discord.go` with new endpoints if needed.
3. Add schema in `provider/schema.go`.
4. Register in `GetProviderSchema` and dispatch in
   `ApplyResourceChange` / `ReadResource` / etc. in `provider/provider.go`.
