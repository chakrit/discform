# Smoke-test layout exercising every resource type. Replace guild_id and
# user_id with real values from your test guild before running `tofu apply`.

variable "guild_id" {
  type        = string
  description = "Discord guild (server) ID"
}

variable "test_user_id" {
  type        = string
  description = "Member to assign the smoke-test role to"
  default     = ""
}

# --- roles -------------------------------------------------------------------

resource "discord_role" "moderators" {
  guild_id    = var.guild_id
  name        = "moderators"
  color       = 3447003 # blue
  hoist       = true
  mentionable = true
  permissions = "0"
  position    = 1
}

# --- categories + channels ---------------------------------------------------

resource "discord_category" "general" {
  guild_id = var.guild_id
  name     = "General"
  position = 0
}

resource "discord_text_channel" "announcements" {
  guild_id            = var.guild_id
  name                = "announcements"
  topic               = "managed by discform"
  parent_id           = discord_category.general.id
  nsfw                = false
  rate_limit_per_user = 0
  position            = 0
}

resource "discord_voice_channel" "lounge" {
  guild_id   = var.guild_id
  name       = "lounge"
  parent_id  = discord_category.general.id
  bitrate    = 64000
  user_limit = 0
  position   = 1
}

# --- channel-level permission overwrite -------------------------------------

resource "discord_channel_overwrite" "mods_only_announce" {
  channel_id   = discord_text_channel.announcements.id
  overwrite_id = discord_role.moderators.id
  type         = 0    # 0 = role, 1 = member
  allow        = "2048" # SEND_MESSAGES
  deny         = "0"
}

# --- webhook (token + url are sensitive) ------------------------------------

resource "discord_webhook" "announce_hook" {
  channel_id = discord_text_channel.announcements.id
  name       = "discform-bot"
}

output "announce_webhook_url" {
  value     = discord_webhook.announce_hook.url
  sensitive = true
}

# --- role assignment (only if test_user_id is set) --------------------------

resource "discord_role_assignment" "make_user_mod" {
  count    = var.test_user_id == "" ? 0 : 1
  guild_id = var.guild_id
  user_id  = var.test_user_id
  role_id  = discord_role.moderators.id
}
