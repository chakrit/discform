package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const discordAPIBase = "https://discord.com/api/v10"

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
	Name     string `json:"name,omitempty"`
	Type     int    `json:"type,omitempty"`
	Topic    string `json:"topic,omitempty"`
	Position int    `json:"position,omitempty"`
}

// Channel is the subset of Discord's channel object we care about.
// Extend as more resources are added.
type Channel struct {
	ID       string `json:"id"`
	GuildID  string `json:"guild_id"`
	Name     string `json:"name"`
	Topic    string `json:"topic"`
	Position int    `json:"position"`
	Type     int    `json:"type"`
}

func (c *DiscordClient) CreateGuildChannel(ctx context.Context, guildID string, p channelPayload) (Channel, error) {
	var out Channel
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/guilds/%s/channels", guildID), p, &out)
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
// and basic error reporting. Rate-limit handling (429 + X-RateLimit-*)
// is TODO — Discord will 429 you under load.
func (c *DiscordClient) do(ctx context.Context, method, path string, body, out any) error {
	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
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
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("discord %s %s: %d %s: %s", method, path, resp.StatusCode, resp.Status, string(b))
	}

	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
