package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"domain-monitor/internal/domain"
)

type NotificationRepository struct {
	db *sql.DB
}

func NewNotificationRepository(db *sql.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// ShouldSend checks if a notification with given channel, type, and identifier was already sent
func (r *NotificationRepository) ShouldSend(ctx context.Context, domainID uint64, channel, notifType, identifier string) (bool, error) {
	query := `
		SELECT COUNT(*) FROM domain_notifications
		WHERE domain_id = ? AND channel = ? AND type = ? AND identifier = ? AND sent_at IS NOT NULL`

	var count int
	err := r.db.QueryRowContext(ctx, query, domainID, channel, notifType, identifier).Scan(&count)
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

func (r *NotificationRepository) RecordNotification(ctx context.Context, n *domain.DomainNotification) error {
	query := `
		INSERT INTO domain_notifications (
			domain_id, channel, type, identifier, event_id, payload, sent_at, failed_at, attempts, last_error, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			attempts = attempts + 1,
			sent_at = VALUES(sent_at),
			failed_at = VALUES(failed_at),
			last_error = VALUES(last_error)`

	payloadJSON, _ := json.Marshal(n.Payload)

	res, err := r.db.ExecContext(ctx, query,
		n.DomainID, n.Channel, n.Type, n.Identifier, n.EventID, payloadJSON,
		n.SentAt, n.FailedAt, n.Attempts, n.LastError, time.Now().UTC(),
	)
	if err != nil {
		return err
	}

	id, err := res.LastInsertId()
	if err == nil && id > 0 {
		n.ID = uint64(id)
	}
	return nil
}

func (r *NotificationRepository) MarkSent(ctx context.Context, id uint64) error {
	query := `UPDATE domain_notifications SET sent_at = ?, failed_at = NULL WHERE id = ?`
	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), id)
	return err
}

func (r *NotificationRepository) MarkFailed(ctx context.Context, id uint64, errStr string) error {
	query := `UPDATE domain_notifications SET failed_at = ?, last_error = ?, attempts = attempts + 1 WHERE id = ?`
	_, err := r.db.ExecContext(ctx, query, time.Now().UTC(), errStr, id)
	return err
}
