package provider

import (
	"context"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// roleResource implements the discord_role resource. Position handling is
// delegated to ReconcileRolePosition (bulk PATCH) per ADR
// 2026-05-10-position-reordering.
type roleResource struct{ p *Provider }

func newRoleResource(p *Provider) *roleResource { return &roleResource{p: p} }

func (r *roleResource) TypeName() string         { return "discord_role" }
func (r *roleResource) Schema() *tfplugin6.Schema { return RoleSchema.ToProto() }
func (r *roleResource) internalSchema() Schema    { return RoleSchema }

// guildIDFromState returns the guild_id attribute, falling back to the
// provider default when the value is null/unknown/empty.
func (r *roleResource) guildIDFrom(v cty.Value) string {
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

func (r *roleResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	a := state.GetAttr("id")
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

func (r *roleResource) Read(ctx context.Context, id string) (cty.Value, error) {
	if id == "" {
		return cty.NilVal, nil
	}
	guildID := r.p.GuildID()
	role, err := r.p.Client().GetGuildRole(ctx, guildID, id)
	if err != nil {
		if IsNotFound(err) {
			return cty.NilVal, nil
		}
		return cty.NilVal, err
	}
	return r.encode(role, guildID), nil
}

func (r *roleResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	guildID := r.guildIDFrom(planned)
	client := r.p.Client()

	payload := roleRolePayloadFrom(planned)
	role, err := client.CreateGuildRole(ctx, guildID, payload)
	if err != nil {
		return cty.NilVal, err
	}

	declaredPos := roleIntAttr(planned, "position")
	if err := ReconcileRolePosition(ctx, client, guildID, role.ID, declaredPos); err != nil {
		return cty.NilVal, err
	}

	final, err := client.GetGuildRole(ctx, guildID, role.ID)
	if err != nil {
		return cty.NilVal, err
	}
	return r.encode(final, guildID), nil
}

func (r *roleResource) Update(ctx context.Context, prior, planned cty.Value) (cty.Value, error) {
	id := r.IDFromState(prior)
	guildID := r.guildIDFrom(planned)
	if guildID == "" {
		guildID = r.guildIDFrom(prior)
	}
	client := r.p.Client()

	payload := roleRolePayloadFrom(planned)
	if _, err := client.ModifyGuildRole(ctx, guildID, id, payload); err != nil {
		return cty.NilVal, err
	}

	declaredPos := roleIntAttr(planned, "position")
	if err := ReconcileRolePosition(ctx, client, guildID, id, declaredPos); err != nil {
		return cty.NilVal, err
	}

	final, err := client.GetGuildRole(ctx, guildID, id)
	if err != nil {
		return cty.NilVal, err
	}
	return r.encode(final, guildID), nil
}

func (r *roleResource) Delete(ctx context.Context, prior cty.Value) error {
	id := r.IDFromState(prior)
	guildID := r.guildIDFrom(prior)
	return r.p.Client().DeleteGuildRole(ctx, guildID, id)
}

func (r *roleResource) Import(ctx context.Context, importID string) (cty.Value, error) {
	return r.Read(ctx, importID)
}

func (r *roleResource) encode(role Role, guildID string) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"id":          cty.StringVal(role.ID),
		"guild_id":    cty.StringVal(guildID),
		"name":        cty.StringVal(role.Name),
		"permissions": cty.StringVal(role.Permissions),
		"color":       cty.NumberIntVal(int64(role.Color)),
		"hoist":       cty.BoolVal(role.Hoist),
		"mentionable": cty.BoolVal(role.Mentionable),
		"position":    cty.NumberIntVal(int64(role.Position)),
	})
}

func roleRolePayloadFrom(v cty.Value) rolePayload {
	return rolePayload{
		Name:        roleStringAttr(v, "name"),
		Permissions: roleStringAttr(v, "permissions"),
		Color:       roleIntAttr(v, "color"),
		Hoist:       roleBoolAttr(v, "hoist"),
		Mentionable: roleBoolAttr(v, "mentionable"),
	}
}

func roleStringAttr(v cty.Value, name string) string {
	if v == cty.NilVal || v.IsNull() {
		return ""
	}
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return ""
	}
	return a.AsString()
}

func roleIntAttr(v cty.Value, name string) int {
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

func roleBoolAttr(v cty.Value, name string) bool {
	if v == cty.NilVal || v.IsNull() {
		return false
	}
	a := v.GetAttr(name)
	if a.IsNull() || !a.IsKnown() {
		return false
	}
	return a.True()
}
