package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// channelOverwriteResource implements discord_channel_overwrite. The id is a
// synthetic composite "channelID:overwriteID". channel_id, overwrite_id and
// type are ForceNew per Discord's PUT-by-id semantics: changing any of them
// targets a different overwrite, so we recreate.
type channelOverwriteResource struct{ p *Provider }

func newChannelOverwriteResource(p *Provider) *channelOverwriteResource {
	return &channelOverwriteResource{p: p}
}

func (r *channelOverwriteResource) TypeName() string { return "discord_channel_overwrite" }
func (r *channelOverwriteResource) Schema() *tfplugin6.Schema {
	return ChannelOverwriteSchema.ToProto()
}
func (r *channelOverwriteResource) internalSchema() Schema { return ChannelOverwriteSchema }

func (r *channelOverwriteResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	a := state.GetAttr("id")
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

func (r *channelOverwriteResource) Read(ctx context.Context, id string) (cty.Value, error) {
	if id == "" {
		return cty.NilVal, nil
	}
	channelID, overwriteID, ok := splitOverwriteID(id)
	if !ok {
		return cty.NilVal, fmt.Errorf("invalid channel_overwrite id %q (expected channelID:overwriteID)", id)
	}
	ch, err := r.p.Client().GetChannel(ctx, channelID)
	if err != nil {
		if IsNotFound(err) {
			return cty.NilVal, nil
		}
		return cty.NilVal, err
	}
	for _, o := range ch.PermissionOverwrites {
		if o.ID == overwriteID {
			return r.encode(channelID, o), nil
		}
	}
	return cty.NilVal, nil
}

func (r *channelOverwriteResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	channelID := overwriteStringAttr(planned, "channel_id")
	overwriteID := overwriteStringAttr(planned, "overwrite_id")
	typ := overwriteIntAttr(planned, "type")
	allow := overwriteBitfield(planned, "allow")
	deny := overwriteBitfield(planned, "deny")

	if err := r.p.Client().PutChannelPermission(ctx, channelID, overwriteID, PermissionOverwritePayload{
		Type:  typ,
		Allow: allow,
		Deny:  deny,
	}); err != nil {
		return cty.NilVal, err
	}
	return r.encode(channelID, PermissionOverwrite{
		ID:    overwriteID,
		Type:  typ,
		Allow: allow,
		Deny:  deny,
	}), nil
}

func (r *channelOverwriteResource) Update(ctx context.Context, _, planned cty.Value) (cty.Value, error) {
	// PUT is idempotent; channel_id/overwrite_id/type are ForceNew so only
	// allow/deny ever change here.
	return r.Create(ctx, planned)
}

func (r *channelOverwriteResource) Delete(ctx context.Context, prior cty.Value) error {
	channelID := overwriteStringAttr(prior, "channel_id")
	overwriteID := overwriteStringAttr(prior, "overwrite_id")
	if err := r.p.Client().DeleteChannelPermission(ctx, channelID, overwriteID); err != nil {
		if IsNotFound(err) {
			return nil
		}
		return err
	}
	return nil
}

func (r *channelOverwriteResource) encode(channelID string, o PermissionOverwrite) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"id":           cty.StringVal(channelID + ":" + o.ID),
		"channel_id":   cty.StringVal(channelID),
		"overwrite_id": cty.StringVal(o.ID),
		"type":         cty.NumberIntVal(int64(o.Type)),
		"allow":        cty.StringVal(defaultBitfield(o.Allow)),
		"deny":         cty.StringVal(defaultBitfield(o.Deny)),
	})
}

func splitOverwriteID(id string) (string, string, bool) {
	i := strings.IndexByte(id, ':')
	if i <= 0 || i == len(id)-1 {
		return "", "", false
	}
	return id[:i], id[i+1:], true
}

func overwriteStringAttr(v cty.Value, name string) string {
	if v == cty.NilVal || v.IsNull() {
		return ""
	}
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

func overwriteIntAttr(v cty.Value, name string) int {
	if v == cty.NilVal || v.IsNull() {
		return 0
	}
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return 0
	}
	bf := a.AsBigFloat()
	i, _ := bf.Int64()
	return int(i)
}

func overwriteBitfield(v cty.Value, name string) string {
	return defaultBitfield(overwriteStringAttr(v, name))
}

func defaultBitfield(s string) string {
	if s == "" {
		return "0"
	}
	return s
}
