package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"domain-monitor/internal/domain"
)

type DomainRepository struct {
	db *sql.DB
}

func NewDomainRepository(db *sql.DB) *DomainRepository {
	return &DomainRepository{db: db}
}

func (r *DomainRepository) Create(ctx context.Context, d *domain.Domain) error {
	query := `
		INSERT INTO domains (
			domain, tld, monitor_type, priority, status, registered, available,
			registrar, registered_at, expires_at, registry_updated_at, days_until_expiration,
			nameservers, registry_status, provider, first_checked_at, last_checked_at,
			next_check_at, last_status_change_at, consecutive_errors, monitoring_enabled,
			discord_notifications_enabled, discord_webhook_url, created_at, updated_at
		) VALUES (
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?
		)`

	nsJSON, _ := json.Marshal(d.Nameservers)
	rsJSON, _ := json.Marshal(d.RegistryStatus)

	res, err := r.db.ExecContext(ctx, query,
		d.Domain, d.TLD, d.MonitorType, d.Priority, d.Status, d.Registered, d.Available,
		d.Registrar, d.RegisteredAt, d.ExpiresAt, d.RegistryUpdatedAt, d.DaysUntilExpiration,
		nsJSON, rsJSON, d.Provider, d.FirstCheckedAt, d.LastCheckedAt,
		d.NextCheckAt, d.LastStatusChangeAt, d.ConsecutiveErrors, d.MonitoringEnabled,
		d.DiscordNotificationsEnabled, d.DiscordWebhookURL, d.CreatedAt, d.UpdatedAt,
	)
	if err != nil {
		return err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	d.ID = uint64(id)
	return nil
}

func (r *DomainRepository) GetByID(ctx context.Context, id uint64) (*domain.Domain, error) {
	query := `SELECT ` + domainColumns + ` FROM domains WHERE id = ? LIMIT 1`
	row := r.db.QueryRowContext(ctx, query, id)
	return scanDomain(row)
}

func (r *DomainRepository) GetByDomain(ctx context.Context, domainName string) (*domain.Domain, error) {
	query := `SELECT ` + domainColumns + ` FROM domains WHERE domain = ? LIMIT 1`
	row := r.db.QueryRowContext(ctx, query, domainName)
	return scanDomain(row)
}

func (r *DomainRepository) Update(ctx context.Context, d *domain.Domain) error {
	query := `
		UPDATE domains SET
			monitor_type = ?,
			priority = ?,
			monitoring_enabled = ?,
			discord_notifications_enabled = ?,
			discord_webhook_url = ?,
			updated_at = ?
		WHERE id = ?`

	_, err := r.db.ExecContext(ctx, query,
		d.MonitorType,
		d.Priority,
		d.MonitoringEnabled,
		d.DiscordNotificationsEnabled,
		d.DiscordWebhookURL,
		time.Now().UTC(),
		d.ID,
	)
	return err
}

func (r *DomainRepository) Delete(ctx context.Context, id uint64) error {
	query := `DELETE FROM domains WHERE id = ?`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *DomainRepository) List(ctx context.Context, filter domain.ListFilter) ([]*domain.Domain, int, error) {
	var whereClauses []string
	var args []interface{}

	if filter.Status != nil {
		whereClauses = append(whereClauses, "status = ?")
		args = append(args, *filter.Status)
	}
	if filter.MonitorType != nil {
		whereClauses = append(whereClauses, "monitor_type = ?")
		args = append(args, *filter.MonitorType)
	}
	if filter.Priority != nil {
		whereClauses = append(whereClauses, "priority = ?")
		args = append(args, *filter.Priority)
	}
	if filter.MonitoringEnabled != nil {
		whereClauses = append(whereClauses, "monitoring_enabled = ?")
		args = append(args, *filter.MonitoringEnabled)
	}
	if filter.Search != "" {
		whereClauses = append(whereClauses, "(domain LIKE ? OR registrar LIKE ?)")
		args = append(args, "%"+filter.Search+"%", "%"+filter.Search+"%")
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	// Count total
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM domains %s", whereSQL)
	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// Fetch items
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	fetchQuery := fmt.Sprintf("SELECT %s FROM domains %s ORDER BY id DESC LIMIT ? OFFSET ?", domainColumns, whereSQL)
	fetchArgs := append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, fetchQuery, fetchArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var domains []*domain.Domain
	for rows.Next() {
		d, err := scanDomainRows(rows)
		if err != nil {
			return nil, 0, err
		}
		domains = append(domains, d)
	}

	return domains, total, nil
}

func (r *DomainRepository) GetDueForCheck(ctx context.Context, before time.Time, limit int) ([]*domain.Domain, error) {
	query := fmt.Sprintf(`
		SELECT %s FROM domains
		WHERE monitoring_enabled = 1
		  AND next_check_at <= ?
		ORDER BY
		  CASE priority
		    WHEN 'CRITICAL' THEN 1
		    WHEN 'HIGH' THEN 2
		    WHEN 'NORMAL' THEN 3
		    WHEN 'LOW' THEN 4
		    ELSE 5
		  END,
		  next_check_at ASC
		LIMIT ?`, domainColumns)

	rows, err := r.db.QueryContext(ctx, query, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var domains []*domain.Domain
	for rows.Next() {
		d, err := scanDomainRows(rows)
		if err != nil {
			return nil, err
		}
		domains = append(domains, d)
	}

	return domains, nil
}

func (r *DomainRepository) UpdateCheckResult(ctx context.Context, d *domain.Domain, check *domain.DomainCheck, events []domain.DomainEvent) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Update Domain
	nsJSON, _ := json.Marshal(d.Nameservers)
	rsJSON, _ := json.Marshal(d.RegistryStatus)

	domainUpdateQuery := `
		UPDATE domains SET
			status = ?,
			registered = ?,
			available = ?,
			registrar = ?,
			registered_at = ?,
			expires_at = ?,
			registry_updated_at = ?,
			days_until_expiration = ?,
			nameservers = ?,
			registry_status = ?,
			provider = ?,
			first_checked_at = ?,
			last_checked_at = ?,
			next_check_at = ?,
			last_status_change_at = ?,
			consecutive_errors = ?,
			updated_at = ?
		WHERE id = ?`

	_, err = tx.ExecContext(ctx, domainUpdateQuery,
		d.Status, d.Registered, d.Available, d.Registrar, d.RegisteredAt, d.ExpiresAt,
		d.RegistryUpdatedAt, d.DaysUntilExpiration, nsJSON, rsJSON, d.Provider,
		d.FirstCheckedAt, d.LastCheckedAt, d.NextCheckAt, d.LastStatusChangeAt,
		d.ConsecutiveErrors, time.Now().UTC(), d.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update domain state: %w", err)
	}

	// 2. Insert Check History
	if check != nil {
		checkNSJSON, _ := json.Marshal(check.Nameservers)
		checkRSJSON, _ := json.Marshal(check.RegistryStatus)

		checkInsertQuery := `
			INSERT INTO domain_checks (
				domain_id, status, registered, available, registrar, expires_at,
				days_until_expiration, nameservers, registry_status, provider,
				http_status, response_time_ms, error_code, error_message, checked_at, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

		_, err = tx.ExecContext(ctx, checkInsertQuery,
			d.ID, check.Status, check.Registered, check.Available, check.Registrar,
			check.ExpiresAt, check.DaysUntilExpiration, checkNSJSON, checkRSJSON, check.Provider,
			check.HTTPStatus, check.ResponseTimeMS, check.ErrorCode, check.ErrorMessage,
			check.CheckedAt, time.Now().UTC(),
		)
		if err != nil {
			return fmt.Errorf("failed to insert domain check: %w", err)
		}
	}

	// 3. Insert Events
	if len(events) > 0 {
		eventInsertQuery := `
			INSERT INTO domain_events (
				domain_id, event_type, old_value, new_value, metadata, created_at
			) VALUES (?, ?, ?, ?, ?, ?)`

		for _, ev := range events {
			oldJSON, _ := json.Marshal(ev.OldValue)
			newJSON, _ := json.Marshal(ev.NewValue)
			metaJSON, _ := json.Marshal(ev.Metadata)

			_, err = tx.ExecContext(ctx, eventInsertQuery,
				d.ID, ev.EventType, oldJSON, newJSON, metaJSON, ev.CreatedAt,
			)
			if err != nil {
				return fmt.Errorf("failed to insert domain event: %w", err)
			}
		}
	}

	return tx.Commit()
}

func (r *DomainRepository) GetDashboardStats(ctx context.Context) (map[string]int, error) {
	query := `
		SELECT
			COUNT(*) as total,
			SUM(CASE WHEN status = 'REGISTERED' THEN 1 ELSE 0 END) as registered,
			SUM(CASE WHEN status = 'EXPIRING' THEN 1 ELSE 0 END) as expiring,
			SUM(CASE WHEN status = 'CRITICAL' THEN 1 ELSE 0 END) as critical_count,
			SUM(CASE WHEN status = 'EXPIRED' THEN 1 ELSE 0 END) as expired,
			SUM(CASE WHEN status = 'REDEMPTION' THEN 1 ELSE 0 END) as redemption,
			SUM(CASE WHEN status = 'PENDING_DELETE' THEN 1 ELSE 0 END) as pending_delete,
			SUM(CASE WHEN status = 'AVAILABLE' THEN 1 ELSE 0 END) as available,
			SUM(CASE WHEN status = 'ERROR' THEN 1 ELSE 0 END) as errors,
			SUM(CASE WHEN status = 'UNKNOWN' THEN 1 ELSE 0 END) as unknown
		FROM domains`

	row := r.db.QueryRowContext(ctx, query)
	var total, registered, expiring, critical, expired, redemption, pendingDelete, available, errors, unknown sql.NullInt64

	if err := row.Scan(&total, &registered, &expiring, &critical, &expired, &redemption, &pendingDelete, &available, &errors, &unknown); err != nil {
		return nil, err
	}

	return map[string]int{
		"total":          int(total.Int64),
		"registered":     int(registered.Int64),
		"expiring":       int(expiring.Int64),
		"critical":       int(critical.Int64),
		"expired":        int(expired.Int64),
		"redemption":     int(redemption.Int64),
		"pending_delete": int(pendingDelete.Int64),
		"available":      int(available.Int64),
		"errors":         int(errors.Int64),
		"unknown":        int(unknown.Int64),
	}, nil
}

const domainColumns = `
	id, domain, tld, monitor_type, priority, status, registered, available,
	registrar, registered_at, expires_at, registry_updated_at, days_until_expiration,
	nameservers, registry_status, provider, first_checked_at, last_checked_at,
	next_check_at, last_status_change_at, consecutive_errors, monitoring_enabled,
	discord_notifications_enabled, discord_webhook_url, created_at, updated_at`

type scanner interface {
	Scan(dest ...interface{}) error
}

func scanDomain(s scanner) (*domain.Domain, error) {
	d := &domain.Domain{}
	var nsJSON, rsJSON []byte
	var reg, avail sql.NullBool
	var registrar, provider, discordURL sql.NullString
	var regAt, expAt, updAt, firstAt, lastAt, nextAt, lastStatusAt sql.NullTime
	var days sql.NullInt32

	err := s.Scan(
		&d.ID, &d.Domain, &d.TLD, &d.MonitorType, &d.Priority, &d.Status,
		&reg, &avail, &registrar, &regAt, &expAt, &updAt, &days,
		&nsJSON, &rsJSON, &provider, &firstAt, &lastAt,
		&nextAt, &lastStatusAt, &d.ConsecutiveErrors, &d.MonitoringEnabled,
		&d.DiscordNotificationsEnabled, &discordURL, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrDomainNotFound
		}
		return nil, err
	}

	if reg.Valid {
		v := reg.Bool
		d.Registered = &v
	}
	if avail.Valid {
		v := avail.Bool
		d.Available = &v
	}
	if registrar.Valid {
		d.Registrar = &registrar.String
	}
	if provider.Valid {
		d.Provider = &provider.String
	}
	if discordURL.Valid {
		d.DiscordWebhookURL = &discordURL.String
	}
	if regAt.Valid {
		d.RegisteredAt = &regAt.Time
	}
	if expAt.Valid {
		d.ExpiresAt = &expAt.Time
	}
	if updAt.Valid {
		d.RegistryUpdatedAt = &updAt.Time
	}
	if firstAt.Valid {
		d.FirstCheckedAt = &firstAt.Time
	}
	if lastAt.Valid {
		d.LastCheckedAt = &lastAt.Time
	}
	if nextAt.Valid {
		d.NextCheckAt = &nextAt.Time
	}
	if lastStatusAt.Valid {
		d.LastStatusChangeAt = &lastStatusAt.Time
	}
	if days.Valid {
		v := int(days.Int32)
		d.DaysUntilExpiration = &v
	}

	if len(nsJSON) > 0 {
		_ = json.Unmarshal(nsJSON, &d.Nameservers)
	}
	if len(rsJSON) > 0 {
		_ = json.Unmarshal(rsJSON, &d.RegistryStatus)
	}

	return d, nil
}

func scanDomainRows(rows *sql.Rows) (*domain.Domain, error) {
	return scanDomain(rows)
}
