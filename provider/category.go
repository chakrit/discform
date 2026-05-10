package provider

import (
	"context"
	"fmt"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// categoryResource implements discord_category (Discord channel type=4).
// Position is reconciled via the bulk PATCH endpoint per ADR
// 2026-05-10-position-reordering.
type categoryResource struct{ p *Provider }

func newCategoryResource(p *Provider) *categoryResource { return &categoryResource{p: p} }

func (r *categoryResource) TypeName() string { return "discord_category" }

func (r *categoryResource) Schema() *tfplugin6.Schema { return CategorySchema.ToProto() }

func (r *categoryResource) internalSchema() Schema { return CategorySchema }

func (r *categoryResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	id := state.GetAttr("id")
	if id.IsNull() || !id.IsKnown() {
		return ""
	}
	return id.AsString()
}

func (r *categoryResource) Read(ctx context.Context, id string) (cty.Value, error) {
	if id == "" {
		return cty.NilVal, nil
	}
	got, err := r.p.Client().GetChannel(ctx, id)
	if err != nil {
		if IsNotFound(err) {
			return cty.NilVal, nil
		}
		return cty.NilVal, err
	}
	if got.Type != 4 {
		return cty.NilVal, fmt.Errorf("discord channel %s has type %d, expected 4 (GUILD_CATEGORY)", id, got.Type)
	}
	return categoryToCty(got), nil
}

func (r *categoryResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	client := r.p.Client()
	guildID := r.guildIDFrom(planned)
	name := planned.GetAttr("name").AsString()
	declaredPos := ctyNumberToInt(planned.GetAttr("position"))

	created, err := client.CreateGuildChannel(ctx, guildID, channelPayload{
		Name: name,
		Type: 4,
	})
	if err != nil {
		return cty.NilVal, err
	}
	if err := ReconcileChannelPosition(ctx, client, guildID, created.ID, declaredPos, nil); err != nil {
		return cty.NilVal, err
	}
	got, err := client.GetChannel(ctx, created.ID)
	if err != nil {
		return cty.NilVal, err
	}
	return categoryToCty(got), nil
}

func (r *categoryResource) Update(ctx context.Context, prior, planned cty.Value) (cty.Value, error) {
	client := r.p.Client()
	id := prior.GetAttr("id").AsString()
	guildID := r.guildIDFrom(planned)
	name := planned.GetAttr("name").AsString()
	declaredPos := ctyNumberToInt(planned.GetAttr("position"))

	if _, err := client.ModifyChannel(ctx, id, channelPayload{Name: name}); err != nil {
		return cty.NilVal, err
	}
	if err := ReconcileChannelPosition(ctx, client, guildID, id, declaredPos, nil); err != nil {
		return cty.NilVal, err
	}
	got, err := client.GetChannel(ctx, id)
	if err != nil {
		return cty.NilVal, err
	}
	return categoryToCty(got), nil
}

func (r *categoryResource) Delete(ctx context.Context, prior cty.Value) error {
	id := prior.GetAttr("id").AsString()
	return r.p.Client().DeleteChannel(ctx, id)
}

func (r *categoryResource) Import(ctx context.Context, importID string) (cty.Value, error) {
	v, err := r.Read(ctx, importID)
	if err != nil {
		return cty.NilVal, err
	}
	if v == cty.NilVal {
		return cty.NilVal, fmt.Errorf("discord_category %s not found", importID)
	}
	return v, nil
}

// guildIDFrom returns the guild_id from val if set, else falls back to the
// provider-level configured guild ID.
func (r *categoryResource) guildIDFrom(val cty.Value) string {
	if val == cty.NilVal || val.IsNull() {
		return r.p.GuildID()
	}
	g := val.GetAttr("guild_id")
	if g.IsNull() || !g.IsKnown() || g.AsString() == "" {
		return r.p.GuildID()
	}
	return g.AsString()
}

// categoryToCty encodes a Discord channel as a cty.Value matching CategorySchema.
func categoryToCty(c Channel) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"id":       cty.StringVal(c.ID),
		"guild_id": cty.StringVal(c.GuildID),
		"name":     cty.StringVal(c.Name),
		"position": cty.NumberIntVal(int64(c.Position)),
	})
}

// ctyNumberToInt extracts an int from a cty.Number, returning 0 for null/unknown.
func ctyNumberToInt(v cty.Value) int {
	if v.IsNull() || !v.IsKnown() {
		return 0
	}
	bf := v.AsBigFloat()
	i, _ := bf.Int64()
	return int(i)
}
