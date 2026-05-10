package provider

import (
	"context"
	"fmt"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// textChannelResource implements Resource for discord_text_channel
// (Discord channel type=0). Position is reconciled via bulk PATCH per
// ADR 2026-05-10-position-reordering.
type textChannelResource struct{ p *Provider }

func newTextChannelResource(p *Provider) *textChannelResource {
	return &textChannelResource{p: p}
}

func (r *textChannelResource) TypeName() string { return "discord_text_channel" }

func (r *textChannelResource) Schema() *tfplugin6.Schema { return TextChannelSchema.ToProto() }

func (r *textChannelResource) internalSchema() Schema { return TextChannelSchema }

func (r *textChannelResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	id := state.GetAttr("id")
	if id.IsNull() || !id.IsKnown() {
		return ""
	}
	return id.AsString()
}

func (r *textChannelResource) Read(ctx context.Context, id string) (cty.Value, error) {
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
	if got.Type != 0 {
		return cty.NilVal, fmt.Errorf("channel %s has type %d, expected 0 (GUILD_TEXT)", id, got.Type)
	}
	return channelToState(got), nil
}

func (r *textChannelResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	client := r.p.Client()
	guildID := stringOrDefault(planned, "guild_id", r.p.GuildID())
	if guildID == "" {
		return cty.NilVal, fmt.Errorf("guild_id not set on resource and no provider default")
	}

	name := requiredString(planned, "name")
	topic := optionalString(planned, "topic")
	parentID := optionalString(planned, "parent_id")
	nsfw := optionalBool(planned, "nsfw")
	rateLimit := optionalInt(planned, "rate_limit_per_user")
	declaredPos := requiredInt(planned, "position")

	created, err := client.CreateGuildChannel(ctx, guildID, channelPayload{
		Name:             name,
		Type:             0,
		Topic:            topic,
		ParentID:         parentID,
		NSFW:             nsfw,
		RateLimitPerUser: rateLimit,
	})
	if err != nil {
		return cty.NilVal, err
	}

	var pidPtr *string
	if parentID != "" {
		pidPtr = &parentID
	}
	if err := ReconcileChannelPosition(ctx, client, guildID, created.ID, declaredPos, pidPtr); err != nil {
		return cty.NilVal, err
	}

	return r.Read(ctx, created.ID)
}

func (r *textChannelResource) Update(ctx context.Context, prior, planned cty.Value) (cty.Value, error) {
	client := r.p.Client()
	id := r.IDFromState(prior)
	guildID := stringOrDefault(planned, "guild_id", r.p.GuildID())
	if guildID == "" {
		guildID = stringOrDefault(prior, "guild_id", r.p.GuildID())
	}

	name := requiredString(planned, "name")
	topic := optionalString(planned, "topic")
	parentID := optionalString(planned, "parent_id")
	nsfw := optionalBool(planned, "nsfw")
	rateLimit := optionalInt(planned, "rate_limit_per_user")
	declaredPos := requiredInt(planned, "position")

	if _, err := client.ModifyChannel(ctx, id, channelPayload{
		Name:             name,
		Topic:            topic,
		ParentID:         parentID,
		NSFW:             nsfw,
		RateLimitPerUser: rateLimit,
	}); err != nil {
		return cty.NilVal, err
	}

	var pidPtr *string
	if parentID != "" {
		pidPtr = &parentID
	}
	if err := ReconcileChannelPosition(ctx, client, guildID, id, declaredPos, pidPtr); err != nil {
		return cty.NilVal, err
	}

	return r.Read(ctx, id)
}

func (r *textChannelResource) Delete(ctx context.Context, prior cty.Value) error {
	id := r.IDFromState(prior)
	if id == "" {
		return nil
	}
	err := r.p.Client().DeleteChannel(ctx, id)
	if err != nil && IsNotFound(err) {
		return nil
	}
	return err
}

func (r *textChannelResource) Import(ctx context.Context, importID string) (cty.Value, error) {
	v, err := r.Read(ctx, importID)
	if err != nil {
		return cty.NilVal, err
	}
	if v == cty.NilVal {
		return cty.NilVal, fmt.Errorf("text channel %s not found", importID)
	}
	return v, nil
}

// channelToState maps a Discord Channel into the cty value matching
// TextChannelSchema. Optional string attrs without Computed are surfaced
// as null when Discord returns empty.
func channelToState(c Channel) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"id":                  cty.StringVal(c.ID),
		"guild_id":            cty.StringVal(c.GuildID),
		"name":                cty.StringVal(c.Name),
		"topic":               nullableString(c.Topic),
		"parent_id":           nullableString(c.ParentID),
		"nsfw":                cty.BoolVal(c.NSFW),
		"rate_limit_per_user": cty.NumberIntVal(int64(c.RateLimitPerUser)),
		"position":            cty.NumberIntVal(int64(c.Position)),
	})
}

func nullableString(s string) cty.Value {
	if s == "" {
		return cty.NullVal(cty.String)
	}
	return cty.StringVal(s)
}

func requiredString(v cty.Value, name string) string {
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

func optionalString(v cty.Value, name string) string {
	return requiredString(v, name)
}

func stringOrDefault(v cty.Value, name, def string) string {
	if v == cty.NilVal || v.IsNull() {
		return def
	}
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return def
	}
	s := a.AsString()
	if s == "" {
		return def
	}
	return s
}

func optionalBool(v cty.Value, name string) bool {
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return false
	}
	return a.True()
}

func requiredInt(v cty.Value, name string) int {
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return 0
	}
	i, _ := a.AsBigFloat().Int64()
	return int(i)
}

func optionalInt(v cty.Value, name string) int {
	return requiredInt(v, name)
}
