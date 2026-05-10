package provider

import (
	"context"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// Resource is the contract every Discord resource type implements. The
// generic ProviderServer dispatch in server.go invokes these methods after
// decoding tfplugin6.DynamicValue payloads into cty.Value via codec.go.
//
// All Read/Create/Update/Delete methods return cty.Value matching the
// schema's implied type (use cty.Object on Schema().Block.ImpliedType()).
// Returning cty.NilVal from Read means "resource gone — drop from state".
type Resource interface {
	// TypeName is the HCL resource type, e.g. "discord_text_channel".
	TypeName() string

	// Schema returns the tfplugin6 schema for this resource. Cached by the
	// dispatcher; safe to construct fresh on each call.
	Schema() *tfplugin6.Schema

	// IDFromState extracts the id attribute from a state value. Used by
	// ReadResource and ImportResourceState. Convention: the schema must
	// include a top-level "id" computed string attribute.
	IDFromState(state cty.Value) string

	// Read refreshes state from Discord. Returns cty.NilVal if the resource
	// no longer exists (OpenTofu drops it from state). The id argument is
	// the value returned by IDFromState on the prior state.
	Read(ctx context.Context, id string) (cty.Value, error)

	// Create provisions a new resource from the planned state. The returned
	// value populates state — must include all computed attributes
	// (id, plus any *_unknown fields resolved at apply time).
	Create(ctx context.Context, planned cty.Value) (cty.Value, error)

	// Update modifies an existing resource. prior is the last-known state;
	// planned is what OpenTofu wants. Returns the post-update state.
	Update(ctx context.Context, prior, planned cty.Value) (cty.Value, error)

	// Delete tears down the resource. prior is the last-known state.
	Delete(ctx context.Context, prior cty.Value) error
}

// ImportableResource is an optional extension. Resources that support
// `tofu import` implement this to translate an import id (whatever the user
// passes on the command line) into an initial state value, typically by
// calling their own Read.
type ImportableResource interface {
	Resource
	Import(ctx context.Context, importID string) (cty.Value, error)
}

// PlanModifier is an optional extension for resources that need to override
// the dispatcher's default plan logic (which marks Computed-only attributes
// as cty.UnknownVal when they aren't in the prior state). Most resources
// won't need this.
type PlanModifier interface {
	Resource
	PlanChange(prior, config, proposed cty.Value) (cty.Value, error)
}
