package provider

import (
	"context"
	"os"

	"github.com/hashicorp/go-plugin"
)

// HandshakeConfig must match what OpenTofu expects for tfplugin6.
// The magic cookie value is fixed by the protocol.
var HandshakeConfig = plugin.HandshakeConfig{
	ProtocolVersion:  6,
	MagicCookieKey:   "TF_PLUGIN_MAGIC_COOKIE",
	MagicCookieValue: "d602bf8f0bc0c0b3b9c0c0b3b9d602bf8f0bc0c0b3b9c0c0b3b9", // TODO: confirm against current opentofu source
}

// Serve is the provider entrypoint. main.go calls this.
func Serve() {
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: HandshakeConfig,
		// TODO: register tfplugin6.ProviderServer GRPC service via VersionedPlugins.
		// Requires bin/gen-proto to have been run first to produce tfplugin6/*.pb.go.
		// Then construct &Provider{} and wire it as a GRPCPlugin.
		Plugins: map[string]plugin.Plugin{},
		GRPCServer: plugin.DefaultGRPCServer,
	})
}

// Provider holds runtime state shared across resource ops.
// Populated in ConfigureProvider, read by resources during CRUD.
type Provider struct {
	client *DiscordClient
}

// New returns an unconfigured Provider. Configuration happens via
// ConfigureProvider once OpenTofu hands us the user's `provider` block.
func New() *Provider {
	return &Provider{}
}

// Configure builds the Discord client from the provider config block.
// Called from the generated ConfigureProvider RPC method.
func (p *Provider) Configure(ctx context.Context, token string) error {
	if token == "" {
		token = os.Getenv("DISCORD_TOKEN")
	}
	p.client = NewDiscordClient(token)
	return nil
}

// --- tfplugin6.ProviderServer methods go below once stubs exist ---
//
// Method surface (implement each one):
//   GetMetadata, GetProviderSchema
//   ValidateProviderConfig, ConfigureProvider
//   ValidateResourceConfig, UpgradeResourceState, ReadResource,
//     PlanResourceChange, ApplyResourceChange, ImportResourceState,
//     MoveResourceState
//   ValidateDataResourceConfig, ReadDataSource
//   GetFunctions, CallFunction
//   StopProvider
//
// Each method receives/returns msgpack-encoded cty values inside
// tfplugin6.DynamicValue. You'll need github.com/zclconf/go-cty +
// its msgpack subpackage to encode/decode — add when you get there.
