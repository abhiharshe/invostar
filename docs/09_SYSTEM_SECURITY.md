# 🔒 Invostar — System Security, Data Protection & Compliance Specification

This document details the enterprise security architecture, authentication mechanics, PCI-DSS scoping, multi-tenant isolation, data encryption, and audit logging standards for **Invostar**.

---

## 1. Security Tenets & Threat Model

As a commercial ERP and Point of Sale (POS) platform handling financial ledgers, inventory assets, payment transactions, customer PII, and employee permissions, Invostar adheres to a **Zero-Trust Security Architecture**:

```mermaid
graph TD
    subgraph Perimeter ["1. Perimeter & Transport Layer"]
        TLS["TLS 1.3 Strict HTTPS / WSS"]
        mTLS["mTLS for Internal gRPC Service Mesh"]
        WAF["Rate Limiting & DDoS Shield (Redis Token Bucket)"]
        SecHeaders["CSP, HSTS, X-Frame-Options, CORS Whitelist"]
    end

    subgraph AuthLayer ["2. Authentication & Session Guard"]
        JWT["Short-Lived JWT (15 min) + Refresh Rotation"]
        MFA["TOTP Two-Factor Authentication (2FA)"]
        Argon2["Argon2id Password Hashing"]
        StepUp["Manager Step-Up PIN / RFID Override"]
    end

    subgraph TenantIsolation ["3. Multi-Tenant & RBAC Boundary"]
        OrgFilter["Enforced organization_id Parameterization"]
        BranchScope["Branch & Warehouse Access Restrictions"]
        DynamicRBAC["Runtime <domain>:<resource>:<action> Evaluation"]
    end

    subgraph DataProtection ["4. Data Encryption & PCI-DSS Scope"]
        AtRest["Database Encryption & Column-Level AES-256-GCM"]
        P2PE["Tokenized Payment Terminals (Zero Raw PAN in DB)"]
        PII["GDPR / PII Privacy & Customer Anonymization"]
    end

    subgraph AuditTrail ["5. Tamper-Evident Audit Logging"]
        AuditLog["Append-Only Audit Log for Overrides & Voids"]
        FiscalLock["Cryptographic Period Close & Immutability"]
    end

    Perimeter --> AuthLayer
    AuthLayer --> TenantIsolation
    TenantIsolation --> DataProtection
    DataProtection --> AuditTrail
```

---

## 2. Authentication, Password Policies & Session Management

### 2.1 Password Security, Entropy & Weak Password Prevention
Invostar enforces strict password hygiene conforming to **NIST SP 800-63B** guidelines:
- **Hashing Algorithm:** Passwords are never stored in plaintext. They are salted with a 128-bit cryptographically secure salt and hashed using **Argon2id** (memory: $64\text{ MB}$, iterations: $3$, parallelism: $2$) or **bcrypt** (work cost $\ge 12$).
- **Complexity Requirements:**
  - Minimum length: **10 characters** (configurable up to 16 in enterprise dynamic settings).
  - Diversity: Must contain at least 1 uppercase letter, 1 lowercase letter, 1 numeric digit, and 1 special symbol (`!@#$%^&*()_+-=[]{}|;:,.<>?`).
  - **Entropy Scoring:** Evaluated via the `zxcvbn` password strength estimator; passwords must achieve a score of $\ge 3$ (out of 4).
- **Breached & Dictionary Blacklist:** Checked against a blacklist of the top 100,000 common and compromised passwords (compiled from OWASP and HaveIBeenPwned breach databases).
- **Contextual User Data Rejection:** Passwords containing the user's email prefix, first or last name, organization trade name, or repetitive sequences (`123456`, `qwerty`, `admin2026`) are rejected immediately with actionable error feedback.

### 2.2 Brute-Force Defense & Login Attempt Restrictions
To defend against distributed credential stuffing, brute-force attacks, and password spraying:
- **Dual-Layer Tracking in Redis:** Failed attempts are tracked simultaneously by **Client IP** and by **Target User Account** (`email` / `username`).
- **Progressive Delay & Lockout Thresholds:**
  ```
  Attempt 1 to 3: Standard authentication response (<150ms).
  Attempt 4:      Mandatory artificial processing delay (2,000ms).
  Attempt 5:      Account locked for 15 minutes.
                  Redis key: auth:lockout:user:{user_id} (TTL: 900s).
                  Database: users.failed_login_attempts = 5, users.locked_until = NOW() + INTERVAL '15 minutes'.
  ```
- **Consecutive Lockout Escalation:** If an account experiences another 5 failed attempts within 1 hour of unlocking, the lockout duration escalates to **60 minutes** and requires either an email verification unlock link or manual administrator intervention.
- **Timing-Attack Immunity:** Password verification uses `crypto/subtle.ConstantTimeCompare` to ensure failed requests take identical time regardless of character match position.
- **Security Notification:** When an account lockout triggers, an automated security alert is dispatched to the user's registered email and WhatsApp with the client IP address, device user agent, and an instant 1-click password reset link.

### 2.3 Secure Forgot & Reset Password Workflow
Password resets follow a tamper-resistant, single-use token lifecycle:

```mermaid
sequenceDiagram
    autonumber
    actor User as User / Cashier
    participant Web as Nuxt 3 Client
    participant API as API Gateway / Auth Service
    participant DB as PostgreSQL (password_resets)
    participant Redis as Redis Cache
    participant Notif as Notification Service (Email / WhatsApp)

    User->>Web: Submits Email / Phone for Reset
    Web->>API: POST /api/v1/auth/forgot-password
    API->>API: Generate 256-bit cryptographically secure token
    API->>DB: Store SHA-256(token), expires_at = NOW() + 15m
    API->>Notif: Dispatch Reset Link with Plain Token
    API-->>Web: Always returns 200 OK (Anti-Enumeration mask)
    
    User->>Web: Clicks Reset Link (passes plain token)
    Web->>API: POST /api/v1/auth/reset-password (token, new_password)
    API->>DB: Verify SHA-256(token) WHERE used_at IS NULL AND expires_at > NOW()
    API->>API: Validate new password against Weak Password Policy
    API->>DB: Update users.password_hash, mark token used_at = NOW()
    API->>Redis: Invalidate all active user sessions & refresh tokens!
    API->>DB: Log auth_logs ('password_reset_success')
    API-->>Web: 200 OK (Password updated, redirected to Login)
```

1. **Anti-Enumeration Masking:** Regardless of whether the submitted email or phone number exists in the database, the API returns an identical response: *"If an account is associated with this email, password reset instructions have been sent."*
2. **Cryptographic Token Safety:** Plaintext reset tokens are **never stored** in the database. Only the SHA-256 hash (`password_resets.token_hash`) is persisted.
3. **Strict 15-Minute Expiry:** Tokens expire after 15 minutes and can only be consumed once (`used_at IS NULL`).
4. **Immediate Global Session Revocation:** Upon a successful password reset, the system immediately revokes **all** active user sessions (`user_sessions.is_active = FALSE`), purges all associated refresh tokens in Redis, and forces all currently logged-in devices to re-authenticate.

### 2.4 Single-Device Session Enforcement & Concurrent Session Control
To prevent unauthorized credential sharing among staff and ensure strict cashier accountability:
- **Configurable Dynamic Policy:** Organizations can enable or disable `security.single_session_enforcement` per role (e.g. mandatory for Cashiers and Store Managers; optional for Organization Admins).
- **Session Registry Architecture:**
  - On successful login, the Auth Service issues a JWT containing a unique `jti` (JWT ID) and records an active session in Redis:
    ```
    Key: auth:user_sessions:{user_id}
    Value: Set of active session IDs [{ session_id, ip, user_agent, device_fingerprint, created_at }]
    ```
- **Single-Device Enforcement Workflow:**
  - When `single_session_enforcement = TRUE`, logging in from a new device/browser performs an **instant termination** of the previous active session:
    1. The old session ID is added to the Redis blacklist (`auth:revoked_sessions:{jti}`, TTL: 15 minutes).
    2. The previous device's record in `user_sessions` is marked `is_active = FALSE`, `revocation_reason = 'new_device_login'`.
    3. The previous device's active WebSocket connection receives a `session_terminated` event and drops back to the login screen with the message: *"You have been signed out because this account was logged into from another device."*
- **POS Register Terminal Binding:**
  - Cashier sessions are strictly bound to a single physical register terminal ID (`registers.id`). A cashier cannot log into two physical billing counters simultaneously.

### 2.5 POS Counter Quick Switching & Manager Step-Up Controls
Cashier counters balance operational speed with fraud prevention:
- **Fast Cashier Shift Switch:** Cashiers on a register switch active shifts via a 4–6 digit secure PIN or RFID/NFC badge swipe without disconnecting hardware (thermal printer, barcode scanner).
- **Manager Step-Up Authorization:**
  - Sensitive cashier operations (cart voids, line price overrides, discounts $>10\%$, opening the cash drawer without a sale) trigger a **Manager Step-Up Prompt**.
  - Requires a Store Manager to authenticate via PIN or RFID badge.
  - Generates an immediate short-lived authorization token ($2\text{ minute TTL}$) valid only for that single action and logs an immutable audit event in `audit_logs`.

### 2.6 Comprehensive Authentication Logs (`auth_logs`) & Device Monitoring
- **Immutable Security Log Table (`auth_logs`):**
  Every authentication event is recorded with tenant ID, user ID, event type (`login_success`, `login_failed_password`, `login_locked_out`, `logout`, `password_reset_request`, `password_reset_success`, `mfa_failed`, `session_revoked`), IP address, user agent, and device fingerprint.
- **Active Sessions Self-Service Dashboard:**
  Under `/user/security`, users can view all currently active devices with login timestamps, geographic IP locations, and device types, with one-click actions:
  - *"Sign out this device"*
  - *"Sign out of all other devices"*


---

## 3. Multi-Tenant Data Isolation & Injection Defense

### 3.1 Zero Cross-Tenant Leakage
Invostar enforces absolute tenant segregation:
1. **Compulsory Query Parameterization:** All SQL queries generated by the Go services are 100% parameterized via `jackc/pgx/v5`. Raw string concatenation or dynamic `fmt.Sprintf` query builders are strictly forbidden and blocked by CI static analysis linters.
2. **Context Binding:** The API Gateway validates the JWT and injects the verified `organization_id` into the Go `context.Context`. Repositories read exclusively from this context:
   ```go
   // Go Repository standard
   const query = `
       SELECT id, name, retail_price 
       FROM product_variants 
       WHERE organization_id = $1 AND sku = $2;
   `
   row := r.pool.QueryRow(ctx, query, authctx.GetOrgID(ctx), sku)
   ```
3. **Branch-Level Access Scoping:** If a user is scoped only to Branch A (`user_roles.branch_id`), the repository automatically appends `AND (branch_id = $X OR branch_id IS NULL)`.

---

## 4. Payment Security & PCI-DSS Scoping

Invostar is architected to be **completely out of PCI-DSS scope for Cardholder Data Environment (CDE)**:

| Security Rule | Invostar Implementation |
| :--- | :--- |
| **No Raw Card Storage** | Invostar **never** collects, processes, stores, or transmits raw Primary Account Numbers (PAN), CVV/CVC codes, or PIN blocks. |
| **Integrated EMV/NFC Terminals** | Hardware payment terminals (WisePOS, Verifone, Ingenico) communicate via Point-to-Point Encryption (P2PE) directly with the payment processor. |
| **Tokenized Receipts** | The terminal sends back only a masked card representation (`Visa **** 4242`) and an authorization token (`txn_ref_code`), which Invostar records in `pos_order_payments`. |
| **Physical Cash Drawer Tracking** | Every cash drawer opening triggered without an associated cash sale ("No-Sale Drawer Kick") generates an instant audit log and manager notification. |

---

## 5. Cryptography & Data Protection at Rest

### 5.1 Transport Layer Security
- **Public Ingress:** All traffic enforces **TLS 1.3** (fallback to TLS 1.2 with forward secrecy ciphers `ECDHE-RSA-AES128-GCM-SHA256`). Plaintext HTTP is permanently disabled with HSTS headers (`max-age=31536000; includeSubDomains; preload`).
- **Internal Service Mesh:** Inter-microservice communication over gRPC enforces **Mutual TLS (mTLS)** with private internal CA certificates.

### 5.2 Column-Level Encryption for Sensitive Secrets
Configuration secrets and third-party API credentials stored in PostgreSQL (such as WhatsApp Cloud API System User Tokens, Payment Gateway Secret Keys, and Vendor Bank Account Numbers) are encrypted at rest using **AES-256-GCM** via `pgcrypto` or application-layer envelopes with KMS-rotated keys:

```sql
-- Application-level encryption helper for sensitive tenant credentials
CREATE OR REPLACE FUNCTION encrypt_secret(plaintext TEXT, master_key TEXT) 
RETURNS BYTEA AS $$
    SELECT pgp_sym_encrypt(plaintext, master_key, 'compress-algo=1, cipher-algo=aes256');
$$ LANGUAGE SQL;

CREATE OR REPLACE FUNCTION decrypt_secret(ciphertext BYTEA, master_key TEXT) 
RETURNS TEXT AS $$
    SELECT pgp_sym_decrypt(ciphertext, master_key);
$$ LANGUAGE SQL;
```

---

## 6. Immutable Audit Trails & Fraud Prevention

Financial and operational fraud is prevented through comprehensive, tamper-evident audit logging:

```sql
-- Immutable System Audit Log
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE SET NULL,
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action VARCHAR(100) NOT NULL,                        -- e.g. 'pos.line_void', 'pos.price_override', 'drawer.no_sale_kick'
    resource_type VARCHAR(100) NOT NULL,                -- e.g. 'pos_order', 'stock_level', 'fiscal_period'
    resource_id UUID NOT NULL,
    previous_state JSONB,
    new_state JSONB,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,        -- IP address, terminal ID, user agent, manager authorization PIN ID
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Audited High-Risk Events:
1. **POS Operations:** Price overrides, discounts applied, cart voids, manual item additions, cash drops, and drawer kicks without payment.
2. **Inventory Operations:** Stock adjustments (theft/damage write-offs), manual cost price edits, transfer discrepancy confirmations.
3. **Accounting Operations:** Manual adjusting journal entries, closing of financial years, and emergency reopening of locked fiscal periods.
4. **Security Operations:** Dynamic role creation, permission additions/removals, user password resets, and 2FA disablement.

---

---

## 7. Rate Limiting, DDoS Shield & Abuse Prevention

### 7.1 Architecture & Token Bucket Algorithm
Invostar enforces rate limiting at the API Gateway and service boundaries using a distributed **Sliding Window Counter / Token Bucket** algorithm implemented via atomic Redis Lua scripts.

```mermaid
graph LR
    ClientReq["Incoming HTTP / WS Request"] --> IngressGateway["API Gateway Rate Limiter"]
    IngressGateway -->|Check Tokens| RedisLua["Redis Sliding Window (Atomic Lua)"]
    RedisLua -->|Tokens Available| Allow["Forward to Microservice (200 OK)"]
    RedisLua -->|Quota Depleted| Reject["429 Too Many Requests + Retry-After"]
```

### 7.2 Multi-Tier Rate Limiting Matrix
Rate limits are applied dynamically based on the endpoint sensitivity and caller context:

| Tier / Endpoint | Quota & Window | Bucket Key / Scope | Action on Exceeded |
| :--- | :---: | :--- | :--- |
| **Global API Gateway** | 1,000 req / min | Client IP Address | HTTP 429 Too Many Requests |
| **Login (`/auth/login`)** | 5 req / min | Client IP + Target Username | Progressive 2s delay $\rightarrow$ 15-min account lock |
| **Forgot Password (`/auth/forgot-password`)** | 3 req / 15 min | Client IP + Submitted Email/Phone | HTTP 429 with uniform generic response |
| **Password Reset Submit (`/auth/reset-password`)** | 3 attempts | Reset Token Hash | Token immediately invalidated and revoked |
| **POS Billing & Barcode Scans** | 300 req / min (Burst: 60) | Registered `terminal_id` | Dedicated high-throughput burst allowance (never throttles cashiers) |
| **WhatsApp Inbound Webhook** | 100 req / sec | Meta Server IP Range | Signature verified (`X-Hub-Signature-256`), buffered to Queue |
| **Financial Reports / Ledger CSVs** | 5 req / min | Organization ID + User ID | HTTP 429; recommended asynchronous export |

### 7.3 Standard RFC HTTP 429 Response Headers
When a request is throttled, the gateway returns standard rate limit headers:
```http
HTTP/1.1 429 Too Many Requests
Content-Type: application/json
Retry-After: 60
X-RateLimit-Limit: 5
X-RateLimit-Remaining: 0
X-RateLimit-Reset: 1773567600

{
    "error": "rate_limit_exceeded",
    "message": "Too many requests. Please wait 60 seconds before retrying.",
    "retry_after": 60
}
```

---

## 8. Multi-Tier Caching Architecture & Performance Engine

High-speed cashier checkouts and sub-second ERP navigation require aggressive, consistent caching without serving stale data:

```mermaid
graph TD
    Request["Incoming Request (e.g. Barcode Lookup / User Permission)"]
    
    subgraph Tier1 ["Tier 1: Process-Local Memory (L1)"]
        L1["Go In-Memory Cache (sync.Map / Ristretto)"]
        L1Hit["Return in <1µs (0ms DB load)"]
    end
    
    subgraph Tier2 ["Tier 2: Distributed Redis Cluster (L2)"]
        L2["Shared Redis 7+ Cache"]
        L2Hit["Return in <1ms & Populate L1"]
    end
    
    subgraph Tier3 ["Tier 3: PostgreSQL Database (L3)"]
        Singleflight["Go singleflight.Group (Merge Duplicates)"]
        Postgres[("PostgreSQL 16+ Primary")]
        DBHit["Read DB, Populate L2 & L1"]
    end
    
    Request --> L1
    L1 -->|Hit| L1Hit
    L1 -->|Miss| L2
    L2 -->|Hit| L2Hit
    L2 -->|Miss| Singleflight
    Singleflight --> Postgres
    Postgres --> DBHit
```

### 8.1 Cache Keys Taxonomy & Expiration Policies
| Key Pattern | Cached Content | TTL | Invalidation Trigger |
| :--- | :--- | :---: | :--- |
| `auth:session:{jti}` | User session & device metadata | 7 days (sliding) | Logout, password reset, or concurrent session termination |
| `auth:perms:{user_id}` | Slice of resolved permission codes | 1 hour | Role updated, permissions modified, user reassigned |
| `settings:{org}:{branch}:{reg}` | Dynamic system settings JSON | 24 hours | Setting modified via UI (`settings.invalidated` event) |
| `catalog:barcode:{org}:{barcode}` | Variant ID, SKU, Base Price | 4 hours | Product variant edited, price changed, barcode updated |
| `catalog:variant:{variant_id}` | Variant DTO, packaging UOM conversions | 4 hours | Variant modified or archived |
| `inventory:stock_snap:{wh}:{var}` | Approximate stock on hand | 30 seconds | POS checkout, GRN received, stock adjustment posted |
| `tax:category_rates:{tax_cat_id}` | Active tax rates & compound rules | 24 hours | Tax rate edited in administration settings |

### 8.2 Cache Stampede (Thundering Herd) Defense
When high-traffic keys expire (e.g., during a store opening or flash sale), thousands of simultaneous requests could rush the database. Invostar prevents cache stampedes using the **Singleflight Pattern** (`golang.org/x/sync/singleflight`):
```go
// Go Singleflight Pattern
var sf singleflight.Group

func (s *CatalogService) GetVariantByBarcode(ctx context.Context, orgID uuid.UUID, barcode string) (*Variant, error) {
    key := fmt.Sprintf("catalog:barcode:%s:%s", orgID, barcode)
    
    // 1. Check L1 / L2 Cache
    if val, ok := s.cache.Get(key); ok {
        return val, nil
    }
    
    // 2. Collapse concurrent cache misses into a single database execution
    v, err, _ := sf.Do(key, func() (interface{}, error) {
        variant, err := s.repo.FindByBarcode(ctx, orgID, barcode)
        if err != nil {
            return nil, err
        }
        s.cache.Set(key, variant, 4*time.Hour)
        return variant, nil
    })
    
    if err != nil {
        return nil, err
    }
    return v.(*Variant), nil
}
```

### 8.3 Real-Time Pub/Sub Invalidation Mechanics
1. When master records (settings, roles, prices, tax rates) are updated, the updating service invalidates the Redis key and broadcasts an event on Redis Pub/Sub:
   ```json
   {
       "channel": "cache.eviction",
       "topic": "catalog.barcode",
       "key": "catalog:barcode:9b1deb4d...:890103001245"
   }
   ```
2. Every running microservice node subscribes to `cache.eviction` and instantly purges the item from its local L1 memory cache.
3. Connected frontend clients (e.g., POS counters) receive state diffs over WebSockets, ensuring consistent pricing without manual screen reloads.

---

## 9. Web Application Defense & Hardening

1. **Content Security Policy (CSP):** Strict script, style, and frame restrictions preventing unauthorized script injection:
   ```http
   Content-Security-Policy: default-src 'self'; script-src 'self' 'nonce-random123'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none';
   X-Content-Type-Options: nosniff
   X-Frame-Options: DENY
   Referrer-Policy: strict-origin-when-cross-origin
   ```
2. **Cross-Site Request Forgery (CSRF):** SameSite cookies (`SameSite=Strict; Secure; HttpOnly`) combined with custom API headers (`X-Requested-With: InvostarClient`) that browsers cannot forge across origins.

---

## 10. Software Supply Chain & Vulnerability Management

- **Automated Dependency Auditing:** CI pipeline runs `govulncheck` on Go dependencies and `pnpm audit` on frontend packages.
- **Container Hardening:** Microservice containers run as **non-root users** (`USER 10001:10001`) with read-only root filesystems and minimal distroless base images (`gcr.io/distroless/static:nonroot`).
- **Zero Hardcoded Secrets:** Application secrets (JWT keys, DB passwords, Redis credentials) are injected exclusively via environment variables and Docker secrets. Secrets are validated at startup; the server refuses to start if placeholder keys are detected.


