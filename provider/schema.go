package provider

// Schema definitions for the provider and its resources.
//
// Internal Attribute/Block/Schema mirror the tfplugin6 wire shape so the
// converter is mechanical. Resource implementations reference the exported
// per-resource schemas below from their Schema() method.

import (
	"fmt"

	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"

	"github.com/chakrit/discform/tfplugin6"
)

// Attribute describes a single schema field. Mirrors tfplugin6.Schema_Attribute.
type Attribute struct {
	Name        string
	Type        cty.Type
	Required    bool
	Optional    bool
	Computed    bool
	Sensitive   bool
	ForceNew    bool // hint for dispatcher's plan logic; not on the wire
	Description string
}

// Block is a flat collection of attributes. No nested blocks in v1 — every
// resource is flat. Add NestedBlocks later if a resource genuinely needs them.
type Block struct {
	Attributes []Attribute
}

// Schema is a versioned block.
type Schema struct {
	Version int64
	Block   Block
}

// ToProto converts an internal Schema into the wire-format tfplugin6.Schema.
func (s Schema) ToProto() *tfplugin6.Schema {
	attrs := make([]*tfplugin6.Schema_Attribute, len(s.Block.Attributes))
	for i, a := range s.Block.Attributes {
		attrs[i] = &tfplugin6.Schema_Attribute{
			Name:        a.Name,
			Type:        ctyTypeToBytes(a.Type),
			Description: a.Description,
			Required:    a.Required,
			Optional:    a.Optional,
			Computed:    a.Computed,
			Sensitive:   a.Sensitive,
		}
	}
	return &tfplugin6.Schema{
		Version: s.Version,
		Block: &tfplugin6.Schema_Block{
			Version:    s.Version,
			Attributes: attrs,
		},
	}
}

// ImpliedType returns the cty.Object type for this schema's block — used by
// codec.Decode to know what type to expect from DynamicValue.
func (s Schema) ImpliedType() cty.Type {
	m := make(map[string]cty.Type, len(s.Block.Attributes))
	for _, a := range s.Block.Attributes {
		m[a.Name] = a.Type
	}
	return cty.Object(m)
}

// ctyTypeToBytes JSON-encodes a cty.Type for the tfplugin6 wire format.
// Schemas are package-level vars; a malformed type here is a programmer
// error so we panic rather than thread errors through every schema literal.
func ctyTypeToBytes(t cty.Type) []byte {
	b, err := ctyjson.MarshalType(t)
	if err != nil {
		panic(fmt.Sprintf("schema: marshal cty type %#v: %v", t, err))
	}
	return b
}

// ProviderSchema is the schema of the `provider "discord"` block.
var ProviderSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{
				Name: "token", Type: cty.String, Optional: true, Sensitive: true,
				Description: "Discord bot token. Falls back to DISCORD_TOKEN env.",
			},
			{
				Name: "guild_id", Type: cty.String, Optional: true,
				Description: "Default guild ID. Falls back to DISCORD_GUILD_ID env.",
			},
		},
	},
}

// RoleSchema — discord_role.
var RoleSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "guild_id", Type: cty.String, Optional: true, Computed: true,
				Description: "Guild ID. Defaults to provider's guild_id."},
			{Name: "name", Type: cty.String, Required: true},
			{Name: "permissions", Type: cty.String, Optional: true, Computed: true,
				Description: "Permission bitfield as a decimal string. Defaults to \"0\"."},
			{Name: "color", Type: cty.Number, Optional: true, Computed: true,
				Description: "RGB color integer. Defaults to 0."},
			{Name: "hoist", Type: cty.Bool, Optional: true, Computed: true},
			{Name: "mentionable", Type: cty.Bool, Optional: true, Computed: true},
			{Name: "position", Type: cty.Number, Required: true,
				Description: "Display order within the guild. See ADR 0002."},
		},
	},
}

// CategorySchema — discord_category (channel type=4).
var CategorySchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "guild_id", Type: cty.String, Optional: true, Computed: true},
			{Name: "name", Type: cty.String, Required: true},
			{Name: "position", Type: cty.Number, Required: true},
		},
	},
}

// TextChannelSchema — discord_text_channel (channel type=0).
var TextChannelSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "guild_id", Type: cty.String, Optional: true, Computed: true},
			{Name: "name", Type: cty.String, Required: true},
			{Name: "topic", Type: cty.String, Optional: true},
			{Name: "parent_id", Type: cty.String, Optional: true,
				Description: "Parent category id."},
			{Name: "nsfw", Type: cty.Bool, Optional: true, Computed: true},
			{Name: "rate_limit_per_user", Type: cty.Number, Optional: true, Computed: true,
				Description: "Slowmode in seconds (0 disables)."},
			{Name: "position", Type: cty.Number, Required: true},
		},
	},
}

// VoiceChannelSchema — discord_voice_channel (channel type=2).
var VoiceChannelSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "guild_id", Type: cty.String, Optional: true, Computed: true},
			{Name: "name", Type: cty.String, Required: true},
			{Name: "parent_id", Type: cty.String, Optional: true},
			{Name: "bitrate", Type: cty.Number, Optional: true, Computed: true,
				Description: "Voice bitrate in bits/sec. Defaults to 64000."},
			{Name: "user_limit", Type: cty.Number, Optional: true, Computed: true,
				Description: "Max concurrent users (0 = unlimited)."},
			{Name: "position", Type: cty.Number, Required: true},
		},
	},
}

// ChannelOverwriteSchema — discord_channel_overwrite. id is synthetic
// "channel:overwrite_id".
var ChannelOverwriteSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "channel_id", Type: cty.String, Required: true, ForceNew: true},
			{Name: "overwrite_id", Type: cty.String, Required: true, ForceNew: true,
				Description: "Role or user id this overwrite applies to."},
			{Name: "type", Type: cty.Number, Required: true, ForceNew: true,
				Description: "0 = role, 1 = member."},
			{Name: "allow", Type: cty.String, Optional: true, Computed: true,
				Description: "Allow permission bitfield as decimal string. Defaults to \"0\"."},
			{Name: "deny", Type: cty.String, Optional: true, Computed: true,
				Description: "Deny permission bitfield as decimal string. Defaults to \"0\"."},
		},
	},
}

// WebhookSchema — discord_webhook. token and url exposed sensitive.
var WebhookSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "channel_id", Type: cty.String, Required: true},
			{Name: "name", Type: cty.String, Required: true},
			{Name: "avatar", Type: cty.String, Optional: true,
				Description: "Base64 data URL for the webhook avatar."},
			{Name: "token", Type: cty.String, Computed: true, Sensitive: true},
			{Name: "url", Type: cty.String, Computed: true, Sensitive: true},
		},
	},
}

// RoleAssignmentSchema — discord_role_assignment. id is synthetic "user:role".
var RoleAssignmentSchema = Schema{
	Version: 0,
	Block: Block{
		Attributes: []Attribute{
			{Name: "id", Type: cty.String, Computed: true},
			{Name: "guild_id", Type: cty.String, Optional: true, Computed: true},
			{Name: "user_id", Type: cty.String, Required: true, ForceNew: true},
			{Name: "role_id", Type: cty.String, Required: true, ForceNew: true},
		},
	},
}
