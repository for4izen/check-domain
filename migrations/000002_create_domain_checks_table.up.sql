-- Migration: 000002_create_domain_checks_table.up.sql
CREATE TABLE IF NOT EXISTS domain_checks (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    domain_id BIGINT UNSIGNED NOT NULL,
    status VARCHAR(30) NOT NULL,
    registered BOOLEAN NULL,
    available BOOLEAN NULL,
    registrar VARCHAR(255) NULL,
    expires_at DATETIME NULL,
    days_until_expiration INT NULL,
    nameservers JSON NULL,
    registry_status JSON NULL,
    provider VARCHAR(50) NULL,
    http_status INT NULL,
    response_time_ms BIGINT NULL,
    error_code VARCHAR(100) NULL,
    error_message TEXT NULL,
    checked_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_checks_domain_id_checked_at (domain_id, checked_at DESC),
    CONSTRAINT fk_domain_checks_domain_id FOREIGN KEY (domain_id) REFERENCES domains (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
