-- Migration: 000005_seed_initial_domains.up.sql
INSERT IGNORE INTO domains (domain, tld, monitor_type, priority, status, monitoring_enabled, discord_notifications_enabled, next_check_at, created_at, updated_at)
VALUES
('e-tweaks.pro', 'pro', 'WANTED', 'HIGH', 'UNKNOWN', 1, 1, NOW(), NOW(), NOW()),
('e-bio.pro', 'pro', 'WANTED', 'NORMAL', 'UNKNOWN', 1, 1, NOW(), NOW(), NOW()),
('e-coins.pro', 'pro', 'WANTED', 'HIGH', 'UNKNOWN', 1, 1, NOW(), NOW(), NOW()),
('e-league.pro', 'pro', 'WANTED', 'NORMAL', 'UNKNOWN', 1, 1, NOW(), NOW(), NOW()),
('e-hub.pro', 'pro', 'WANTED', 'NORMAL', 'UNKNOWN', 1, 1, NOW(), NOW(), NOW()),
('elitehub.pro', 'pro', 'WANTED', 'CRITICAL', 'UNKNOWN', 1, 1, NOW(), NOW(), NOW());
