package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const discordAPIBase = "https://discord.com/api/v10"

// NotFoundError is returned by DiscordClient when Discord responds 404.
// Resources check for this in Read to map "gone upstream" → cty.NilVal,
// which signals OpenTofu to drop the resource from state.
type NotFoundError struct{ Method, Path, Body string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("discord %s %s: 404 not found: %s", e.Method, e.Path, e.Body)
}

// IsNotFound reports whether err is (or wraps) a *NotFoundError.
func IsNotFound(err error) bool {
	var nf *NotFoundError
	return errors.As(err, &nf)
}

// DiscordClient is a stdlib-only Discord REST client. No discordgo dep.
type DiscordClient struct {
	token string
	http  *http.Client
}

func NewDiscordClient(token string) *DiscordClient {
	return &DiscordClient{
		token: token,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

// channelPayload covers create + modify. Fields default to zero-value
// when omitted; Discord ignores zero/empty for PATCH.
type channelPayload struct {
	Name                 string                `json:"name,omitempty"`
	Type                 int                   `json:"type,omitempty"`
	Topic                string                `json:"topic,omitempty"`
	Position             int                   `json:"position,omitempty"`
	Bitrate              int                   `json:"bitrate,omitempty"`
	UserLimit            int                   `json:"user_limit,omitempty"`
	ParentID             string                `json:"parent_id,omitempty"`
	NSFW                 bool                  `json:"nsfw,omitempty"`
	RateLimitPerUser     int                   `json:"rate_limit_per_user,omitempty"`
	PermissionOverwrites []PermissionOverwrite `json:"permission_overwrites,omitempty"`
}

// Channel is the subset of Discord's channel object we care about.
// Extend as more resources are added.
type Channel struct {
	ID                   string                `json:"id"`
	GuildID              string                `json:"guild_id"`
	Name                 string                `json:"name"`
	Topic                string                `json:"topic"`
	Position             int                   `json:"position"`
	Type                 int                   `json:"type"`
	Bitrate              int                   `json:"bitrate"`
	UserLimit            int                   `json:"user_limit"`
	ParentID             string                `json:"parent_id"`
	NSFW                 bool                  `json:"nsfw"`
	RateLimitPerUser     int                   `json:"rate_limit_per_user"`
	PermissionOverwrites []PermissionOverwrite `json:"permission_overwrites"`
}

// PermissionOverwrite is a per-channel allow/deny entry.
// Type: 0 = role, 1 = member. Allow/Deny are decimal-string bitfields.
type PermissionOverwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}

func (c *DiscordClient) CreateGuildChannel(ctx context.Context, guildID string, p channelPayload) (Channel, error) {
	var out Channel
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/guilds/%s/channels", guildID), p, &out)
	return out, err
}

func (c *DiscordClient) ListGuildChannels(ctx context.Context, guildID string) ([]Channel, error) {
	var out []Channel
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/guilds/%s/channels", guildID), nil, &out)
	return out, err
}

func (c *DiscordClient) GetChannel(ctx context.Context, id string) (Channel, error) {
	var out Channel
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/channels/%s", id), nil, &out)
	return out, err
}

func (c *DiscordClient) ModifyChannel(ctx context.Context, id string, p channelPayload) (Channel, error) {
	var out Channel
	err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/channels/%s", id), p, &out)
	return out, err
}

func (c *DiscordClient) DeleteChannel(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/channels/%s", id), nil, nil)
}

// do is the single HTTP entrypoint. Handles auth header, JSON encoding,
// basic error reporting, and 429 rate-limit retries (cap 3) per
// plan.md: simplest possible — sleep Retry-After, retry. No bucket tracking.
func (c *DiscordClient) do(ctx context.Context, method, path string, body, out any) error {
	var buf []byte
	if body != nil {
		var err error
		buf, err = json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
	}

	const maxRetries = 3
	for attempt := 0; ; attempt++ {
		var reqBody io.Reader
		if buf != nil {
			reqBody = bytes.NewReader(buf)
		}

		req, err := http.NewRequestWithContext(ctx, method, discordAPIBase+path, reqBody)
		if err != nil {
			return fmt.Errorf("build request: %w", err)
		}
		req.Header.Set("Authorization", "Bot "+c.token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "discform (github.com/chakrit/discform, 0.0.1)")

		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("http: %w", err)
		}

		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRetries {
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			// Drain + close so the connection can be reused.
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryAfter):
			}
			continue
		}

		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusNotFound {
				return &NotFoundError{Method: method, Path: path, Body: string(b)}
			}
			return fmt.Errorf("discord %s %s: %d %s: %s", method, path, resp.StatusCode, resp.Status, string(b))
		}

		if out == nil || resp.StatusCode == http.StatusNoContent {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			return nil
		}
		err = json.NewDecoder(resp.Body).Decode(out)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
		return nil
	}
}

func parseRetryAfter(s string) time.Duration {
	if s == "" {
		return time.Second
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f <= 0 {
		return time.Second
	}
	return time.Duration(f * float64(time.Second))
}

// ---- Channel positions (bulk PATCH per ADR 0002) -------------------------

// ChannelPositionUpdate is one entry in the bulk channel-position PATCH.
// ParentID and LockPermissions are optional (pointer so they can be omitted).
type ChannelPositionUpdate struct {
	ID              string  `json:"id"`
	Position        int     `json:"position"`
	ParentID        *string `json:"parent_id,omitempty"`
	LockPermissions *bool   `json:"lock_permissions,omitempty"`
}

func (c *DiscordClient) BulkModifyGuildChannelPositions(ctx context.Context, guildID string, positions []ChannelPositionUpdate) error {
	return c.do(ctx, http.MethodPatch, fmt.Sprintf("/guilds/%s/channels", guildID), positions, nil)
}

// ---- Channel permission overwrites ---------------------------------------

// PermissionOverwritePayload is the body for PUT /channels/{id}/permissions/{ovid}.
// Type: 0 = role, 1 = member. Allow/Deny are decimal-string bitfields.
type PermissionOverwritePayload struct {
	Type  int    `json:"type"`
	Allow string `json:"allow"`
	Deny  string `json:"deny"`
}

func (c *DiscordClient) PutChannelPermission(ctx context.Context, channelID, overwriteID string, p PermissionOverwritePayload) error {
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/channels/%s/permissions/%s", channelID, overwriteID), p, nil)
}

func (c *DiscordClient) DeleteChannelPermission(ctx context.Context, channelID, overwriteID string) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/channels/%s/permissions/%s", channelID, overwriteID), nil, nil)
}

// ---- Roles ---------------------------------------------------------------

// Role is the subset of Discord's role object we manage.
// Permissions is a decimal-string bitfield.
type Role struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Permissions string `json:"permissions"`
	Color       int    `json:"color"`
	Hoist       bool   `json:"hoist"`
	Mentionable bool   `json:"mentionable"`
	Position    int    `json:"position"`
}

// rolePayload covers create + modify. Position is handled via bulk PATCH per ADR 0002.
type rolePayload struct {
	Name        string `json:"name,omitempty"`
	Permissions string `json:"permissions,omitempty"`
	Color       int    `json:"color,omitempty"`
	Hoist       bool   `json:"hoist,omitempty"`
	Mentionable bool   `json:"mentionable,omitempty"`
}

func (c *DiscordClient) ListGuildRoles(ctx context.Context, guildID string) ([]Role, error) {
	var out []Role
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/guilds/%s/roles", guildID), nil, &out)
	return out, err
}

func (c *DiscordClient) CreateGuildRole(ctx context.Context, guildID string, p rolePayload) (Role, error) {
	var out Role
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/guilds/%s/roles", guildID), p, &out)
	return out, err
}

// GetGuildRole emulates a single-role GET by listing then filtering — Discord
// has no per-role GET endpoint.
func (c *DiscordClient) GetGuildRole(ctx context.Context, guildID, roleID string) (Role, error) {
	roles, err := c.ListGuildRoles(ctx, guildID)
	if err != nil {
		return Role{}, err
	}
	for _, r := range roles {
		if r.ID == roleID {
			return r, nil
		}
	}
	return Role{}, fmt.Errorf("discord role %s not found in guild %s", roleID, guildID)
}

func (c *DiscordClient) ModifyGuildRole(ctx context.Context, guildID, roleID string, p rolePayload) (Role, error) {
	var out Role
	err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/guilds/%s/roles/%s", guildID, roleID), p, &out)
	return out, err
}

func (c *DiscordClient) DeleteGuildRole(ctx context.Context, guildID, roleID string) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/guilds/%s/roles/%s", guildID, roleID), nil, nil)
}

// RolePositionUpdate is one entry in the bulk role-position PATCH.
type RolePositionUpdate struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
}

func (c *DiscordClient) BulkModifyGuildRolePositions(ctx context.Context, guildID string, positions []RolePositionUpdate) ([]Role, error) {
	var out []Role
	err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/guilds/%s/roles", guildID), positions, &out)
	return out, err
}

// ---- Role assignment -----------------------------------------------------

// User is the minimal Discord user object embedded in Member.
type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// Member is a guild member. Roles is a list of role IDs.
type Member struct {
	User  User     `json:"user"`
	Roles []string `json:"roles"`
}

func (c *DiscordClient) GetGuildMember(ctx context.Context, guildID, userID string) (Member, error) {
	var out Member
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/guilds/%s/members/%s", guildID, userID), nil, &out)
	return out, err
}

func (c *DiscordClient) AddGuildMemberRole(ctx context.Context, guildID, userID, roleID string) error {
	return c.do(ctx, http.MethodPut, fmt.Sprintf("/guilds/%s/members/%s/roles/%s", guildID, userID, roleID), nil, nil)
}

func (c *DiscordClient) RemoveGuildMemberRole(ctx context.Context, guildID, userID, roleID string) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/guilds/%s/members/%s/roles/%s", guildID, userID, roleID), nil, nil)
}

// ---- Webhooks ------------------------------------------------------------

// Webhook is the subset of Discord's webhook object we manage.
// Token + URL are sensitive.
type Webhook struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id"`
	Name      string `json:"name"`
	Avatar    string `json:"avatar"`
	Token     string `json:"token"`
	URL       string `json:"-"`
}

// webhookPayload covers create + modify. ChannelID is only meaningful for modify
// (move webhook to a different channel).
type webhookPayload struct {
	Name      string `json:"name,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
	ChannelID string `json:"channel_id,omitempty"`
}

func (c *DiscordClient) CreateChannelWebhook(ctx context.Context, channelID string, p webhookPayload) (Webhook, error) {
	var out Webhook
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/channels/%s/webhooks", channelID), p, &out)
	if err == nil {
		out.URL = webhookURL(out.ID, out.Token)
	}
	return out, err
}

func (c *DiscordClient) GetWebhook(ctx context.Context, webhookID string) (Webhook, error) {
	var out Webhook
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/webhooks/%s", webhookID), nil, &out)
	if err == nil {
		out.URL = webhookURL(out.ID, out.Token)
	}
	return out, err
}

func (c *DiscordClient) ModifyWebhook(ctx context.Context, webhookID string, p webhookPayload) (Webhook, error) {
	var out Webhook
	err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/webhooks/%s", webhookID), p, &out)
	if err == nil {
		out.URL = webhookURL(out.ID, out.Token)
	}
	return out, err
}

func (c *DiscordClient) DeleteWebhook(ctx context.Context, webhookID string) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/webhooks/%s", webhookID), nil, nil)
}

func webhookURL(id, token string) string {
	if id == "" || token == "" {
		return ""
	}
	return fmt.Sprintf("https://discord.com/api/webhooks/%s/%s", id, token)
}
