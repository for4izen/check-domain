-- Migration: 000004_create_domain_notifications_table.up.sql
CREATE TABLE IF NOT EXISTS domain_notifications (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    domain_id BIGINT UNSIGNED NOT NULL,
    channel VARCHAR(50) NOT NULL DEFAULT 'DISCORD',
    type VARCHAR(50) NOT NULL,
    identifier VARCHAR(100) NOT NULL,
    event_id BIGINT UNSIGNED NULL,
    payload JSON NULL,
    sent_at DATETIME NULL,
    failed_at DATETIME NULL,
    attempts INT NOT NULL DEFAULT 0,
    last_error TEXT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE INDEX uq_domain_notif (domain_id, channel, type, identifier),
    INDEX idx_notifications_domain_id (domain_id),
    CONSTRAINT fk_domain_notifications_domain_id FOREIGN KEY (domain_id) REFERENCES domains (id) ON DELETE CASCADE,
    CONSTRAINT fk_domain_notifications_event_id FOREIGN KEY (event_id) REFERENCES domain_events (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
