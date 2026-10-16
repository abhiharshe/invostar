-- ==============================================================================
-- Migration: 000001_init_schema.down.sql
-- Description: Revert Migration 000001
-- ==============================================================================

DROP TABLE IF EXISTS currency_exchange_rates CASCADE;
DROP TABLE IF EXISTS currencies CASCADE;

DROP TABLE IF EXISTS settings_audit_logs CASCADE;
DROP TABLE IF EXISTS system_settings CASCADE;

DROP TABLE IF EXISTS audit_logs CASCADE;

DROP TABLE IF EXISTS auth_logs CASCADE;
DROP TABLE IF EXISTS user_sessions CASCADE;
DROP TABLE IF EXISTS password_resets CASCADE;
DROP TABLE IF EXISTS user_roles CASCADE;
DROP TABLE IF EXISTS role_permissions CASCADE;
DROP TABLE IF EXISTS roles CASCADE;
DROP TABLE IF EXISTS permissions CASCADE;
DROP TABLE IF EXISTS users CASCADE;

DROP TABLE IF EXISTS registers CASCADE;
DROP TABLE IF EXISTS warehouses CASCADE;
DROP TABLE IF EXISTS branches CASCADE;
DROP TABLE IF EXISTS organizations CASCADE;

