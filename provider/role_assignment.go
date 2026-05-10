package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/zclconf/go-cty/cty"

	"github.com/chakrit/discform/tfplugin6"
)

// roleAssignmentResource implements discord_role_assignment — a single
// (user, role) edge inside a guild. The synthetic id is "userID:roleID";
// user_id and role_id are ForceNew so Update should never fire.
type roleAssignmentResource struct{ p *Provider }

func newRoleAssignmentResource(p *Provider) *roleAssignmentResource {
	return &roleAssignmentResource{p: p}
}

func (r *roleAssignmentResource) TypeName() string { return "discord_role_assignment" }

func (r *roleAssignmentResource) Schema() *tfplugin6.Schema { return RoleAssignmentSchema.ToProto() }

func (r *roleAssignmentResource) internalSchema() Schema { return RoleAssignmentSchema }

func (r *roleAssignmentResource) IDFromState(state cty.Value) string {
	if state == cty.NilVal || state.IsNull() {
		return ""
	}
	id := state.GetAttr("id")
	if id.IsNull() || !id.IsKnown() {
		return ""
	}
	return id.AsString()
}

func (r *roleAssignmentResource) Read(ctx context.Context, id string) (cty.Value, error) {
	if id == "" {
		return cty.NilVal, nil
	}
	userID, roleID, ok := splitRoleAssignmentID(id)
	if !ok {
		return cty.NilVal, fmt.Errorf("invalid discord_role_assignment id %q, expected \"userID:roleID\"", id)
	}
	guildID := r.p.GuildID()
	member, err := r.p.Client().GetGuildMember(ctx, guildID, userID)
	if err != nil {
		if IsNotFound(err) {
			return cty.NilVal, nil
		}
		return cty.NilVal, err
	}
	found := false
	for _, rid := range member.Roles {
		if rid == roleID {
			found = true
			break
		}
	}
	if !found {
		return cty.NilVal, nil
	}
	return roleAssignmentToCty(id, guildID, userID, roleID), nil
}

func (r *roleAssignmentResource) Create(ctx context.Context, planned cty.Value) (cty.Value, error) {
	guildID := r.guildIDFrom(planned)
	userID := planned.GetAttr("user_id").AsString()
	roleID := planned.GetAttr("role_id").AsString()
	if err := r.p.Client().AddGuildMemberRole(ctx, guildID, userID, roleID); err != nil {
		return cty.NilVal, err
	}
	id := userID + ":" + roleID
	return roleAssignmentToCty(id, guildID, userID, roleID), nil
}

// Update is a no-op: every non-id attribute is ForceNew, so the dispatcher
// will replace rather than update. Implemented defensively.
func (r *roleAssignmentResource) Update(_ context.Context, _, planned cty.Value) (cty.Value, error) {
	return planned, nil
}

func (r *roleAssignmentResource) Delete(ctx context.Context, prior cty.Value) error {
	guildID := r.guildIDFrom(prior)
	userID := prior.GetAttr("user_id").AsString()
	roleID := prior.GetAttr("role_id").AsString()
	if err := r.p.Client().RemoveGuildMemberRole(ctx, guildID, userID, roleID); err != nil {
		if IsNotFound(err) {
			return nil
		}
		return err
	}
	return nil
}

func (r *roleAssignmentResource) Import(ctx context.Context, importID string) (cty.Value, error) {
	if _, _, ok := splitRoleAssignmentID(importID); !ok {
		return cty.NilVal, fmt.Errorf("invalid import id %q, expected \"userID:roleID\"", importID)
	}
	v, err := r.Read(ctx, importID)
	if err != nil {
		return cty.NilVal, err
	}
	if v == cty.NilVal {
		return cty.NilVal, fmt.Errorf("discord_role_assignment %s not found", importID)
	}
	return v, nil
}

func (r *roleAssignmentResource) guildIDFrom(val cty.Value) string {
	if val == cty.NilVal || val.IsNull() {
		return r.p.GuildID()
	}
	g := val.GetAttr("guild_id")
	if g.IsNull() || !g.IsKnown() || g.AsString() == "" {
		return r.p.GuildID()
	}
	return g.AsString()
}

func splitRoleAssignmentID(id string) (userID, roleID string, ok bool) {
	idx := strings.IndexByte(id, ':')
	if idx <= 0 || idx == len(id)-1 {
		return "", "", false
	}
	return id[:idx], id[idx+1:], true
}

func roleAssignmentToCty(id, guildID, userID, roleID string) cty.Value {
	return cty.ObjectVal(map[string]cty.Value{
		"id":       cty.StringVal(id),
		"guild_id": cty.StringVal(guildID),
		"user_id":  cty.StringVal(userID),
		"role_id":  cty.StringVal(roleID),
	})
}
