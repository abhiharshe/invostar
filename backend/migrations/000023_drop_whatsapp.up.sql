DROP TABLE IF EXISTS whatsapp_messages CASCADE;
DROP TABLE IF EXISTS whatsapp_channels CASCADE;
DELETE FROM permissions WHERE code LIKE 'whatsapp:%';
