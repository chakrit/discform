# Sample usage. Replace guild_id with your actual guild.

variable "guild_id" {
  type        = string
  description = "Discord guild (server) ID"
}

resource "discform_text_channel" "general" {
  guild_id = var.guild_id
  name     = "general"
  topic    = "managed by discform"
  position = 0
}
