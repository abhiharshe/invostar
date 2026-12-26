-- Internal team chat was dropped. This deletes all chat channels and messages.
DROP TABLE IF EXISTS chat_messages;
DROP TABLE IF EXISTS chat_channel_members;
DROP TABLE IF EXISTS chat_channels;
DELETE FROM permissions WHERE code LIKE 'chat:%';
