-- Migration 000013: Enforce unique active WhatsApp phone_number_id across tenants
-- Prevents two active channels from claiming the same Meta Phone Number ID.

CREATE UNIQUE INDEX IF NOT EXISTS uq_whatsapp_channels_active_phone_number_id
    ON whatsapp_channels (phone_number_id)
    WHERE is_active = TRUE;
