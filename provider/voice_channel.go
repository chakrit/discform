package provider

import (
	"context"
	"fmt"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// voiceChannelResource implements discord_voice_channel (channel type=2).
// Position handling is delegated to ReconcileChannelPosition (bulk PATCH)
// per ADR 2026-05-10-position-reordering.
type voiceChannelResource struct{ p *Provider }

func newVoiceChannelResource(p *Provider) *voiceChannelResource {
	return &voiceChannelResource{p: p}
}

const (
	channelTypeVoice = 2

	defaultVoiceBitrate   = 64000
	defaultVoiceUserLimit = 0
)

func (r *voiceChannelResource) TypeName() string          { return "discord_voice_channel" }
func (r *voiceChannelResource) Schema() *tfplugin6.Schema { return VoiceChannelSchema.ToProto() }
func (r *voiceChannelResource) internalSchema() Schema    { return VoiceChannelSchema }

func (r *voiceChannelResource) guildIDFrom(v cty.Value) string {
	if v == cty.NilVal || v.IsNull() {
		return r.p.GuildID()
	}
	a := v.GetAttr("guild_id")
	if a.IsNull() || !a.IsKnown() {
		return r.p.GuildID()
	}
	s := a.AsString()
	if s == "" {
		return r.p.GuildID()
	}
	return s
}

func (r *voiceChannelResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	a := state.GetAttr("id")
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

func (r *voiceChannelResource) Read(ctx context.Context, id string) (cty.Value, error) {
	if id == "" {
		return cty.NilVal, nil
	}
	ch, err := r.p.Client().GetChannel(ctx, id)
	if err != nil {
		if IsNotFound(err) {
			return cty.NilVal, nil
		}
		return cty.NilVal, err
	}
	if ch.Type != channelTypeVoice {
		return cty.NilVal, fmt.Errorf("discord channel %s is type %d, not voice (2)", id, ch.Type)
	}
	return r.encode(ch), nil
}

func (r *voiceChannelResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	guildID := r.guildIDFrom(planned)
	client := r.p.Client()

	payload := voicePayloadFrom(planned)
	payload.Type = channelTypeVoice

	created, err := client.CreateGuildChannel(ctx, guildID, payload)
	if err != nil {
		return cty.NilVal, err
	}

	declaredPos := voiceIntAttr(planned, "position")
	parent := voiceParentIDPtr(planned)
	if err := ReconcileChannelPosition(ctx, client, guildID, created.ID, declaredPos, parent); err != nil {
		return cty.NilVal, err
	}

	final, err := client.GetChannel(ctx, created.ID)
	if err != nil {
		return cty.NilVal, err
	}
	return r.encode(final), nil
}

func (r *voiceChannelResource) Update(ctx context.Context, prior, planned cty.Value) (cty.Value, error) {
	id := r.IDFromState(prior)
	guildID := r.guildIDFrom(planned)
	if guildID == "" {
		guildID = r.guildIDFrom(prior)
	}
	client := r.p.Client()

	payload := voicePayloadFrom(planned)
	if _, err := client.ModifyChannel(ctx, id, payload); err != nil {
		return cty.NilVal, err
	}

	declaredPos := voiceIntAttr(planned, "position")
	parent := voiceParentIDPtr(planned)
	if err := ReconcileChannelPosition(ctx, client, guildID, id, declaredPos, parent); err != nil {
		return cty.NilVal, err
	}

	final, err := client.GetChannel(ctx, id)
	if err != nil {
		return cty.NilVal, err
	}
	return r.encode(final), nil
}

func (r *voiceChannelResource) Delete(ctx context.Context, prior cty.Value) error {
	id := r.IDFromState(prior)
	return r.p.Client().DeleteChannel(ctx, id)
}

func (r *voiceChannelResource) Import(ctx context.Context, importID string) (cty.Value, error) {
	return r.Read(ctx, importID)
}

func (r *voiceChannelResource) encode(ch Channel) cty.Value {
	parent := cty.NullVal(cty.String)
	if ch.ParentID != "" {
		parent = cty.StringVal(ch.ParentID)
	}
	return cty.ObjectVal(map[string]cty.Value{
		"id":         cty.StringVal(ch.ID),
		"guild_id":   cty.StringVal(ch.GuildID),
		"name":       cty.StringVal(ch.Name),
		"parent_id":  parent,
		"bitrate":    cty.NumberIntVal(int64(ch.Bitrate)),
		"user_limit": cty.NumberIntVal(int64(ch.UserLimit)),
		"position":   cty.NumberIntVal(int64(ch.Position)),
	})
}

// voicePayloadFrom builds a channelPayload from planned cty state, applying
// voice-channel defaults when bitrate/user_limit are null.
func voicePayloadFrom(v cty.Value) channelPayload {
	bitrate := defaultVoiceBitrate
	if voiceHasAttr(v, "bitrate") {
		bitrate = voiceIntAttr(v, "bitrate")
	}
	userLimit := defaultVoiceUserLimit
	if voiceHasAttr(v, "user_limit") {
		userLimit = voiceIntAttr(v, "user_limit")
	}
	return channelPayload{
		Name:      voiceStringAttr(v, "name"),
		Bitrate:   bitrate,
		UserLimit: userLimit,
		ParentID:  voiceStringAttr(v, "parent_id"),
	}
}

// voiceHasAttr reports whether v has a known, non-null value for the named attr.
func voiceHasAttr(v cty.Value, name string) bool {
	if v == cty.NilVal || v.IsNull() {
		return false
	}
	a := v.GetAttr(name)
	return !a.IsNull() && a.IsKnown()
}

func voiceStringAttr(v cty.Value, name string) string {
	if !voiceHasAttr(v, name) {
		return ""
	}
	return v.GetAttr(name).AsString()
}

func voiceIntAttr(v cty.Value, name string) int {
	if !voiceHasAttr(v, name) {
		return 0
	}
	bf := v.GetAttr(name).AsBigFloat()
	i, _ := bf.Int64()
	return int(i)
}

// voiceParentIDPtr returns &parent_id when set, nil when null/unknown/empty.
// ReconcileChannelPosition treats nil as "leave parent unchanged".
func voiceParentIDPtr(v cty.Value) *string {
	s := voiceStringAttr(v, "parent_id")
	if s == "" {
		return nil
	}
	return &s
}
