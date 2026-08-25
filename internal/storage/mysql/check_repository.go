package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"domain-monitor/internal/domain"
)

type CheckRepository struct {
	db *sql.DB
}

func NewCheckRepository(db *sql.DB) *CheckRepository {
	return &CheckRepository{db: db}
}

func (r *CheckRepository) Create(ctx context.Context, c *domain.DomainCheck) error {
	query := `
		INSERT INTO domain_checks (
			domain_id, status, registered, available, registrar, expires_at,
			days_until_expiration, nameservers, registry_status, provider,
			http_status, response_time_ms, error_code, error_message, checked_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	nsJSON, _ := json.Marshal(c.Nameservers)
	rsJSON, _ := json.Marshal(c.RegistryStatus)

	res, err := r.db.ExecContext(ctx, query,
		c.DomainID, c.Status, c.Registered, c.Available, c.Registrar, c.ExpiresAt,
		c.DaysUntilExpiration, nsJSON, rsJSON, c.Provider,
		c.HTTPStatus, c.ResponseTimeMS, c.ErrorCode, c.ErrorMessage,
		c.CheckedAt, time.Now().UTC(),
	)
	if err != nil {
		return err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	c.ID = uint64(id)
	return nil
}

func (r *CheckRepository) ListByDomain(ctx context.Context, domainID uint64, limit, offset int) ([]*domain.DomainCheck, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	query := `
		SELECT id, domain_id, status, registered, available, registrar, expires_at,
		       days_until_expiration, nameservers, registry_status, provider,
		       http_status, response_time_ms, error_code, error_message, checked_at, created_at
		FROM domain_checks
		WHERE domain_id = ?
		ORDER BY checked_at DESC
		LIMIT ? OFFSET ?`

	rows, err := r.db.QueryContext(ctx, query, domainID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var checks []*domain.DomainCheck
	for rows.Next() {
		c := &domain.DomainCheck{}
		var nsJSON, rsJSON []byte
		var reg, avail sql.NullBool
		var registrar, provider, errCode, errMsg sql.NullString
		var expAt sql.NullTime
		var days sql.NullInt32
		var httpStatus sql.NullInt32
		var respTime sql.NullInt64

		err := rows.Scan(
			&c.ID, &c.DomainID, &c.Status, &reg, &avail, &registrar, &expAt,
			&days, &nsJSON, &rsJSON, &provider,
			&httpStatus, &respTime, &errCode, &errMsg, &c.CheckedAt, &c.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		if reg.Valid {
			v := reg.Bool
			c.Registered = &v
		}
		if avail.Valid {
			v := avail.Bool
			c.Available = &v
		}
		if registrar.Valid {
			c.Registrar = &registrar.String
		}
		if provider.Valid {
			c.Provider = &provider.String
		}
		if errCode.Valid {
			c.ErrorCode = &errCode.String
		}
		if errMsg.Valid {
			c.ErrorMessage = &errMsg.String
		}
		if expAt.Valid {
			c.ExpiresAt = &expAt.Time
		}
		if days.Valid {
			v := int(days.Int32)
			c.DaysUntilExpiration = &v
		}
		if httpStatus.Valid {
			v := int(httpStatus.Int32)
			c.HTTPStatus = &v
		}
		if respTime.Valid {
			c.ResponseTimeMS = &respTime.Int64
		}

		if len(nsJSON) > 0 {
			_ = json.Unmarshal(nsJSON, &c.Nameservers)
		}
		if len(rsJSON) > 0 {
			_ = json.Unmarshal(rsJSON, &c.RegistryStatus)
		}

		checks = append(checks, c)
	}

	return checks, nil
}
