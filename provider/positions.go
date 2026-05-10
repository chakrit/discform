package provider

import (
	"context"
)

// ReconcileRolePosition issues a bulk PATCH that places roleID at declaredPos
// while preserving every other role's current position. Implements ADR
// 2026-05-10-position-reordering option A: full read-back, single atomic
// bulk call per role apply. Discord renumbers neighbors on its end so the
// resulting layout matches the declared TF state without per-resource
// position calls (which would cause cascading drift).
func ReconcileRolePosition(ctx context.Context, client *DiscordClient, guildID, roleID string, declaredPos int) error {
	roles, err := client.ListGuildRoles(ctx, guildID)
	if err != nil {
		return err
	}
	updates := make([]RolePositionUpdate, 0, len(roles))
	for _, r := range roles {
		pos := r.Position
		if r.ID == roleID {
			pos = declaredPos
		}
		updates = append(updates, RolePositionUpdate{ID: r.ID, Position: pos})
	}
	_, err = client.BulkModifyGuildRolePositions(ctx, guildID, updates)
	return err
}

// ReconcileChannelPosition issues a bulk PATCH that places channelID at
// declaredPos. Listing happens via GET /guilds/{id}/channels (added below).
// parentID may be nil — the bulk endpoint treats it as "leave parent unchanged".
func ReconcileChannelPosition(ctx context.Context, client *DiscordClient, guildID, channelID string, declaredPos int, parentID *string) error {
	channels, err := client.ListGuildChannels(ctx, guildID)
	if err != nil {
		return err
	}
	updates := make([]ChannelPositionUpdate, 0, len(channels))
	for _, c := range channels {
		pos := c.Position
		var pid *string
		if c.ID == channelID {
			pos = declaredPos
			pid = parentID
		}
		updates = append(updates, ChannelPositionUpdate{ID: c.ID, Position: pos, ParentID: pid})
	}
	return client.BulkModifyGuildChannelPositions(ctx, guildID, updates)
}
