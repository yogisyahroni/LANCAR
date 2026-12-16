package repository

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"
)

// verifyBoardingPINForTransition enforces the RH-011 boarding PIN gate on the
// driver_arrived -> on_trip edge. It must run inside the transition
// transaction so attempts, locking, and the state advance stay atomic.
// The plaintext PIN is never logged; only its HMAC hash is compared.
func (r *postgresRepo) verifyBoardingPINForTransition(ctx context.Context, tx *sql.Tx, order lockedOrderTransition, request domain.OrderTransitionRequest) error {
	if order.BoardingPINHash.String == "" {
		// A ride order without a PIN can never pass this edge: fail closed
		// instead of silently downgrading the safety gate.
		return domain.ErrBoardingPINRequired
	}
	if request.BoardingPIN == "" {
		return domain.ErrBoardingPINRequired
	}
	if order.BoardingPINLockedUntil.Valid && time.Now().UTC().Before(order.BoardingPINLockedUntil.Time) {
		return domain.ErrBoardingPINLocked
	}

	match, err := domain.VerifyBoardingPIN(request.BoardingPIN, order.BoardingPINHash.String)
	if err != nil {
		// Pepper misconfiguration must fail closed, never open the gate.
		return fmt.Errorf("boarding pin verify: %w", err)
	}
	if match {
		if _, err := tx.ExecContext(ctx,
			`UPDATE orders SET boarding_pin_attempts = 0, boarding_pin_locked_until = NULL WHERE id = $1`,
			order.ID); err != nil {
			return fmt.Errorf("reset boarding pin attempts: %w", err)
		}
		// Jejak PIN yang berhasil diverifikasi dicatat, tetapi kegagalannya TIDAK
		// menggagalkan transisi.
		//
		// Alasannya berbeda dari jalur lain di berkas ini: di sini PIN-nya SUDAH
		// benar dan pemanggil berhak memulai perjalanan. Menolak transisi karena
		// satu baris audit gagal akan mengunci driver di titik jemput karena
		// masalah penyimpanan yang tidak ada hubungannya dengan keamanan.
		// Tetapi `_, _ =` membuatnya tak terlihat sama sekali, sehingga jejak yang
		// bolong tidak pernah ketahuan; kegagalannya kini dicatat.
		if _, eventErr := tx.ExecContext(ctx,
			`INSERT INTO ride_boarding_pin_events (order_id, courier_id, event, attempts) VALUES ($1, NULLIF($2, '')::uuid, 'pin_verified', 0)`,
			order.ID, request.ActorID); eventErr != nil {
			slog.ErrorContext(ctx, "ride boarding pin verified event not recorded",
				"order_id", order.ID, "actor_id", request.ActorID, "error", eventErr)
		}
		return nil
	}

	// Wrong PIN: apply the pure attempt policy, persist the new state, and
	// record the antifraud signal exactly on the lock transition.
	policy := domain.EvaluateBoardingPINAttempt(order.BoardingPINAttempts, nullableTimePtr(order.BoardingPINLockedUntil), time.Now().UTC(), rideBoardingPINMaxAttempts())
	if !policy.Allowed {
		if policy.ShouldLock && policy.LockedUntil != nil {
			if _, err := tx.ExecContext(ctx,
				`UPDATE orders SET boarding_pin_attempts = $2, boarding_pin_locked_until = $3 WHERE id = $1`,
				order.ID, policy.NewAttempts, *policy.LockedUntil); err != nil {
				return fmt.Errorf("lock boarding pin: %w", err)
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO ride_boarding_pin_events (order_id, courier_id, event, attempts) VALUES ($1, NULLIF($2, '')::uuid, 'pin_locked', $3)`,
				order.ID, request.ActorID, policy.NewAttempts); err != nil {
				return fmt.Errorf("record boarding pin lock signal: %w", err)
			}
			telemetry.Default().RecordBoardingPINLocked()
			return domain.ErrBoardingPINLocked
		}
		telemetry.Default().RecordBoardingPINInvalid()
		return domain.ErrBoardingPINInvalid
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE orders SET boarding_pin_attempts = $2 WHERE id = $1`,
		order.ID, policy.NewAttempts); err != nil {
		return fmt.Errorf("record boarding pin attempt: %w", err)
	}
	telemetry.Default().RecordBoardingPINInvalid()
	return domain.ErrBoardingPINInvalid
}

// rideBoardingPINMaxAttempts reads the configured attempt limit with the
// conservative UNVERIFIED default (keputusan 2.15: 3 percobaan).
func rideBoardingPINMaxAttempts() int {
	if raw := strings.TrimSpace(os.Getenv("RIDE_BOARDING_PIN_MAX_ATTEMPTS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return n
		}
	}
	return domain.DefaultBoardingPINMaxAttempts
}

func nullableTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time
	return &t
}

// isBoardingPINGateError reports whether the error is a boarding-PIN gate
// outcome (as opposed to an infrastructure failure): gate outcomes leave the
// order status untouched, so the transaction carrying attempt counters may be
// committed before the error propagates.
func isBoardingPINGateError(err error) bool {
	return err != nil && (err.Error() == domain.ErrBoardingPINRequired.Error() ||
		err.Error() == domain.ErrBoardingPINInvalid.Error() ||
		err.Error() == domain.ErrBoardingPINLocked.Error())
}
