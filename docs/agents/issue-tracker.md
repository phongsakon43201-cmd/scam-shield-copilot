# Issue Tracker (Local Markdown)

This repository tracks Wayfinder maps, decision tickets, specs, and implementation tickets in local Markdown under `.scratch/<feature>/`.

## Directory layout

- `.scratch/<feature>/map.md` — Wayfinder map (`Destination`, `Notes`, `Decisions so far`, `Not yet specified`, `Out of scope`).
- `.scratch/<feature>/tickets/<slug>.md` — Individual decision or implementation tickets.
- `.scratch/<feature>/spec.md` — Formal specification synthesized via `to-spec`.

## Wayfinding operations

- **Map:** `.scratch/<feature>/map.md` (one map per feature/effort).
- **Tickets:** `.scratch/<feature>/tickets/<slug>.md` with frontmatter/sections (`Status: open | closed`, `Type: wayfinder:grilling | wayfinder:research | wayfinder:prototype | wayfinder:task`, `Blocked by: ...`, `Question`, `Decision`).
- **Frontier:** Open tickets whose `Blocked by` list is empty or has all blockers `closed`.
- **Closing a ticket:** Record the decision and rationale in the ticket file, set `Status: closed`, and add a one-line gist + link under `## Decisions so far` in `map.md`.
