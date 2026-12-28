# 🌐 Invostar — Enterprise Production Deployment & Operations Guide

This document is the definitive operational blueprint for deploying, securing, scaling, and maintaining the **Invostar** ERP and High-Speed Point of Sale (POS) ecosystem in production environments.

---

## 1. System Architecture & Deployment Topologies

Invostar provides a modular architecture with three production deployment topologies based on transaction volume, store count, and reliability requirements:

```mermaid
graph TD
    subgraph Clients ["Client Ingress Layer"]
        POSRegisters["Store POS Terminals (USB / BT Scanners + ESC/POS)"]
        Backoffice["Backoffice & Warehouse Web Desktops"]
        MobileUsers["Branch Supervisors & Mobile Managers"]
    end

    subgraph Edge ["Edge & Security Boundary"]
        Cloudflare["Cloudflare / CDN Edge (WAF + DDoS Mitigation)"]
        ReverseProxy["Nginx / Caddy Edge Proxy (TLS 1.3 Termination & Rate Limiting)"]
    end

    subgraph AppCluster ["Stateless Application Tier"]
        NuxtSSR["Nuxt 3 SSR Frontend (Node.js 20 Cluster - Port 3000)"]
        GoGateway["Go API Gateway & Microservices (Port 8080)"]
    end

    subgraph StateAndCache ["Stateful Persistence & Real-Time Broker"]
        PostgresCluster[("PostgreSQL 16 Primary + Streaming Replicas")]
        RedisCluster[("Redis 7+ Cluster (Pub/Sub, Rate Limiting & Sessions)")]
        S3Storage[("Off-Site Encrypted Storage (AWS S3 / Cloudflare R2)")]
    end

    Clients --> Cloudflare
    Cloudflare --> ReverseProxy
    ReverseProxy -->|HTTP/2 & HTTPS| NuxtSSR
    ReverseProxy -->|REST API & WebSockets| GoGateway
    GoGateway --> PostgresCluster
    GoGateway --> RedisCluster
    PostgresCluster -->|Continuous WAL Archiving & Daily Backups| S3Storage
```

### Topology A: Single-Host Containerized Deployment (Recommended for 1–15 Stores)
- **Use Case:** Single or multi-branch retail operations with up to 50 concurrent POS registers and 250,000 daily line items.
- **Components:** All services (Nginx, Nuxt 3 SSR, Go API Gateway, PostgreSQL 16, Redis 7) orchestrated via `docker compose -f docker/docker-compose.prod.yml` on a single dedicated Linux VM.
- **Storage:** NVMe SSD with persistent Docker volumes and automated off-site S3 backups.

### Topology B: High-Availability Distributed Cloud (Enterprise / 15+ Stores)
- **Use Case:** Large retail chains, hypermarkets, and multi-warehouse distribution networks.
- **Components:**
  - **Managed Database:** AWS RDS PostgreSQL / Google Cloud SQL with Multi-AZ automated failover and read replicas.
  - **Managed Cache:** AWS ElastiCache / Redis Enterprise Cluster with automatic Sentinel failover.
  - **Stateless App Nodes:** Containerized Go Gateway and Nuxt 3 SSR running across autoscaling container clusters (ECS, Kubernetes, or Nomad) behind an Application Load Balancer.
  - **Object Storage:** AWS S3 / Cloudflare R2 for continuous WAL segment archiving and tenant backups.

### Topology C: Hybrid Multi-Location Store Deployment (Edge POS Survivability)
- **Use Case:** High-volume flagship stores that require continuous checkout capability even during ISP / WAN network outages.
- **Components:** Central Cloud ERP for master catalog, ledger, and consolidation; on-premise localized store edge gateway syncing transactions asynchronously back to cloud when WAN connectivity is restored.

---

## 2. Hardware Sizing & Capacity Planning

| Metric / Resource | Small Tier (1–3 Stores) | Standard Tier (4–15 Stores) | Enterprise Tier (16–100+ Stores) |
| :--- | :--- | :--- | :--- |
| **Concurrent POS Registers** | 1 – 10 registers | 11 – 50 registers | 51 – 500+ registers |
| **Daily Invoices / Orders** | Up to 5,000 | 5,000 – 50,000 | 50,000 – 1,000,000+ |
| **Recommended CPU** | 4 vCPU (x86_64 or ARM64) | 8 vCPU | 16+ vCPU (Clustered) |
| **Recommended RAM** | 8 GB ECC RAM | 16 – 32 GB ECC RAM | 64+ GB ECC RAM |
| **Storage Technology** | 100 GB NVMe SSD | 500 GB NVMe SSD (PCIe Gen4) | Clustered NVMe (RAID 10 / EBS io2) |
| **Storage IOPS** | $\ge 3,000$ IOPS | $\ge 10,000$ IOPS | $\ge 30,000$ IOPS |
| **Network Bandwidth** | 100 Mbps burstable | 1 Gbps dedicated | 10 Gbps redundant uplink |
| **Supported Host OS** | Ubuntu 22.04/24.04 LTS, Debian 12, Rocky Linux 9 |

---

## 3. Host Server Preparation & Security Hardening

Execute the following hardening procedures on a clean Ubuntu 22.04/24.04 LTS server before deploying application components:

### 3.1 Create Dedicated Unprivileged System User
```bash
# 1. Create system group and user
sudo groupadd --system invostar
sudo useradd --system -g invostar -m -s /bin/bash invostar

# 2. Add user to docker group
sudo usermod -aG docker invostar
```

### 3.2 Linux Kernel & Network Tuning (`/etc/sysctl.d/99-invostar.conf`)
High-speed POS checkouts and WebSocket synchronization require optimized network buffers and file descriptors:

```ini
# /etc/sysctl.d/99-invostar.conf
fs.file-max = 2097152
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 16384
net.ipv4.tcp_max_syn_backlog = 8192
net.ipv4.tcp_rmem = 4096 87380 16777216
net.ipv4.tcp_wmem = 4096 65536 16777216
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_fin_timeout = 15
vm.swappiness = 10
vm.overcommit_memory = 1
```
Apply settings immediately:
```bash
sudo sysctl --system
```

Increase limits in `/etc/security/limits.d/invostar.conf`:
```ini
invostar    soft    nofile    65536
invostar    hard    nofile    65536
invostar    soft    nproc     32768
invostar    hard    nproc     32768
```

### 3.3 Firewall Configuration (UFW)
Only expose ports 80 (HTTP), 443 (HTTPS), and SSH:
```bash
sudo ufw default deny incoming
sudo ufw default allow outgoing
sudo ufw allow 22/tcp comment 'SSH'
sudo ufw allow 80/tcp comment 'HTTP Let's Encrypt'
sudo ufw allow 443/tcp comment 'HTTPS Production Ingress'
sudo ufw enable
```

### 3.4 Install Docker Engine & Docker Compose Plugin
```bash
# Remove outdated packages
sudo apt-get remove -y docker docker-engine docker.io containerd runc

# Setup official Docker repository
sudo apt-get update
sudo apt-get install -y ca-certificates curl gnupg lsb-release
sudo install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
sudo chmod a+r /etc/apt/keyrings/docker.gpg

echo \
  "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu \
  $(lsb_release -cs) stable" | sudo tee /etc/apt/sources.list.d/docker.list > /dev/null

sudo apt-get update
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
```

---

## 4. Production Secrets & Environment Blueprint

Generate cryptographically secure tokens and configure `.env.production`. **Never commit production `.env` files to source control.**

### 4.1 Generate Cryptographic Keys
```bash
# 1. Master AES-256-GCM Encryption Key (for credentials, payment tokens at rest)
openssl rand -base64 32

# 2. JWT Access Token Signing Secret
openssl rand -base64 48

# 3. JWT Refresh Token Signing Secret
openssl rand -base64 48

# 4. PostgreSQL & Redis Secure Passwords
openssl rand -hex 24
```

### 4.2 Production Environment File Template (`.env.production`)
Create `/opt/invostar/.env`:

```ini
# ==============================================================================
# INVOSTAR PRODUCTION ENVIRONMENT CONFIGURATION
# Location: /opt/invostar/.env
# ==============================================================================

# Application General
APP_NAME=Invostar
APP_ENV=production
APP_DEBUG=false
APP_HOST=0.0.0.0
APP_PORT=8080
APP_URL=https://erp.yourdomain.com

# Master 32-byte Encryption Key (AES-256-GCM)
APP_KEY=REPLACE_WITH_OPENSSL_GENERATED_32_BYTE_BASE64_KEY

# JWT Authentication
JWT_SECRET=REPLACE_WITH_OPENSSL_GENERATED_JWT_SECRET
JWT_REFRESH_SECRET=REPLACE_WITH_OPENSSL_GENERATED_REFRESH_SECRET
JWT_EXPIRATION_MINUTES=15
JWT_REFRESH_EXPIRATION_DAYS=7
JWT_ISSUER=invostar-auth-service
JWT_AUDIENCE=invostar-clients

# Security Policies
SINGLE_DEVICE_SESSION_ENFORCED=true
LOGIN_MAX_FAILED_ATTEMPTS=5
LOGIN_LOCKOUT_MINUTES=15

# PostgreSQL 16 Connection
DB_HOST=postgres
DB_PORT=5432
DB_USER=invostar_prod
DB_PASSWORD=REPLACE_WITH_SECURE_POSTGRES_PASSWORD
DB_NAME=invostar_production
DB_SSLMODE=disable
DB_MAX_CONNS=50
DB_MIN_CONNS=10
DB_MAX_CONN_LIFETIME_MINUTES=60
DB_MAX_CONN_IDLE_TIME_MINUTES=15

# Connection string for migrations
DATABASE_URL=postgres://invostar_prod:REPLACE_WITH_SECURE_POSTGRES_PASSWORD@postgres:5432/invostar_production?sslmode=disable

# Redis 7 Cache & Session Store
REDIS_HOST=redis
REDIS_PORT=6379
REDIS_PASSWORD=REPLACE_WITH_SECURE_REDIS_PASSWORD
REDIS_DB=0
REDIS_URL=redis://:REPLACE_WITH_SECURE_REDIS_PASSWORD@redis:6379/0

# Rate Limiting
RATE_LIMIT_GLOBAL_RPS=100
RATE_LIMIT_LOGIN_RPM=5
RATE_LIMIT_POS_BURST_RPM=300

# CORS Whitelist (Comma-separated exact origins)
CORS_ALLOWED_ORIGINS=https://erp.yourdomain.com,https://pos.yourdomain.com

# Frontend Runtime
FRONTEND_PORT=3000
NUXT_PUBLIC_API_BASE=https://erp.yourdomain.com/api/v1
NUXT_PUBLIC_WS_BASE=wss://erp.yourdomain.com/api/v1/collaboration/ws
NUXT_PUBLIC_APP_NAME="Invostar ERP & POS"
NUXT_PUBLIC_APP_VERSION="1.0.0"

# WhatsApp Cloud API (Optional)
WHATSAPP_API_URL=https://graph.facebook.com/v19.0
WHATSAPP_PHONE_NUMBER_ID=your_meta_phone_number_id
WHATSAPP_ACCESS_TOKEN=your_meta_system_user_access_token
WHATSAPP_WEBHOOK_VERIFY_TOKEN=your_custom_webhook_secret_key

# Payment Processing
PAYMENT_MOCK_MODE=false
```

Lock down file permissions immediately:
```bash
chmod 600 /opt/invostar/.env
chown invostar:invostar /opt/invostar/.env
```

---

## 5. Step-by-Step Production Deployment

### 5.1 Clone Repository and Prepare Directories
```bash
# Switch to dedicated user
sudo su - invostar

# Clone codebase into target directory
git clone https://github.com/your-org/invostar.git /opt/invostar
cd /opt/invostar

# Setup production .env
cp /path/to/secured/.env /opt/invostar/.env
```

### 5.2 Build Container Images
Use the root `Makefile` or Docker Compose directly to build optimized multi-stage images:

```bash
make prod-build
```

### 5.3 Database Provisioning & Schema Migrations
1. **Start Backing Services (PostgreSQL & Redis):**
   ```bash
   docker compose -f docker/docker-compose.prod.yml up -d postgres redis
   ```
2. **Verify Database Health:**
   ```bash
   docker compose -f docker/docker-compose.prod.yml ps
   # Wait until postgres status displays: (healthy)
   ```
3. **Execute All Database Migrations:**
   ```bash
   make prod-migrate
   ```
4. **Seed System Master Roles & Permissions (Tier 1):**
   ```bash
   make prod-seed
   ```
   > **Note on Initial Onboarding:**
   > In a clean production environment, do **not** run `seed-demo`. The first administrator logs into the web application at `https://erp.yourdomain.com/onboarding` to configure their legal company name, fiscal year, tax configuration, base branch, and master SuperAdmin password.

### 5.4 Launch Complete Production Stack
```bash
make prod-up
```

Verify all 5 services are running healthy:
```bash
docker compose -f docker/docker-compose.prod.yml ps
```
Expected output:
```
NAME                IMAGE                COMMAND                  SERVICE         STATUS
invostar-backend    invostar-backend     "/app/bin/gateway"       backend         Up (healthy)
invostar-frontend   invostar-frontend    "node .output/server…"   frontend        Up (healthy)
invostar-postgres   postgres:16-alpine   "postgres -c archive…"   postgres        Up (healthy)
invostar-proxy      nginx:alpine         "/docker-entrypoint.…"   nginx           Up
invostar-redis      redis:7-alpine       "redis-server --appe…"   redis           Up (healthy)
```

---

## 6. Edge Reverse Proxy & SSL/TLS Configuration

### 6.1 Nginx Reverse Proxy Architecture
The production proxy in `docker/nginx/nginx.conf` handles SSL termination, static gzip compression, WebSocket proxying, and rate limiting:

```mermaid
graph LR
    User["HTTPS / WSS Request"] --> Port443["Nginx (Port 443)"]
    Port443 -->|/api/| Gateway["Go Gateway (:8080)"]
    Port443 -->|/api/v1/collaboration/ws| WSGateway["Go Gateway WS (:8080)"]
    Port443 -->|/| Nuxt["Nuxt 3 SSR (:3000)"]
```

### 6.2 Obtaining Let's Encrypt SSL/TLS Certificates
Using Certbot on the host:
```bash
sudo apt-get install -y certbot

# Obtain certificate using standalone challenge (temporarily stop proxy if using port 80)
sudo certbot certonly --standalone -d erp.yourdomain.com -d pos.yourdomain.com \
  --agree-tos --email admin@yourdomain.com --non-interactive

# Link certificates into nginx_ssl docker volume directory
sudo mkdir -p /var/lib/docker/volumes/invostar_nginx_ssl/_data
sudo cp /etc/letsencrypt/live/erp.yourdomain.com/fullchain.pem /var/lib/docker/volumes/invostar_nginx_ssl/_data/
sudo cp /etc/letsencrypt/live/erp.yourdomain.com/privkey.pem /var/lib/docker/volumes/invostar_nginx_ssl/_data/
```

### 6.3 Automated Renewal Cron Job
Add to `/etc/cron.d/certbot-renew`:
```cron
0 3 * * * root certbot renew --quiet --deploy-hook "docker exec invostar-proxy nginx -s reload"
```

---

## 7. Zero-Downtime Rolling Update Procedure

To update application code in production without dropping active cashier carts or open transactions:

```bash
#!/usr/bin/env bash
set -euo pipefail

cd /opt/invostar

echo "==> 1. Pulling latest code changes..."
git pull origin invostar-v2

echo "==> 2. Rebuilding frontend and backend containers..."
make prod-build

echo "==> 3. Running pending database migrations..."
make prod-migrate

echo "==> 4. Rolling restart of backend (graceful shutdown)..."
docker compose -f docker/docker-compose.prod.yml up -d --no-deps backend

echo "==> 5. Verifying backend healthcheck..."
until [ "$(docker inspect -f '{{.State.Health.Status}}' invostar-backend)" = "healthy" ]; do
    sleep 2
    echo "Waiting for backend healthcheck to pass..."
done

echo "==> 6. Rolling restart of frontend SSR..."
docker compose -f docker/docker-compose.prod.yml up -d --no-deps frontend

echo "==> 7. Reloading Nginx proxy..."
docker exec invostar-proxy nginx -s reload

echo "==> Deployment completed successfully with zero downtime!"
```

---

## 8. Backup Automation & Point-in-Time Recovery (PITR)

Invostar utilizes **continuous Write-Ahead Logging (WAL)** combined with nightly physical snapshots to deliver a **Recovery Point Objective (RPO) $\le 60$ seconds**.

### 8.1 Automated Nightly Snapshot Script (`/usr/local/bin/invostar-backup.sh`)
```bash
#!/usr/bin/env bash
set -euo pipefail

TIMESTAMP=$(date +"%Y%m%d_%H%M%S")
BACKUP_DIR="/var/backups/invostar"
S3_BUCKET="s3://your-company-backups/invostar/postgres"

mkdir -p "${BACKUP_DIR}"

echo "Starting logical database backup: ${TIMESTAMP}..."
docker exec invostar-postgres pg_dump -U invostar_prod -d invostar_production \
    -Fc -Z 6 -f "/tmp/backup_${TIMESTAMP}.dump"

docker cp invostar-postgres:"/tmp/backup_${TIMESTAMP}.dump" "${BACKUP_DIR}/backup_${TIMESTAMP}.dump"
docker exec invostar-postgres rm "/tmp/backup_${TIMESTAMP}.dump"

# Upload to off-site cloud storage (AWS S3 / Cloudflare R2)
aws s3 cp "${BACKUP_DIR}/backup_${TIMESTAMP}.dump" "${S3_BUCKET}/backup_${TIMESTAMP}.dump" \
    --storage-class STANDARD_IA

# Retention policy: Delete local dumps older than 14 days
find "${BACKUP_DIR}" -name "backup_*.dump" -mtime +14 -delete

echo "Backup completed and synced to S3."
```

Schedule in `crontab`:
```cron
0 2 * * * /usr/local/bin/invostar-backup.sh >> /var/log/invostar-backup.log 2>&1
```

### 8.2 Point-in-Time Recovery (PITR) Runbook
If an unintended database truncation or catastrophic event occurs at timestamp `2026-10-20 14:32:10 UTC`:

1. **Halt active traffic immediately:**
   ```bash
   docker compose -f docker/docker-compose.prod.yml stop backend frontend
   ```
2. **Execute PITR Restoration:**
   ```bash
   # Stop primary database
   docker compose -f docker/docker-compose.prod.yml stop postgres

   # Restore pgBackRest stanza to target second
   docker run --rm \
     -v invostar_postgres_data:/var/lib/postgresql/data \
     -v invostar_pgbackrest_repo:/var/lib/pgbackrest \
     pgbackrest/pgbackrest:latest \
     --stanza=invostar \
     --type=time \
     --target="2026-10-20 14:32:10" \
     --target-action=promote restore

   # Restart database
   docker compose -f docker/docker-compose.prod.yml up -d postgres
   ```
3. **Verify Database Consistency & Start Application:**
   ```bash
   docker compose -f docker/docker-compose.prod.yml up -d backend frontend
   ```

---

## 9. Observability, Telemetry & Logging

### 9.1 Structured JSON Logs
The Go API Gateway utilizes `log/slog` outputting structured JSON logs to `stdout`:
```json
{
  "time": "2026-10-20T14:35:00.123Z",
  "level": "INFO",
  "msg": "pos checkout processed",
  "trace_id": "c71a39f0-2f22-4981-9b1e-6eb6d3d4bb01",
  "org_id": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
  "branch_id": "f47ac10b-58cc-4372-a567-0e02b2c3d479",
  "invoice_no": "INV-2026-00412",
  "total": "149.50",
  "duration_ms": 14.2
}
```

### 9.2 Docker Container Log Rotation (`/etc/docker/daemon.json`)
Prevent containers from filling host disk space:
```json
{
  "log-driver": "json-file",
  "log-opts": {
    "max-size": "100m",
    "max-file": "5"
  }
}
```
Apply with `sudo systemctl restart docker`.

### 9.3 System Health Metrics
Scrape metrics with Prometheus:
- **API Health:** `GET https://erp.yourdomain.com/health` (Returns HTTP 200 `{"status":"ok"}`)
- **PostgreSQL Exporter:** Port `9187`
- **Redis Exporter:** Port `9121`
- **Node Exporter:** Port `9100`

---

## 10. Web POS Hardware Setup & Configuration

### 10.1 Barcode Scanners (USB / Bluetooth Wedge)
- Configure hardware barcode scanners in **HID Keyboard Wedge Mode** with suffix set to `CR` (`Enter` / ASCII 13).
- The Invostar frontend detects barcode streams arriving with $<40\text{ ms}$ interval and automatically parses the UPC/EAN/SKU into the cart without requiring cashier focus on the input box.

### 10.2 ESC/POS Thermal Receipt Printers (Network / USB)
- **Thermal Printer Standard:** 80mm ESC/POS (Epson, Star Micronics, Munbyn, Bixolon).
- **Network Interface:** Assign a static IP address to the printer (e.g., `192.168.1.200:9100`).
- **Configuration in App:** Go to **Settings $\rightarrow$ Hardware $\rightarrow$ Receipt Printers** and configure the ESC/POS printer IP and auto-cutter trigger.

---

## 11. Operational Runbooks & Troubleshooting

### Incident 1: Database Connection Pool Starvation (`pgx: connection pool timeout`)
- **Symptoms:** API requests begin returning HTTP 500 or timing out after 10 seconds.
- **Root Cause:** Long-running queries or excessive concurrent requests exceeding `DB_MAX_CONNS`.
- **Diagnostic:**
  ```sql
  SELECT count(*), state FROM pg_stat_activity WHERE datname = 'invostar_production' GROUP BY state;
  SELECT pid, now() - query_start AS duration, query FROM pg_stat_activity WHERE state != 'idle' ORDER BY duration DESC LIMIT 5;
  ```
- **Remediation:**
  1. Terminate runaway blocking queries: `SELECT pg_terminate_backend(pid);`
  2. Increase connection pool limit in `.env`: `DB_MAX_CONNS=100` and restart backend: `docker compose -f docker/docker-compose.prod.yml restart backend`.

### Incident 2: WebSocket Connection Drops Through Proxy
- **Symptoms:** Cashier team chat or real-time register notifications frequently disconnect after 60 seconds.
- **Root Cause:** Nginx `proxy_read_timeout` defaulting to 60s without keep-alive ping.
- **Remediation:** Ensure `/api/v1/collaboration/ws` location block in `docker/nginx/nginx.conf` contains:
  ```nginx
  proxy_read_timeout 3600s;
  proxy_send_timeout 3600s;
  ```

### Incident 3: High POS Checkout Latency ($> 500\text{ ms}$)
- **Diagnostic:** Check Redis memory usage and CPU:
  ```bash
  docker exec invostar-redis redis-cli -a $REDIS_PASSWORD info memory
  ```
- **Verify PostgreSQL index health:**
  ```sql
  SELECT schemaname, relname, indexrelname, idx_scan FROM pg_stat_user_indexes WHERE idx_scan = 0;
  ```

---

## 12. Pre-Flight Production Go-Live Checklist

Before opening store doors to cashiers and commercial customers:

- [ ] **Cryptographic Keys Generated:** `APP_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` set to unique random 32+ byte strings.
- [ ] **SSL/TLS Active:** Domain configured with TLS 1.3 certificate scoring Grade A+ on Qualys SSL Labs.
- [ ] **Firewall Closed:** External ports restricted to `80`, `443`, and key-authenticated `SSH`.
- [ ] **Database Migrations Applied:** `make prod-migrate` completed with zero errors.
- [ ] **Master RBAC Seeded:** System roles seeded via `make prod-seed`.
- [ ] **Admin Onboarding Finalized:** Organization setup completed via `/onboarding`.
- [ ] **Cashier Registers Configured:** Registers linked to active branch stores in database.
- [ ] **Thermal Receipt Printer Tested:** Test receipt printed cleanly with correct currency formatting.
- [ ] **Barcode Scanner Verified:** Hardware scanner adds items into cart in $<100\text{ ms}$.
- [ ] **Automated Backups Scheduled:** S3 backup cron active and verified with test restoration.
- [ ] **Log Rotation Configured:** Docker daemon `json-file` log size capped to 100MB.
