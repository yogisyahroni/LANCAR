// Package retention provides configurable data retention cleanup.
//
// Configuration via environment variables:
//
//	RETENTION_TRACKING_DAYS       — max age for GPS tracking data (default: 30)
//	RETENTION_NOTIFICATIONS_DAYS  — max age for push notifications (default: 90)
//	RETENTION_AUDIT_LOGS_DAYS     — max age for audit/security logs (default: 365)
//	RETENTION_PASSENGER_PHONE_DAYS — max age for another person's phone number
//	                                on a booked ride (default: 30)
//	RETENTION_CLEANUP_INTERVAL_H  — cleanup interval in hours (default: 24)
//	RETENTION_BATCH_SIZE          — max rows per cleanup batch (default: 1000)
//	RETENTION_ENABLED             — enable/disable cleanup (default: true)
package worker

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"tembus/order-service/internal/repository"
)

type CleanupConfig struct {
	TrackingDays      int
	NotificationsDays int
	AuditLogsDays     int
	// PassengerPhoneDays adalah berapa lama nomor telepon penumpang yang dipesan
	// orang lain boleh disimpan setelah perjalanannya final.
	//
	// Ini data pribadi pihak ketiga yang tidak membuka aplikasi kita, jadi ia
	// tidak boleh disimpan selama riwayat perjalanan. Nama tetap disimpan karena
	// dibutuhkan untuk menjawab "siapa yang menaiki kendaraan ini" pada sengketa;
	// nomor tidak punya kegunaan setelah perjalanan selesai.
	PassengerPhoneDays int
	CleanupIntervalH   int
	BatchSize          int
	Enabled            bool
}

// LoadConfig reads retention configuration from environment variables.
func LoadConfig() CleanupConfig {
	return CleanupConfig{
		TrackingDays:       envInt("RETENTION_TRACKING_DAYS", 30),
		NotificationsDays:  envInt("RETENTION_NOTIFICATIONS_DAYS", 90),
		AuditLogsDays:      envInt("RETENTION_AUDIT_LOGS_DAYS", 365),
		PassengerPhoneDays: envInt("RETENTION_PASSENGER_PHONE_DAYS", 30),
		CleanupIntervalH:   envInt("RETENTION_CLEANUP_INTERVAL_H", 24),
		BatchSize:          envInt("RETENTION_BATCH_SIZE", 1000),
		Enabled:            strings.ToLower(os.Getenv("RETENTION_ENABLED")) != "false",
	}
}

// StartCleanupWorker runs a background goroutine that periodically executes
// data retention cleanup based on the configured TTLs.
func StartCleanupWorker(db *sql.DB) {
	cfg := LoadConfig()
	if !cfg.Enabled {
		log.Println("[retention] Cleanup worker disabled (RETENTION_ENABLED=false)")
		return
	}

	interval := time.Duration(cfg.CleanupIntervalH) * time.Hour
	log.Printf("[retention] Starting cleanup worker — interval=%v tracking=%dd notifications=%dd audit=%dd batch=%d",
		interval, cfg.TrackingDays, cfg.NotificationsDays, cfg.AuditLogsDays, cfg.BatchSize)

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		// Run once at startup
		runCleanup(db, cfg)

		for range ticker.C {
			runCleanup(db, cfg)
		}
	}()
}

func runCleanup(db *sql.DB, cfg CleanupConfig) {
	start := time.Now()
	totalDeleted := 0

	// 1. Cleanup GPS tracking data
	deleted, err := cleanupTable(db, "courier_location_history",
		"recorded_at", cfg.TrackingDays, cfg.BatchSize)
	if err != nil {
		log.Printf("[retention] Failed to cleanup courier_location_history: %v", err)
	} else {
		totalDeleted += deleted
	}

	// 2. Cleanup push notification history
	deleted, err = cleanupTable(db, "push_notification_history",
		"created_at", cfg.NotificationsDays, cfg.BatchSize)
	if err != nil {
		log.Printf("[retention] Failed to cleanup push_notification_history: %v", err)
	} else {
		totalDeleted += deleted
	}

	// 3. Cleanup audit/security logs through the SECURITY DEFINER maintenance
	// function. The order service must never receive direct DELETE access to the
	// canonical audit stream.
	deleted, err = cleanupAuditLogs(db, cfg.AuditLogsDays, cfg.BatchSize)
	if err != nil {
		log.Printf("[retention] Failed to cleanup audit_logs: %v", err)
	} else {
		totalDeleted += deleted
	}

	// 4. Cleanup expired OTP codes
	deleted, err = cleanupTable(db, "otp_codes",
		"expires_at", 1, cfg.BatchSize) // OTP expires after 1 day max
	if err != nil {
		log.Printf("[retention] Failed to cleanup otp_codes: %v", err)
	} else {
		totalDeleted += deleted
	}

	// 5. Cleanup expired sessions
	deleted, err = cleanupTable(db, "sessions",
		"expires_at", 7, cfg.BatchSize) // Sessions older than 7 days past expiry
	if err != nil {
		log.Printf("[retention] Failed to cleanup sessions: %v", err)
	} else {
		totalDeleted += deleted
	}

	// 6. F6: hapus nomor telepon penumpang yang dipesan orang lain.
	//
	// Ini satu-satunya kategori di sini yang menghapus NILAI, bukan baris: riwayat
	// perjalanan tetap utuh dan nama penumpang tetap ada untuk menjawab sengketa,
	// tetapi nomor teleponnya hilang setelah kegunaannya habis. Nomor itu milik
	// orang yang tidak pernah membuka aplikasi kita, jadi menyimpannya selama
	// riwayat perjalanan bukan pilihan yang dapat dipertahankan.
	//
	// Memakai fungsi repository yang sudah teruji (dan sudah menghormati status
	// final order) alih-alih menulis SQL kedua di sini.
	if cfg.PassengerPhoneDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -cfg.PassengerPhoneDays)
		purged, purgeErr := purgeExpiredPassengerPhones(db, cutoff)
		if purgeErr != nil {
			log.Printf("[retention] Failed to purge passenger phone numbers: %v", purgeErr)
		} else if purged > 0 {
			log.Printf("[retention] Purged %d passenger phone numbers older than %d days", purged, cfg.PassengerPhoneDays)
		}
	}

	elapsed := time.Since(start)
	log.Printf("[retention] Cleanup complete — %d rows deleted in %v", totalDeleted, elapsed)
}

func cleanupAuditLogs(db *sql.DB, maxAgeDays, batchSize int) (int, error) {
	var deleted int64
	if err := db.QueryRow("SELECT public.tembus_cleanup_audit_logs($1::integer, $2::integer)", maxAgeDays, batchSize).Scan(&deleted); err != nil {
		return 0, err
	}
	return int(deleted), nil
}

// purgeExpiredPassengerPhones membersihkan nomor telepon penumpang yang dipesan
// orang lain untuk order yang sudah final sebelum `cutoff`.
//
// Membungkus repository alih-alih menulis UPDATE di sini: aturan "hanya order
// final, dan hanya nomornya — bukan riwayatnya" sudah ditegakkan dan diuji di
// repository. Menyalinnya ke sini berarti dua tempat yang bisa berbeda pendapat
// tentang kapan data pribadi boleh dihapus.
func purgeExpiredPassengerPhones(db *sql.DB, cutoff time.Time) (int64, error) {
	repo := repository.NewRideBookedPassengerRepository(db)
	return repo.PurgeExpiredRideBookedPassengerPhones(context.Background(), cutoff)
}

func cleanupTable(db *sql.DB, table, column string, maxAgeDays, batchSize int) (int, error) {
	cutoff := time.Now().AddDate(0, 0, -maxAgeDays)
	totalDeleted := 0

	for {
		// PostgreSQL does not support DELETE ... LIMIT directly. Select a bounded
		// ctid batch first, then delete exactly those rows in one statement.
		query := fmt.Sprintf(
			"WITH batch AS (SELECT ctid FROM %s WHERE %s < $1 LIMIT $2) DELETE FROM %s AS target USING batch WHERE target.ctid = batch.ctid",
			table, column, table,
		)

		result, err := db.Exec(query, cutoff, batchSize)
		if err != nil {
			// Table might not exist — don't fail the entire cleanup
			if strings.Contains(err.Error(), "does not exist") ||
				strings.Contains(err.Error(), "no such table") {
				return 0, nil
			}
			return totalDeleted, err
		}

		rows, _ := result.RowsAffected()
		totalDeleted += int(rows)

		if rows < int64(batchSize) {
			break // No more rows to delete
		}

		// Brief pause between batches to not overload DB
		time.Sleep(100 * time.Millisecond)
	}

	return totalDeleted, nil
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return fallback
	}
	return v
}
