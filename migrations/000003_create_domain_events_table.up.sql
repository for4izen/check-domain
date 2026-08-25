-- Migration: 000003_create_domain_events_table.up.sql
CREATE TABLE IF NOT EXISTS domain_events (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    domain_id BIGINT UNSIGNED NOT NULL,
    event_type VARCHAR(50) NOT NULL,
    old_value JSON NULL,
    new_value JSON NULL,
    metadata JSON NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_events_domain_id_created_at (domain_id, created_at DESC),
    INDEX idx_events_type (event_type),
    CONSTRAINT fk_domain_events_domain_id FOREIGN KEY (domain_id) REFERENCES domains (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
