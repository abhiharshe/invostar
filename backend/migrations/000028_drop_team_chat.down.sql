-- Restores the empty chat tables and permissions. Deleted messages and role grants are not restored.
CREATE TABLE IF NOT EXISTS chat_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES branches(id) ON DELETE CASCADE,
    name VARCHAR(100),
    channel_type VARCHAR(50) NOT NULL,                   -- 'branch', 'department', 'direct', 'transaction'
    reference_type VARCHAR(50),                          -- 'stock_transfer', 'pos_order', 'invoice'
    reference_id UUID,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS chat_channel_members (
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY(channel_id, user_id)
);

CREATE TABLE IF NOT EXISTS chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id UUID NOT NULL REFERENCES chat_channels(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    message_text TEXT NOT NULL,
    attachments JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_chat_messages_channel ON chat_messages (channel_id, created_at ASC);

INSERT INTO permissions (code, domain, resource, action, name, description) VALUES
    ('chat:channel:create', 'chat', 'channel', 'create', 'Create Chat Channels', 'Open department, branch, or transaction chat rooms'),
    ('chat:broadcast:send', 'chat', 'broadcast', 'send', 'Send Announcements', 'Broadcast high-priority alerts to store staff'),
    ('chat:message:view', 'chat', 'message', 'view', 'View Chat Messages', 'Read team chat channels and messages'),
    ('chat:message:send', 'chat', 'message', 'send', 'Send Chat Messages', 'Post messages to team chat channels')
ON CONFLICT (code) DO NOTHING;
