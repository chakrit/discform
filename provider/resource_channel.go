package provider

import "context"

// TextChannel is the in-memory representation of a discform_text_channel
// resource. Mirrors the schema in schema.go.
type TextChannel struct {
	ID       string
	GuildID  string
	Name     string
	Topic    string
	Position int
}

// CRUD ops — called from the generic ApplyResourceChange / ReadResource
// dispatch in provider.go once the ProviderServer methods are implemented.

func (p *Provider) CreateTextChannel(ctx context.Context, c TextChannel) (TextChannel, error) {
	created, err := p.client.CreateGuildChannel(ctx, c.GuildID, channelPayload{
		Name:     c.Name,
		Type:     0, // GUILD_TEXT
		Topic:    c.Topic,
		Position: c.Position,
	})
	if err != nil {
		return TextChannel{}, err
	}
	c.ID = created.ID
	c.Position = created.Position
	return c, nil
}

func (p *Provider) ReadTextChannel(ctx context.Context, id string) (TextChannel, error) {
	got, err := p.client.GetChannel(ctx, id)
	if err != nil {
		return TextChannel{}, err
	}
	return TextChannel{
		ID:       got.ID,
		GuildID:  got.GuildID,
		Name:     got.Name,
		Topic:    got.Topic,
		Position: got.Position,
	}, nil
}

func (p *Provider) UpdateTextChannel(ctx context.Context, c TextChannel) (TextChannel, error) {
	updated, err := p.client.ModifyChannel(ctx, c.ID, channelPayload{
		Name:     c.Name,
		Topic:    c.Topic,
		Position: c.Position,
	})
	if err != nil {
		return TextChannel{}, err
	}
	c.Position = updated.Position
	return c, nil
}

func (p *Provider) DeleteTextChannel(ctx context.Context, id string) error {
	return p.client.DeleteChannel(ctx, id)
}
