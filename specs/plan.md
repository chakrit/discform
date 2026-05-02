# discform plan

Living plan for a private OpenTofu provider managing a single Discord guild.
Discord's REST API is documented at <https://discord.com/developers/docs>.
This file specs only what's *ours*: scope, decisions, non-obvious mappings.

## Guiding principle

**Do the simple thing where possible.** When simple isn't achievable, step
back and reconsider at a higher level — usually the abstraction or scope is
wrong, not the implementation. Applies everywhere: resource shapes, deps,
error handling, retry logic, state mapping. If a feature needs clever code,
question whether the feature is right first.

## Scope

### In scope

| Resource                     | Discord endpoint                     | Notes                  |
| ---------------------------- | ------------------------------------ | ---------------------- |
| `discform_text_channel`      | `/guilds/{id}/channels` (type=0)     |                        |
| `discform_voice_channel`     | `/guilds/{id}/channels` (type=2)     | + bitrate, user_limit  |
| `discform_category`          | `/guilds/{id}/channels` (type=4)     | parent for channels    |
| `discform_channel_overwrite` | `/channels/{id}/permissions/{ovid}`  | per-channel allow/deny |
| `discform_webhook`           | `/channels/{id}/webhooks`            | URL exposed sensitive  |
| `discform_role`              | `/guilds/{id}/roles`                 | position via ADR 0002  |
| `discform_role_assignment`   | `/guilds/{id}/members/{u}/roles/{r}` | TF-managed             |

### Deferred (separate plan when needed)

Threads, guild settings, emoji, stickers, slash commands, auto-mod rules,
scheduled events, data sources (`discform_guild`, `discform_role`, etc.).

### Out of scope

Anything requiring the gateway (websocket) connection — message sending,
presence, voice. Provider is REST-only.

## Cross-cutting decisions

| Topic           | Decision                                                          |
| --------------- | ----------------------------------------------------------------- |
| Threads         | Out of scope. Bot/users own these at runtime.                     |
| Webhook URLs    | Exposed as `sensitive = true` output (`url` attribute).           |
| Role assignment | TF-managed. Drift triggers re-apply.                              |
| Position order  | See `decisions/0002-position-reordering.md`.                      |
| Rate limiting   | Day one. Simplest possible: on 429, sleep `Retry-After`, retry.   |
|                 | No bucket tracking. Revisit if it becomes painful.                |
| Drift detection | Full read-back every plan. Accuracy over speed.                   |
| Import          | Yes, added per-resource as each is implemented.                   |
| Doc style       | This `plan.md` is living. ADRs in `decisions/` for argued history.|

## Resource implementation order

Suggested sequence — each builds on the previous:

1. `discform_role` (no deps, exercises full ProviderServer surface first)
2. `discform_category` (parent for channels)
3. `discform_text_channel` (already partially scaffolded)
4. `discform_voice_channel` (variation of text)
5. `discform_channel_overwrite` (depends on channel existing)
6. `discform_role_assignment` (depends on role + member)
7. `discform_webhook` (independent, last)

## Non-obvious mappings

Captured here only when Discord's JSON shape doesn't map 1:1 to a clean TF
resource. Empty for now — populate as we hit them during implementation.
