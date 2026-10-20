# 🚀 Invostar — Local Development, Operations & Production Deployment Runbook

This guide contains everything required to configure, run, debug, seed, and deploy the **Invostar** ecosystem across local workstations and production environments.

---

## 1. Prerequisites

Ensure the following tools are installed on your workstation:
- **Docker & Docker Compose** (v24.0+ recommended)
- **Go** (v1.22+)
- **Node.js** (v20+ LTS) and **pnpm** or **npm**
- **GNU Make**
- **golang-migrate** CLI (optional for direct CLI migrations, also bundled in Docker)

---

## 2. Quickstart with Docker Compose

The fastest way to spin up the entire ecosystem (PostgreSQL, Redis, Go API, and Nuxt 3 frontend):

```bash
# 1. Clone or navigate to the workspace repository
cd invostar

# 2. Copy the sample environment file
cp .env.example .env

# 3. Spin up all containers in development mode
docker compose up -d

# 4. Apply database migrations and seed demo data
make migrate-up
make seed
```

### Active Service Ports:
| Service | URL / Port | Purpose |
| :--- | :--- | :--- |
| **Nuxt 3 Frontend** | `http://localhost:3000` | Web UI & Fullscreen POS Billing Counter |
| **Go Backend API** | `http://localhost:8080` | REST API & WebSocket server |
| **PostgreSQL 16** | `localhost:5432` | Primary database (`invostar_db`) |
| **Redis 7** | `localhost:6379` | Real-time Pub/Sub & session cache |

---

## 3. Native Local Development (Fast Live Reload)

For active coding with hot-module replacement and instant Go builds:

### 3.1 Start Backing Services (DB & Cache)
```bash
docker compose up -d postgres redis
```

### 3.2 Run Go Backend
```bash
cd backend
# Run with automatic reload (install 'air' if not present: go install github.com/air-verse/air@latest)
air
# Or standard go run:
go run cmd/api/main.go
```
The API server starts on `http://localhost:8080`.

### 3.3 Run Nuxt.js 3 Frontend
```bash
cd frontend
pnpm install
pnpm dev
```
The client application starts on `http://localhost:3000`.

---

## 4. Environment Variables (`.env.example`)

```ini
# Application General
APP_ENV=development
APP_PORT=8080
APP_SECRET=super-secret-invostar-jwt-key-change-in-production

# PostgreSQL Database
DB_HOST=localhost
DB_PORT=5432
DB_USER=invostar_user
DB_PASSWORD=invostar_password
DB_NAME=invostar_db
DB_SSLMODE=disable

# Redis
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=

# Frontend URLs (for CORS)
CORS_ALLOWED_ORIGINS=http://localhost:3000,http://127.0.0.1:3000

# Default Organization & Seed Settings
DEFAULT_ORG_NAME="Invostar Retail Group"
DEFAULT_CURRENCY=USD
```

---

## 5. Standard Makefile Targets

A `Makefile` is provided in the repository root to streamline daily development and production orchestration:

```bash
# Production Orchestration
make prod-build        # Build production Docker containers (Frontend SSR & Go Gateway)
make prod-up           # Start production stack (Nginx, SSR, API, PostgreSQL, Redis)
make prod-down         # Stop production stack
make prod-logs         # Follow production container logs
make prod-migrate      # Apply migrations in production environment
make prod-seed         # Seed Tier 1 master system roles and permissions

# Local Development & Infrastructure
make dev-infra         # Start PostgreSQL 16 & Redis 7 containers
make dev-infra-down    # Stop infrastructure containers
make dev-backend       # Run Go API Gateway locally
make dev-frontend      # Run Nuxt 3 dev server locally

# Database Migrations & Seeders
make migrate-up        # Apply all pending schema migrations
make migrate-down      # Rollback last migration step
make migrate-create    # Create new up/down migration pair (name=...)
make seed-system       # Seed Tier 1: Master system permissions & roles
make seed-essential    # Seed Tier 2: Essential Onboarding (Org, Branch, Warehouse)
make seed-demo         # Seed Tier 3: Demo Retail Catalog & Barcodes
make seed              # Run all seed tiers sequentially

# Quality Assurance & Testing
make test              # Run backend and frontend test suites
make test-backend      # Run Go tests with race detection
make test-frontend     # Run Nuxt 3 / Vitest unit tests
make lint              # Lint Go and TypeScript codebases
```

---

## 6. Seeded Demo Accounts & Credentials

Running `make seed` prepares a pre-configured multi-store retail company:

- **Organization:** `Invostar Flagship Retail (Code: INVO-01)`
- **Stores / Branches:**
  - `Downtown Store (Branch Code: BR-DT01, Register: REG-01)`
  - `Suburban Warehouse (Branch Code: WH-SUB01)`
- **Default Cashier User:**
  - **Email:** `cashier@invostar.local`
  - **Password:** `Cashier@123`
- **Default Admin / Store Manager:**
  - **Email:** `manager@invostar.local`
  - **Password:** `Manager@123`
- **Sample Barcodes for POS Testing:**
  - `890103001245` $\rightarrow$ Classic Cotton T-Shirt (Size: L, \$24.99)
  - `890103001246` $\rightarrow$ Classic Cotton T-Shirt (Size: XL, \$24.99)
  - `890204005678` $\rightarrow$ Slim Denim Jeans (Size: 32, \$49.99)
  - `890305009012` $\rightarrow$ Organic Roast Coffee Beans 500g (\$14.50)

---

## 7. Production Deployment & Container Orchestration

> [!IMPORTANT]
> For the comprehensive, end-to-end production operational guide including Linux host hardening, kernel network tuning, Let's Encrypt SSL/TLS, automated zero-downtime rolling updates, and incident playbooks, refer to **[DEPLOYMENT.md](../DEPLOYMENT.md)** in the repository root.

Invostar supports multiple production deployment topologies depending on company size and infrastructure constraints:

```mermaid
graph TD
    Internet["Public Traffic / POS Registers / Branch Stores"] --> ReverseProxy["Edge Reverse Proxy (Nginx / Caddy / Cloudflare)"]
    
    subgraph DMZ ["Internal Production Network"]
        ReverseProxy -->|HTTPS / WSS| Gateway["Go API Gateway (Port 8080)"]
        ReverseProxy -->|Static / SSR| Frontend["Nuxt 3 SSR (Port 3000)"]
        
        Gateway --> AuthSvc["Auth & Security Service"]
        Gateway --> POSSvc["POS & Billing Service"]
        Gateway --> InventorySvc["Inventory Service"]
        Gateway --> LedgerSvc["Accounting Ledger Service"]
        Gateway --> CommsSvc["WhatsApp & Chat Service"]
        
        AuthSvc & POSSvc & InventorySvc & LedgerSvc & CommsSvc --> PostgresCluster[("PostgreSQL 16 Primary + Replicas")]
        AuthSvc & POSSvc & InventorySvc & CommsSvc --> RedisCluster[("Redis 7+ Cluster / Sentinel")]
    end
```

### 7.1 Production Deployment Procedure
1. **Host Server Preparation:**
   - Ubuntu 22.04 LTS / Debian 12 with Docker Engine & Docker Compose v2.
   - 4 vCPU, 8 GB RAM minimum recommended for 5–20 concurrent store locations.
2. **Environment Configuration:**
   - Copy `.env.example` to `.env.production` and populate production credentials:
     - Generate secure master encryption key: `openssl rand -base64 32` $\rightarrow$ `APP_KEY`.
     - Generate secure JWT private/public keys.
     - Set `APP_ENV=production`, `DB_SSLMODE=verify-full`.
3. **Automated Migration & Launch:**
   ```bash
   # Pull latest production images
   docker compose -f docker/docker-compose.prod.yml pull
   
   # Apply database migrations
   docker compose -f docker/docker-compose.prod.yml run --rm backend-migrate
   
   # Launch production services in background
   docker compose -f docker/docker-compose.prod.yml up -d
   ```
4. **Zero-Downtime Rolling Updates:**
   - Stateless microservice containers use Docker health checks (`HEALTHCHECK CMD curl -f http://localhost:8080/health || exit 1`).
   - The deployment pipeline launches new container replicas, verifies healthy status, shifts traffic on the reverse proxy, and gracefully terminates old containers.
5. **Database Backup Automation:**
   - Automated daily cron task executing `pg_dump -Fc` with encrypted off-site cloud storage backup (AWS S3 / Cloudflare R2).

---

## 8. Disaster Recovery, Point-in-Time Recovery (PITR) & Backups

For commercial deployments where transaction loss is unacceptable, Invostar implements a comprehensive Disaster Recovery (DR) and continuous archiving architecture:

```mermaid
graph TD
    PrimaryDB[("PostgreSQL 16 Primary")] -->|Continuous WAL Archiving (60s)| S3Bucket[("Off-Site Storage (S3 / MinIO / R2)")]
    PrimaryDB -->|Nightly Full Backup (02:00 UTC)| S3Bucket
    
    subgraph DisasterRecoveryScenario ["Disaster Recovery / Restoration Workflow"]
        TargetTime["Target Incident Time (e.g., 14:32:10 UTC)"] --> PITRRestore["pgBackRest Restore (Target Time)"]
        S3Bucket -->|Base Backup + WAL Playback| PITRRestore
        PITRRestore --> StandbyDB[("Restored Consistent PostgreSQL Cluster")]
    end
```

### 8.1 Continuous WAL Archiving & Cold Backups
1. **Continuous Write-Ahead Log (WAL) Streaming:**
   - Utilizing `pgBackRest` or native PostgreSQL `archive_command`, WAL segments are uploaded to an S3-compatible bucket within 60 seconds of generation.
   - Enables a **Recovery Point Objective (RPO) $\le 60$ seconds**.
2. **Nightly Full Physical Backups:**
   - Automated execution at 02:00 UTC with `zstd` compression and AES-256 client-side encryption.
   - Retained for 30 daily snapshots, 12 monthly archives, and 7 annual fiscal closing backups.

### 8.2 Point-in-Time Recovery (PITR) Runbook
In the event of operator error (e.g., accidental table truncate) or hardware disaster, restore the database to any specific second:

```bash
# 1. Stop active database services
docker compose -f docker/docker-compose.prod.yml stop postgres

# 2. Trigger pgBackRest PITR restore to target timestamp
pgbackrest --stanza=invostar \
  --type=time \
  --target="2026-10-15 14:32:10" \
  --target-action=promote restore

# 3. Restart database container and verify consistency
docker compose -f docker/docker-compose.prod.yml up -d postgres
```

### 8.3 Multi-Tenant Data Export & Import Tool
For enterprise tenant migrations, compliance data takeout, or moving an organization from shared SaaS to a private dedicated instance:
```bash
# Export single tenant data bundle (AES-256 encrypted)
invostar-cli tenant export --org-id="a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11" --out="./tenant_backup.invox"

# Import tenant data into new database cluster with zero ID collisions
invostar-cli tenant import --file="./tenant_backup.invox" --target-org="Acme Supermarkets"
```


