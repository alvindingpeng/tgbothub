-- 011_admin_controls.sql - admin-controlled registration, webhook, and skill toggles

INSERT INTO system_settings (key, value) VALUES
    ('registration_enabled', 'false'),
    ('registration_invite_code', ''),
    ('login_rate_limit_ip_per_minute', '5'),
    ('login_rate_limit_email_per_15m', '10'),
    ('bot_webhook_enabled', 'false'),
    ('bot_webhook_domain', ''),
    ('bot_webhook_secret', '')
ON CONFLICT (key) DO NOTHING;

