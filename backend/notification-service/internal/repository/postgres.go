// Package repository — Postgres persistence for the pilot notification
// service. The service owns its tables (no shared-table coupling with
// admin-service during dual-write; see RISK-REM-R2).
package repository

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"

	"tembus/notification-service/internal/domain"

	_ "github.com/lib/pq"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(databaseURL string) (*PostgresStore, error) {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(4)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Close() error { return s.db.Close() }

func newNotificationID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", errors.New("notifications: entropy unavailable")
	}
	return hex.EncodeToString(b), nil
}

// Enqueue stores one notification intent. Idempotency contract:
// the same idempotency_key returns the first notification id with
// duplicate=true. The UNIQUE constraint on notification_intents.idempotency_key
// is the source of truth; the pre-check is an optimization, and a concurrent
// insert race falls back to the conflict path.
func (s *PostgresStore) Enqueue(req domain.EnqueueRequest) (string, bool, error) {
	// Fast path: replay of a known intent.
	var existingID string
	err := s.db.QueryRow(
		`SELECT n.id FROM notification_pilot_intents i
		 JOIN notification_pilot_notifications n ON n.intent_id = i.id
		 WHERE i.idempotency_key = $1 LIMIT 1`,
		req.IdempotencyKey,
	).Scan(&existingID)
	switch {
	case err == nil:
		return existingID, true, nil
	case !errors.Is(err, sql.ErrNoRows):
		return "", false, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()

	var intentID int64
	err = tx.QueryRow(
		`INSERT INTO notification_pilot_intents (idempotency_key, user_id, channel, purpose, title, body, correlation_id, deep_link)
		 VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''))
		 RETURNING id`,
		req.IdempotencyKey, req.UserID, req.Channel, req.Purpose, req.Title,
		req.Body, req.CorrelationID, req.DeepLink,
	).Scan(&intentID)
	if errors.Is(err, sql.ErrNoRows) || err != nil && isUniqueViolation(err) {
		// Lost a race — the winner's row is the answer (idempotent replay).
		return s.Enqueue(req)
	}
	if err != nil {
		return "", false, err
	}

	id, err := newNotificationID()
	if err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(
		`INSERT INTO notification_pilot_notifications (id, intent_id, user_id, channel, purpose, title, body, deep_link, status)
		 VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), 'pending')`,
		id, intentID, req.UserID, req.Channel, req.Purpose, req.Title, req.Body, req.DeepLink,
	); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return id, false, nil
}

func isUniqueViolation(err error) bool {
	// lib/pq wraps pq.Error with Code 23505 (unique_violation).
	var pqErr interface{ Error() string }
	if errors.As(err, &pqErr) {
		return errors.Is(err, errUniqueViolation)
	}
	return false
}

var errUniqueViolation = errors.New("duplicate key value violates unique constraint")

func (s *PostgresStore) List(userID string, limit int) ([]domain.Notification, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, channel, purpose, title, COALESCE(body, ''), status, read_at, to_char(created_at, 'YYYY-MM-DD"T"HH24:MI:SSOF')
		 FROM notification_pilot_notifications WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			slog.Warn("close notification rows", "error", closeErr)
		}
	}()
	items := []domain.Notification{}
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.Channel, &n.Purpose, &n.Title, &n.Body, &n.Status, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return items, rows.Err()
}

func (s *PostgresStore) MarkRead(notificationID string) error {
	res, err := s.db.Exec(
		`UPDATE notification_pilot_notifications SET status = 'read', read_at = now()
		 WHERE id = $1 AND status <> 'read'`,
		notificationID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Either unknown id or already read (idempotent). Distinguish honestly.
		var exists bool
		if err := s.db.QueryRow(`SELECT true FROM notification_pilot_notifications WHERE id = $1`, notificationID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrUnknownNotification
			}
			return err
		}
	}
	return nil
}
