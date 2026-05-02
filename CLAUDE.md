# PRODIGY9 Coding School

This project's AI coding environment is managed by [ACE](https://github.com/prod9/ace).
Run `ace` to start a coding session. Run `ace setup` if not yet configured.

Skills and conventions are provided by the **PRODIGY9 Coding School** school and are symlinked into
`.claude/skills/`. Skill edits go through symlinks into the school clone — propose
changes back to the school repo when ready. Run `ace config` or `ace paths` to debug
configuration issues.

## Project philosophy

**Do the simple thing where possible.** When simple isn't achievable, step back and
look at the problem from a higher level — usually means the abstraction or the scope
is wrong, not that the implementation needs to be more complex. Applies to code, to
specs, to deps, to tooling. See `specs/plan.md` for how this shapes resource design.
