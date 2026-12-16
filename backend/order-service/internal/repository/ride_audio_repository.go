package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"tembus/order-service/internal/domain"
)

// rideAudioMetaColumns adalah kolom metadata yang dipakai baik oleh
// GetRideAudioRecording maupun LoadRideAudioCiphertext. Disatukan supaya dua
// pembacaan tidak bisa berbeda pendapat soal apa itu "isi rekaman ada".
const rideAudioMetaColumns = `
	id::text, order_id::text, courier_id::text, status,
	incident_id::text, retention_until, purged_at, sha256, size_bytes,
	duration_seconds, content_type, recorded_at,
	(ciphertext IS NOT NULL)`

// OpenRideAudioSession membuka satu sesi rekaman untuk satu order.
//
// UNIQUE(order_id) adalah penjaga konkurensi: dua permintaan start yang datang
// bersamaan (double tap, atau retry setelah timeout) akan menghasilkan satu
// baris, dan yang kalah mendapat ErrConflict alih-alih menimpa retention_until
// milik sesi yang sudah berjalan.
func (r *postgresRepo) OpenRideAudioSession(ctx context.Context, orderID, courierID string, retentionUntil time.Time) error {
	query := `
		INSERT INTO ride_audio_recordings (order_id, courier_id, status, retention_until)
		VALUES ($1, $2, 'RECORDING', $3)
		ON CONFLICT (order_id) DO NOTHING
		RETURNING id`
	var id string
	if err := r.db.QueryRowContext(ctx, query, orderID, courierID, retentionUntil).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: order ini sudah punya sesi rekaman", domain.ErrConflict)
		}
		return err
	}
	return nil
}

// SaveRideAudioConsent menyimpan persetujuan satu pihak.
//
// Duplikat dianggap sukses, bukan konflik: retry dari klien yang kehilangan
// respons tidak boleh membuat penumpang atau kurir dianggap menolak. Timestamp
// pertama yang dipertahankan (DO NOTHING) karena yang perlu dibuktikan adalah
// kapan orang itu setuju, bukan kapan request terakhir diterima.
func (r *postgresRepo) SaveRideAudioConsent(ctx context.Context, consent domain.RideAudioConsent) error {
	query := `
		INSERT INTO ride_audio_consents (order_id, party, user_id, policy_version)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (order_id, party) DO NOTHING`
	_, err := r.db.ExecContext(ctx, query, consent.OrderID, string(consent.Party), consent.UserID, consent.PolicyVersion)
	return err
}

// ListRideAudioConsents membaca persetujuan seorang order, urut waktu agar
// urutan persetujuan bisa dibuktikan saat audit.
func (r *postgresRepo) ListRideAudioConsents(ctx context.Context, orderID string) ([]domain.RideAudioConsent, error) {
	query := `
		SELECT order_id::text, party, user_id::text, policy_version
		FROM ride_audio_consents
		WHERE order_id = $1
		ORDER BY consented_at`
	rows, err := r.readDB.QueryContext(ctx, query, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.RideAudioConsent
	for rows.Next() {
		var c domain.RideAudioConsent
		if err := rows.Scan(&c.OrderID, &c.Party, &c.UserID, &c.PolicyVersion); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// StoreRideAudioUpload menyimpan ciphertext dan menandai sesi UPLOADED.
//
// Retry dengan isi yang sama dianggap sukses supaya klien yang kehilangan
// respons tidak dipaksa merekam ulang. Retry dengan isi berbeda pada sesi yang
// sudah UPLOADED ditolak: satu perjalanan hanya punya satu rekaman, dan
// menimpa rekaman pertama akan menghapus bukti yang mungkin sudah ditinjau.
func (r *postgresRepo) StoreRideAudioUpload(ctx context.Context, upload domain.RideAudioUpload) error {
	query := `
		UPDATE ride_audio_recordings
		SET status = 'UPLOADED',
			ciphertext = $2,
			nonce = $3,
			key_version = $4,
			sha256 = $5,
			size_bytes = $6,
			duration_seconds = $7,
			content_type = $8,
			recorded_at = $9,
			updated_at = now()
		WHERE order_id = $1 AND status = 'RECORDING' AND purged_at IS NULL`
	res, err := r.db.ExecContext(ctx, query,
		upload.OrderID, upload.Ciphertext, upload.Nonce, upload.KeyVersion,
		upload.SHA256, upload.SizeBytes, upload.DurationSeconds,
		upload.ContentType, upload.RecordedAt,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	var status string
	var sha sql.NullString
	if err := r.readDB.QueryRowContext(ctx,
		`SELECT status, sha256 FROM ride_audio_recordings WHERE order_id = $1`, upload.OrderID,
	).Scan(&status, &sha); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: sesi rekaman tidak ditemukan", domain.ErrNotFound)
		}
		return err
	}
	if status == string(domain.RideAudioStatusUploaded) && sha.Valid && sha.String == upload.SHA256 {
		return nil
	}
	return fmt.Errorf("%w: sesi rekaman sudah diunggah atau sudah dihapus", domain.ErrConflict)
}

// GetRideAudioRecording membaca metadata rekaman satu order.
func (r *postgresRepo) GetRideAudioRecording(ctx context.Context, orderID string) (domain.RideAudioRecordingMeta, error) {
	query := `SELECT ` + rideAudioMetaColumns + ` FROM ride_audio_recordings WHERE order_id = $1`
	meta, err := scanRideAudioMeta(r.readDB.QueryRowContext(ctx, query, orderID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.RideAudioRecordingMeta{}, fmt.Errorf("%w: rekaman tidak ditemukan", domain.ErrNotFound)
		}
		return domain.RideAudioRecordingMeta{}, err
	}
	return meta, nil
}

// LoadRideAudioCiphertext membaca isi terenkripsi beserta nonce dan versi kunci.
// Baris yang sudah dipurge tidak punya ciphertext, jadi tidak akan pernah
// dikembalikan di sini, berapa pun statusnya.
func (r *postgresRepo) LoadRideAudioCiphertext(ctx context.Context, orderID string) (domain.RideAudioPlayback, error) {
	query := `SELECT ` + rideAudioMetaColumns + `, ciphertext, nonce, key_version
		FROM ride_audio_recordings
		WHERE order_id = $1 AND ciphertext IS NOT NULL AND nonce IS NOT NULL`
	row := r.readDB.QueryRowContext(ctx, query, orderID)

	var meta domain.RideAudioRecordingMeta
	var status string
	var incidentID, sha sql.NullString
	var purgedAt, recordedAt sql.NullTime
	var sizeBytes sql.NullInt64
	var duration, keyVersion sql.NullInt32
	var ciphertext, nonce []byte
	if err := row.Scan(
		&meta.ID, &meta.OrderID, &meta.CourierID, &status,
		&incidentID, &meta.RetentionUntil, &purgedAt, &sha, &sizeBytes,
		&duration, &meta.ContentType, &recordedAt, &meta.HasCiphertext,
		&ciphertext, &nonce, &keyVersion,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.RideAudioPlayback{}, fmt.Errorf("%w: isi rekaman tidak ada", domain.ErrRideAudioNotPlayable)
		}
		return domain.RideAudioPlayback{}, err
	}

	meta.Status = domain.RideAudioStatus(status)
	if incidentID.Valid {
		meta.IncidentID = &incidentID.String
	}
	if sha.Valid {
		meta.SHA256 = &sha.String
	}
	if sizeBytes.Valid {
		meta.SizeBytes = &sizeBytes.Int64
	}
	if duration.Valid {
		d := int(duration.Int32)
		meta.DurationSeconds = &d
	}
	if purgedAt.Valid {
		meta.PurgedAt = &purgedAt.Time
	}
	if recordedAt.Valid {
		meta.RecordedAt = &recordedAt.Time
	}
	return domain.RideAudioPlayback{
		Meta:       meta,
		Ciphertext: ciphertext,
		Nonce:      nonce,
		KeyVersion: int(keyVersion.Int32),
	}, nil
}

func scanRideAudioMeta(row *sql.Row) (domain.RideAudioRecordingMeta, error) {
	var meta domain.RideAudioRecordingMeta
	var status string
	var incidentID, sha sql.NullString
	var purgedAt, recordedAt sql.NullTime
	var sizeBytes sql.NullInt64
	var duration sql.NullInt32
	if err := row.Scan(
		&meta.ID, &meta.OrderID, &meta.CourierID, &status,
		&incidentID, &meta.RetentionUntil, &purgedAt, &sha, &sizeBytes,
		&duration, &meta.ContentType, &recordedAt, &meta.HasCiphertext,
	); err != nil {
		return domain.RideAudioRecordingMeta{}, err
	}
	meta.Status = domain.RideAudioStatus(status)
	if incidentID.Valid {
		meta.IncidentID = &incidentID.String
	}
	if sha.Valid {
		meta.SHA256 = &sha.String
	}
	if sizeBytes.Valid {
		meta.SizeBytes = &sizeBytes.Int64
	}
	if duration.Valid {
		d := int(duration.Int32)
		meta.DurationSeconds = &d
	}
	if purgedAt.Valid {
		meta.PurgedAt = &purgedAt.Time
	}
	if recordedAt.Valid {
		meta.RecordedAt = &recordedAt.Time
	}
	return meta, nil
}

// AttachRideAudioIncident menautkan rekaman ke laporan insiden.
//
// Idempotent untuk insiden yang sama, dan menolak mengganti tautan: kalau
// rekaman sudah dipakai untuk meninjau insiden A, menautkannya ke insiden B akan
// membuat bukti A hilang dari pemeriksaan tanpa jejak.
func (r *postgresRepo) AttachRideAudioIncident(ctx context.Context, orderID, incidentID string) error {
	query := `
		UPDATE ride_audio_recordings
		SET incident_id = $2, updated_at = now()
		WHERE order_id = $1 AND (incident_id IS NULL OR incident_id = $2)`
	res, err := r.db.ExecContext(ctx, query, orderID, incidentID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}

	var existing string
	if err := r.readDB.QueryRowContext(ctx,
		`SELECT COALESCE(incident_id::text, '') FROM ride_audio_recordings WHERE order_id = $1`, orderID,
	).Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: rekaman tidak ditemukan", domain.ErrNotFound)
		}
		return err
	}
	return fmt.Errorf("%w: rekaman sudah ditautkan ke insiden lain", domain.ErrConflict)
}

// PurgeExpiredRideAudio mengosongkan isi rekaman yang lewat retensi dan belum
// ditautkan ke laporan insiden.
//
// Ciphertext, nonce, dan status diubah dalam satu UPDATE: kalau hanya
// purged_at yang diisi, isi audio tetap ada di tabel dan janji retensi menjadi
// bohong. LIMIT menjaga satu siklus worker tidak mengunci tabel terlalu lama
// ketika banyak rekaman kedaluwarsa sekaligus.
func (r *postgresRepo) PurgeExpiredRideAudio(ctx context.Context, now time.Time, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 100
	}
	query := `
		UPDATE ride_audio_recordings
		SET ciphertext = NULL, nonce = NULL, status = 'PURGED',
			purged_at = now(), updated_at = now()
		WHERE id IN (
			SELECT id FROM ride_audio_recordings
			WHERE retention_until < $1 AND purged_at IS NULL AND incident_id IS NULL
			ORDER BY retention_until
			LIMIT $2
		)
		AND purged_at IS NULL AND incident_id IS NULL`
	res, err := r.db.ExecContext(ctx, query, now, batchSize)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// WriteRideAudioAudit mencatat satu akses rekaman ke audit_logs.
//
// Ini satu-satunya jejak bahwa seseorang mendengarkan suara orang lain, jadi
// kegagalan menulis audit harus menggagalkan akses, bukan diabaikan (pemanggil
// di service memakai urutan: audit dulu, baru buka ciphertext).
func (r *postgresRepo) WriteRideAudioAudit(ctx context.Context, actorID, action, orderID string, payload []byte) error {
	query := `INSERT INTO audit_logs (actor_id, action, target_id, payload) VALUES ($1, $2, $3, $4)`
	_, err := r.db.ExecContext(ctx, query, actorID, action, orderID, string(payload))
	return err
}
