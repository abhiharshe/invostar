-- 000017_support_ticket_assignment.up.sql
-- Support tickets: store the free-text reporter / comment author names the UI sends (the
-- reporter and author user ids stay the authoritative link), and index assignee lookups.
-- Idempotent: safe to re-apply.

ALTER TABLE support_tickets ADD COLUMN IF NOT EXISTS reporter_name VARCHAR(255);
ALTER TABLE ticket_comments ADD COLUMN IF NOT EXISTS author_name VARCHAR(255);

CREATE INDEX IF NOT EXISTS idx_support_tickets_assignee ON support_tickets (organization_id, assigned_user_id);
CREATE INDEX IF NOT EXISTS idx_support_tickets_created ON support_tickets (organization_id, created_at DESC);
