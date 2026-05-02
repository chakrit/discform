# 0002 — Position reordering for roles and channels

Date: 2026-05-02
Status: Accepted

## Context

Discord roles and channels both have a `position` integer that defines their
display order. Positions are dense within their scope:

- Roles — global within the guild.
- Channels — global within the guild for top-level, per-category for nested.

Changing one resource's position implicitly shifts others. Discord exposes
two ways to update positions:

- **Per-resource PATCH** — `PATCH /guilds/{id}/roles/{rid}` with `{position: N}`.
  Discord renumbers neighbors automatically. Cheap to call but produces
  cascading state drift: TF sees other resources' positions changed and
  queues more updates next plan.
- **Bulk PATCH** — `PATCH /guilds/{id}/roles` with `[{id, position}, ...]`.
  Atomic, accepts the full ordered list, no cascading drift.

Most existing TF Discord providers use per-resource PATCH and either
(a) accept the drift thrash, or (b) try to suppress drift with `ignore_changes`,
which then makes intentional reorders silent. Neither is acceptable.

## Decision

Use the **bulk PATCH endpoint** for all position changes. Position is a
required attribute on each resource, but the actual HTTP call to set
positions happens at the guild level, not per-resource.

Implementation shape:

- Each resource (`discform_role`, `discform_category`, `discform_text_channel`,
  `discform_voice_channel`) declares its `position` in its schema as
  required.
- During `ApplyResourceChange` the provider does NOT call the per-resource
  position endpoint. It only sets non-position fields.
- After all resource ops in a plan complete, a single bulk PATCH per
  scope (guild-level for roles, guild-level + per-category for channels)
  reconciles positions to match the declared TF state.

OpenTofu doesn't have a native "post-apply guild-level reconciliation" hook.
Two options for triggering bulk PATCH:

- **A.** Trigger bulk PATCH inside every `ApplyResourceChange` for any
  position-bearing resource, using the *full* current declared state read
  from the in-memory provider cache. First call does the work, subsequent
  calls within the same apply are no-ops (positions already correct).
- **B.** A synthetic resource (e.g. `discform_guild_layout`) that depends
  on every position-bearing resource and owns the reconciliation in its
  own apply. Explicit but adds boilerplate to every TF config.

Lean **A** for simplicity (per project philosophy). Revisit if A causes
ordering races during parallel applies — at that point B becomes warranted.

## Consequences

- Position drift is fully detected (full read-back, see `plan.md`) and
  reconciled in one atomic call per scope per apply.
- Each apply may issue one extra PATCH per scope even when only non-position
  fields changed. Acceptable cost; bulk endpoint is cheap.
- The provider must read the full current ordering before issuing bulk
  PATCH so unmanaged-by-TF resources retain their positions. (Discord's
  bulk endpoint accepts a partial list, but partial updates risk shifting
  unmanaged resources unpredictably — send the full list always.)
- If the user has roles/channels NOT managed by TF, they're included in
  the bulk PATCH at their current positions. Provider treats them as
  read-only neighbors.
