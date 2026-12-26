---
name: invostar-git-workflow
description: >-
  Standardized Git branching, commit conventions, branch lifecycle, and repository
  management runbook for Invostar feature implementations. Use when starting a new
  feature, switching branches, creating conventional commits, or preparing for merges.
---

# Invostar Git Workflow & Branch Management Skill

This skill enforces strict version control hygiene and branch isolation for the Invostar project.

---

## 1. Branch Naming Conventions

All branches must adhere strictly to the prefix standards:

- **Feature Work:** `feat/<group>-<feature-description>`
  - Examples: `feat/auth-screens`, `feat/settings-rbac`, `feat/crm-module`, `feat/billing-invoices`
- **Bug Fixes:** `fix/<issue-description>`
  - Examples: `fix/safari-dropdown-styling`, `fix/uom-seeder-schema`
- **Testing Suites:** `test/<test-scope>`
  - Examples: `test/playwright-auth`, `test/e2e-pos-flow`
- **Documentation:** `docs/<doc-subject>`
  - Examples: `docs/frontend-structure-update`, `docs/rbac-guide`

---

## 2. Feature Implementation Lifecycle

When developing any feature or module:

### Step 1: Branch Creation
Check out a clean branch from the latest `invostar-v2` (the default branch; there is no `main`):
```bash
git checkout invostar-v2
git pull origin invostar-v2
git checkout -b feat/<module-name>
```

### Step 2: Incremental & Atomic Commits
Follow the **Conventional Commits** specification:
```text
<type>(<scope>): <short imperative summary>

[optional body explaining non-obvious rationale]
```

**Types:**
- `feat`: New feature, page, or API endpoint
- `fix`: Bug fix
- `test`: Adding or updating Playwright / Vitest / Go tests
- `docs`: Documentation updates in `docs/` or `TASKS.md`
- `refactor`: Code change that neither fixes a bug nor adds a feature
- `style`: Visual styling, layout, or design system tokens

### Step 3: Verification & Test Execution
Before merging any feature branch, all automated suites must pass:
```bash
# Backend unit & race tests (watch for SKIPped Postgres integration tests)
cd backend && go test -v -race ./...

# Frontend unit tests, then Playwright E2E
cd frontend && npm run test:unit
cd frontend && npm run test:e2e
```
See `invostar-testing` for what a green run does and does not prove.

### Step 4: Documentation Synchronization
Never close or merge a branch without updating:
1. `TASKS.md` (group tracker) and `PROJECT_STATE.md` (check off / add backlog items, correct the CRUD matrix and stub lists; this file is the live status, `TASKS.md` alone is stale)
2. Architectural docs in `docs/` (e.g. `docs/04_FRONTEND_STRUCTURE.md`, `docs/06_DATABASE.md` for schema changes)

### Step 5: Clean Merge Protocol
Once manual UAT and automated tests succeed, the **user** decides to merge:
```bash
git checkout invostar-v2
git merge --no-ff feat/<module-name>
git push origin invostar-v2
```

## 3. Agent safety rules (override anything above)

- **Never commit, merge, push, rebase or delete branches unless the user asks for that action in this conversation.** Approval for one commit is not approval for the next.
- Never push to or commit directly on `invostar-v2`; branch first.
- Stage specific files by name; never `git add -A` (avoid `.env`, `frontend/test-results/`, `backend/bin/`, `node_modules`).
- Commit messages follow Conventional Commits above; include scope (`feat(billing): …`).
- Do not use `--no-verify`, force-push, or `reset --hard` without explicit instruction.
