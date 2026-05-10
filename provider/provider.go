package provider

import (
	"context"
	"os"
	"sync"

	"github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"

	"github.com/chakrit/discform/tfplugin6"
)

// Handshake is the go-plugin handshake config for the OpenTofu plugin
// protocol. The magic cookie value is fixed by the protocol — sourced from
// opentofu/internal/plugin6/serve.go. ProtocolVersion stays at 4 because
// VersionedPlugins[6] below carries the actual protocol-6 server.
var Handshake = plugin.HandshakeConfig{
	ProtocolVersion:  4,
	MagicCookieKey:   "TF_PLUGIN_MAGIC_COOKIE",
	MagicCookieValue: "d602bf8f470bc67ca7faa0386276bbdd4330efaf76d1a219cb4d6991ca9872b2",
}

// grpcProviderPlugin adapts our Provider to go-plugin's GRPCPlugin shape.
type grpcProviderPlugin struct {
	plugin.Plugin
	impl tfplugin6.ProviderServer
}

func (p *grpcProviderPlugin) GRPCServer(_ *plugin.GRPCBroker, s *grpc.Server) error {
	tfplugin6.RegisterProviderServer(s, p.impl)
	return nil
}

func (p *grpcProviderPlugin) GRPCClient(_ context.Context, _ *plugin.GRPCBroker, _ *grpc.ClientConn) (any, error) {
	// Client side is unused — we only ever serve.
	return nil, nil
}

// Serve is the provider entrypoint. main.go calls this.
func Serve() {
	srv := NewServer(New())
	plugin.Serve(&plugin.ServeConfig{
		HandshakeConfig: Handshake,
		VersionedPlugins: map[int]plugin.PluginSet{
			6: {
				"provider": &grpcProviderPlugin{impl: srv},
			},
		},
		GRPCServer: plugin.DefaultGRPCServer,
	})
}

// Provider holds runtime state shared across resource ops. The DiscordClient
// is populated in ConfigureProvider and read by resources during CRUD.
//
// Resources is the registry of all supported resource types. New() seeds it.
type Provider struct {
	mu        sync.RWMutex
	client    *DiscordClient
	guildID   string
	Resources map[string]Resource
}

// New returns an unconfigured Provider with all resource types registered.
func New() *Provider {
	p := &Provider{Resources: map[string]Resource{}}
	for _, r := range allResources(p) {
		p.Resources[r.TypeName()] = r
	}
	return p
}

// allResources returns one instance of every resource type, bound to p so
// CRUD methods can reach p.Client(). Phase-2 agents append entries here as
// each resource_<name>.go lands.
func allResources(_ *Provider) []Resource {
	return []Resource{
		// &textChannelResource{p: p},
		// &roleResource{p: p},
		// &categoryResource{p: p},
		// &voiceChannelResource{p: p},
		// &channelOverwriteResource{p: p},
		// &webhookResource{p: p},
		// &roleAssignmentResource{p: p},
	}
}

// Configure builds the Discord client from the provider config block.
// Called from the ConfigureProvider RPC.
func (p *Provider) Configure(_ context.Context, token, guildID string) error {
	if token == "" {
		token = os.Getenv("DISCORD_TOKEN")
	}
	if guildID == "" {
		guildID = os.Getenv("DISCORD_GUILD_ID")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.client = NewDiscordClient(token)
	p.guildID = guildID
	return nil
}

// Client returns the configured Discord client. Resources call this from
// their CRUD methods. Returns nil if Configure hasn't run yet.
func (p *Provider) Client() *DiscordClient {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.client
}

// GuildID returns the configured guild ID.
func (p *Provider) GuildID() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.guildID
}
