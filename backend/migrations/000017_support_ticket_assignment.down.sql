-- 000017_support_ticket_assignment.down.sql
DROP INDEX IF EXISTS idx_support_tickets_created;
DROP INDEX IF EXISTS idx_support_tickets_assignee;
ALTER TABLE ticket_comments DROP COLUMN IF EXISTS author_name;
ALTER TABLE support_tickets DROP COLUMN IF EXISTS reporter_name;
