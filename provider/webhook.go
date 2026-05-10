package provider

import (
	"context"
	"fmt"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// webhookResource implements Resource for discord_webhook. Token + url are
// computed-sensitive. Token is only ever returned by Discord on create (or
// the dedicated GET-with-token endpoint we don't use), so on Update we carry
// the prior token forward.
type webhookResource struct{ p *Provider }

func newWebhookResource(p *Provider) *webhookResource {
	return &webhookResource{p: p}
}

func (r *webhookResource) TypeName() string { return "discord_webhook" }

func (r *webhookResource) Schema() *tfplugin6.Schema { return WebhookSchema.ToProto() }

func (r *webhookResource) internalSchema() Schema { return WebhookSchema }

func (r *webhookResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	id := state.GetAttr("id")
	if id.IsNull() || !id.IsKnown() {
		return ""
	}
	return id.AsString()
}

func (r *webhookResource) Read(ctx context.Context, id string) (cty.Value, error) {
	if id == "" {
		return cty.NilVal, nil
	}
	got, err := r.p.Client().GetWebhook(ctx, id)
	if err != nil {
		if IsNotFound(err) {
			return cty.NilVal, nil
		}
		return cty.NilVal, err
	}
	return webhookToState(got), nil
}

func (r *webhookResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	channelID := requiredString(planned, "channel_id")
	if channelID == "" {
		return cty.NilVal, fmt.Errorf("channel_id is required")
	}
	name := requiredString(planned, "name")
	avatar := optionalString(planned, "avatar")

	created, err := r.p.Client().CreateChannelWebhook(ctx, channelID, webhookPayload{
		Name:   name,
		Avatar: avatar,
	})
	if err != nil {
		return cty.NilVal, err
	}
	return webhookToState(created), nil
}

func (r *webhookResource) Update(ctx context.Context, prior, planned cty.Value) (cty.Value, error) {
	id := r.IDFromState(prior)
	channelID := requiredString(planned, "channel_id")
	name := requiredString(planned, "name")
	avatar := optionalString(planned, "avatar")

	if _, err := r.p.Client().ModifyWebhook(ctx, id, webhookPayload{
		Name:      name,
		Avatar:    avatar,
		ChannelID: channelID,
	}); err != nil {
		return cty.NilVal, err
	}

	// ModifyWebhook does not return the token. Read back to refresh url +
	// other fields, then carry the prior token forward.
	got, err := r.p.Client().GetWebhook(ctx, id)
	if err != nil {
		return cty.NilVal, err
	}
	if got.Token == "" {
		got.Token = optionalString(prior, "token")
		got.URL = webhookURL(got.ID, got.Token)
	}
	return webhookToState(got), nil
}

func (r *webhookResource) Delete(ctx context.Context, prior cty.Value) error {
	id := r.IDFromState(prior)
	if id == "" {
		return nil
	}
	err := r.p.Client().DeleteWebhook(ctx, id)
	if err != nil && IsNotFound(err) {
		return nil
	}
	return err
}

func (r *webhookResource) Import(ctx context.Context, importID string) (cty.Value, error) {
	v, err := r.Read(ctx, importID)
	if err != nil {
		return cty.NilVal, err
	}
	if v == cty.NilVal {
		return cty.NilVal, fmt.Errorf("webhook %s not found", importID)
	}
	return v, nil
}

// webhookToState maps a Discord Webhook into the cty value matching
// WebhookSchema. Token + url may be empty strings (e.g. on import) — surface
// as empty string rather than null since both are Computed (non-null).
func webhookToState(w Webhook) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"id":         cty.StringVal(w.ID),
		"channel_id": cty.StringVal(w.ChannelID),
		"name":       cty.StringVal(w.Name),
		"avatar":     nullableString(w.Avatar),
		"token":      cty.StringVal(w.Token),
		"url":        cty.StringVal(w.URL),
	})
}
