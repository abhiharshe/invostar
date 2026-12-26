# Invostar: Claude Code entry point

Read `AGENTS.md` first (mission, brand/design invariants, architecture invariants, coding standards, doc map). It is the source of truth; this file only adds how to work here.

## Orientation order
1. `AGENTS.md`: non-negotiable rules.
2. `PROJECT_STATE.md`: **live status** (stubs, gaps, backlog, open decisions). `TASKS.md` is a coarse tracker and overstates completion; trust PROJECT_STATE and the code.
3. `docs/00_INDEX.md` → the doc for the area you are touching.

## Skills (in `.claude/skills/`; real files, no symlinks; add new skills here)
Load the matching skill **before** writing code in that area:
- `invostar-architecture`: what the system really is (modular monolith), where code goes
- `invostar-backend-module`: recipe + pitfalls for any Go endpoint
- `invostar-database-pgx`: SQL, tenancy, locking, migrations
- `invostar-rbac`: permissions end to end (and current enforcement gaps)
- `invostar-accounting-ledger`: journals, the single chart of accounts, period close
- `invostar-b2b-procurement`: quotes/invoices/PO/GRN/3-way match/landed cost
- `invostar-pos-barcode`: POS counter, scanner wedge, hotkeys, ESC/POS
- `invostar-frontend-ui`: design tokens, spacing/typography/icon rules, Base* components
- `invostar-testing`: commands and what a green run really proves
- `invostar-git-workflow`: branches, commits, docs sync, agent git safety rules
- `karpathy-guidelines`: general behavior (state assumptions, simplicity, surgical diffs, verifiable goals). Applies to all work. Where it conflicts with an Invostar invariant, the invariant wins: e.g. "no error handling for impossible scenarios" never excuses an unchecked error in a money, stock, journal or tenant-isolation path.

## Working agreements
- Do not commit, merge, or push unless asked. Do not work directly on `invostar-v2` (the default branch; there is no `main`).
- Do not expand scope (e.g. fix unrelated gaps) without saying so; list what you noticed instead.
- Skills describe the code as verified at write time. If a skill and the code disagree, trust the code, tell the user, and propose the skill fix.
- Report test results faithfully, including skipped Postgres integration tests.
- After a change, update `PROJECT_STATE.md` / `TASKS.md` / `docs/` as `invostar-git-workflow` says.