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
Check out a clean branch from the latest `main`:
```bash
git checkout main
git pull origin main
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
# Backend unit & race tests
cd backend && go test -v -race ./...

# Frontend Playwright E2E tests
cd frontend && npx playwright test
```

### Step 4: Documentation Synchronization
Never close or merge a branch without updating:
1. Master task tracker in `TASKS.md`
2. Architectural docs in `docs/` (e.g. `docs/04_FRONTEND_STRUCTURE.md`)

### Step 5: Clean Merge Protocol
Once manual UAT and automated tests succeed:
```bash
git checkout main
git merge --no-ff feat/<module-name>
git push origin main
```
