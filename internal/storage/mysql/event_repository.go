package mysql

import (
	"context"
	"database/sql"
	"encoding/json"

	"domain-monitor/internal/domain"
)

type EventRepository struct {
	db *sql.DB
}

func NewEventRepository(db *sql.DB) *EventRepository {
	return &EventRepository{db: db}
}

func (r *EventRepository) Create(ctx context.Context, e *domain.DomainEvent) error {
	query := `
		INSERT INTO domain_events (domain_id, event_type, old_value, new_value, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`

	oldJSON, _ := json.Marshal(e.OldValue)
	newJSON, _ := json.Marshal(e.NewValue)
	metaJSON, _ := json.Marshal(e.Metadata)

	res, err := r.db.ExecContext(ctx, query, e.DomainID, e.EventType, oldJSON, newJSON, metaJSON, e.CreatedAt)
	if err != nil {
		return err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	e.ID = uint64(id)
	return nil
}

func (r *EventRepository) CreateBatch(ctx context.Context, events []domain.DomainEvent) error {
	if len(events) == 0 {
		return nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
		INSERT INTO domain_events (domain_id, event_type, old_value, new_value, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`

	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range events {
		oldJSON, _ := json.Marshal(e.OldValue)
		newJSON, _ := json.Marshal(e.NewValue)
		metaJSON, _ := json.Marshal(e.Metadata)

		if _, err := stmt.ExecContext(ctx, e.DomainID, e.EventType, oldJSON, newJSON, metaJSON, e.CreatedAt); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *EventRepository) ListByDomain(ctx context.Context, domainID uint64, limit, offset int) ([]*domain.DomainEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	query := `
		SELECT id, domain_id, event_type, old_value, new_value, metadata, created_at
		FROM domain_events
		WHERE domain_id = ?
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?`

	rows, err := r.db.QueryContext(ctx, query, domainID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*domain.DomainEvent
	for rows.Next() {
		e := &domain.DomainEvent{}
		var oldJSON, newJSON, metaJSON []byte

		if err := rows.Scan(&e.ID, &e.DomainID, &e.EventType, &oldJSON, &newJSON, &metaJSON, &e.CreatedAt); err != nil {
			return nil, err
		}

		if len(oldJSON) > 0 {
			_ = json.Unmarshal(oldJSON, &e.OldValue)
		}
		if len(newJSON) > 0 {
			_ = json.Unmarshal(newJSON, &e.NewValue)
		}
		if len(metaJSON) > 0 {
			_ = json.Unmarshal(metaJSON, &e.Metadata)
		}

		events = append(events, e)
	}

	return events, nil
}
