package repository

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"tembus/auth-service/internal/domain"
	"time"

	"github.com/lib/pq"
)

type postgresRepo struct {
	db     *sql.DB // writer
	readDB *sql.DB // reader
}

func NewPostgresRepository(db, readDB *sql.DB) *postgresRepo {
	return &postgresRepo{
		db:     db,
		readDB: readDB,
	}
}

// User Repository Implementation
func (r *postgresRepo) GetByPhoneNumber(ctx context.Context, phoneNumber string) (*domain.User, error) {
	query := `
		SELECT id, phone_number, email, full_name, photo_url, role, status, referral_code, referred_by, password_hash, pin_hash, is_verified, 
			   totp_secret, is_2fa_enabled, totp_backup_codes, last_login_at, store_name, default_pickup_address, awb_sender_name, awb_sender_code,
			   profile_photo_locked_at, profile_photo_set_by, bank_code, bank_account_number, bank_account_name, bank_verified, created_at, updated_at, gender 
		FROM users
		WHERE phone_number = $1 OR email = $1
		ORDER BY
			CASE
				WHEN email = $1 THEN 0
				WHEN phone_number = $1 THEN 1
				ELSE 2
			END,
			created_at DESC
		LIMIT 1`
	user := &domain.User{}
	err := r.readDB.QueryRowContext(ctx, query, phoneNumber).Scan(
		&user.ID, &user.PhoneNumber, &user.Email, &user.FullName, &user.PhotoURL, &user.Role, &user.Status,
		&user.ReferralCode, &user.ReferredBy, &user.PasswordHash, &user.PINHash, &user.IsVerified,
		&user.TOTPSecret, &user.Is2FAEnabled, pq.Array(&user.TOTPBackupCodes), &user.LastLoginAt, &user.StoreName, &user.DefaultPickupAddress, &user.AWBSenderName, &user.AWBSenderCode,
		&user.ProfilePhotoLockedAt, &user.ProfilePhotoSetBy, &user.BankName, &user.BankAccountNumber, &user.BankAccountHolder, &user.BankVerified, &user.CreatedAt, &user.UpdatedAt, &user.Gender,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *postgresRepo) GetByID(ctx context.Context, id string) (*domain.User, error) {
	query := `
		SELECT id, phone_number, email, full_name, photo_url, role, status, referral_code, referred_by, password_hash, pin_hash, is_verified, 
			   totp_secret, is_2fa_enabled, totp_backup_codes, last_login_at, store_name, default_pickup_address, awb_sender_name, awb_sender_code,
			   profile_photo_locked_at, profile_photo_set_by, bank_code, bank_account_number, bank_account_name, bank_verified, created_at, updated_at, gender 
		FROM users
		WHERE id = $1`
	user := &domain.User{}
	err := r.readDB.QueryRowContext(ctx, query, id).Scan(
		&user.ID, &user.PhoneNumber, &user.Email, &user.FullName, &user.PhotoURL, &user.Role, &user.Status,
		&user.ReferralCode, &user.ReferredBy, &user.PasswordHash, &user.PINHash, &user.IsVerified,
		&user.TOTPSecret, &user.Is2FAEnabled, pq.Array(&user.TOTPBackupCodes), &user.LastLoginAt, &user.StoreName, &user.DefaultPickupAddress, &user.AWBSenderName, &user.AWBSenderCode,
		&user.ProfilePhotoLockedAt, &user.ProfilePhotoSetBy, &user.BankName, &user.BankAccountNumber, &user.BankAccountHolder, &user.BankVerified, &user.CreatedAt, &user.UpdatedAt, &user.Gender,
	)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *postgresRepo) Create(ctx context.Context, user *domain.User) error {
	query := `INSERT INTO users (phone_number, email, full_name, role, status, is_verified, referral_code, password_hash, store_name, default_pickup_address, awb_sender_name, awb_sender_code, gender, created_at, updated_at) 
			  VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15) RETURNING id`
	return r.db.QueryRowContext(ctx, query,
		user.PhoneNumber, user.Email, user.FullName, user.Role, user.Status, user.IsVerified, user.ReferralCode, user.PasswordHash, user.StoreName, user.DefaultPickupAddress, user.AWBSenderName, user.AWBSenderCode, user.Gender, time.Now(), time.Now(),
	).Scan(&user.ID)
}

func (r *postgresRepo) Update(ctx context.Context, user *domain.User) error {
	query := `UPDATE users SET full_name = $1, email = $2, photo_url = $3, store_name = $4, default_pickup_address = $5, awb_sender_name = $6, awb_sender_code = $7, updated_at = $8 WHERE id = $9`
	res, err := r.db.ExecContext(ctx, query, user.FullName, user.Email, user.PhotoURL, user.StoreName, user.DefaultPickupAddress, user.AWBSenderName, user.AWBSenderCode, time.Now(), user.ID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count > 0 {
		return nil
	}
	return sql.ErrNoRows
}

func (r *postgresRepo) MarkVerified(ctx context.Context, userID string) error {
	query := `UPDATE users SET is_verified = true, status = CASE WHEN status = 'pending_verification' THEN 'active' ELSE status END, updated_at = $1 WHERE id = $2`
	res, err := r.db.ExecContext(ctx, query, time.Now(), userID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count > 0 {
		return nil
	}
	return sql.ErrNoRows
}

// MarkPhoneVerified menyimpan bukti verifikasi nomor telepon (F7). Timestamp
// diisi saat OTP benar-benar diperiksa, bukan saat tombol kirim ditekan.
func (r *postgresRepo) MarkPhoneVerified(ctx context.Context, userID string) error {
	query := `UPDATE users SET phone_verified_at = $1, updated_at = $1 WHERE id = $2`
	res, err := r.db.ExecContext(ctx, query, time.Now(), userID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count > 0 {
		return nil
	}
	return sql.ErrNoRows
}

func (r *postgresRepo) UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error {
	query := `UPDATE users SET password_hash = $1, updated_at = $2 WHERE id = $3`
	res, err := r.db.ExecContext(ctx, query, passwordHash, time.Now(), userID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count > 0 {
		return nil
	}
	return sql.ErrNoRows
}

func (r *postgresRepo) UpdateLastLogin(ctx context.Context, userID string) error {
	query := `UPDATE users SET last_login_at = $1 WHERE id = $2`
	res, err := r.db.ExecContext(ctx, query, time.Now(), userID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count > 0 {
		return nil
	}
	return sql.ErrNoRows
}

func (r *postgresRepo) SetPIN(ctx context.Context, userID, pinHash string) error {
	query := `UPDATE users SET pin_hash = $1, updated_at = $2 WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, pinHash, time.Now(), userID)
	return err
}

func (r *postgresRepo) UpdatePhotoURL(ctx context.Context, userID, url string) error {
	query := `UPDATE users SET photo_url = $1, updated_at = $2 WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, url, time.Now(), userID)
	return err
}

// LockProfilePhoto sets the courier's official profile photo and locks it so the courier
// cannot change it themselves. Only callable by admins (enforced at service layer).
func (r *postgresRepo) LockProfilePhoto(ctx context.Context, courierUserID, setByAdminID, photoURL string) error {
	now := time.Now()
	query := `UPDATE users
		SET photo_url = $1,
		    profile_photo_locked_at = $2,
		    profile_photo_set_by = $3,
		    updated_at = $2
		WHERE id = $4 AND role = 'courier'`
	res, err := r.db.ExecContext(ctx, query, photoURL, now, setByAdminID, courierUserID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *postgresRepo) SetReferralCode(ctx context.Context, userID, code string) error {
	query := `UPDATE users SET referral_code = $1, updated_at = $2 WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, code, time.Now(), userID)
	return err
}

func (r *postgresRepo) UpdateRole(ctx context.Context, userID, role string) error {
	query := `UPDATE users SET role = $1, updated_at = $2 WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, role, time.Now(), userID)
	return err
}

func (r *postgresRepo) GetPermissionsByRole(ctx context.Context, role string) ([]string, error) {
	query := `SELECT p.name FROM permissions p 
			  JOIN role_permissions rp ON p.id = rp.permission_id 
			  WHERE rp.role = $1`
	rows, err := r.readDB.QueryContext(ctx, query, role)
	if err != nil {
		return nil, err
	}
	// Galat Close pada defer tidak bisa ditindak lanjuti; galat ITERASI dibaca
	// lewat rows.Err() di bawah supaya daftar izin yang terpotong tidak
	// dilaporkan sebagai sukses.
	defer func() { _ = rows.Close() }()

	var perms []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		perms = append(perms, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return perms, nil
}

func (r *postgresRepo) UpdateTOTP(ctx context.Context, userID string, secret string, backupCodes []string) error {
	query := `UPDATE users SET totp_secret = $1, totp_backup_codes = $2, updated_at = $3 WHERE id = $4`
	_, err := r.db.ExecContext(ctx, query, secret, backupCodes, time.Now(), userID)
	return err
}

func (r *postgresRepo) Enable2FA(ctx context.Context, userID string) error {
	query := `UPDATE users SET is_2fa_enabled = true, updated_at = $1 WHERE id = $2`
	_, err := r.db.ExecContext(ctx, query, time.Now(), userID)
	return err
}

func (r *postgresRepo) CheckAWBSenderName(ctx context.Context, name string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM users WHERE LOWER(awb_sender_name) = LOWER($1))`
	var exists bool
	err := r.readDB.QueryRowContext(ctx, query, name).Scan(&exists)
	return exists, err
}

// Session Repository Implementation
func (r *postgresRepo) CreateSession(ctx context.Context, s *domain.Session) error {
	query := `INSERT INTO user_sessions (user_id, refresh_token, device_id, device_info, expires_at, created_at, updated_at) 
			  VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`
	return r.db.QueryRowContext(ctx, query,
		s.UserID, s.RefreshToken, s.DeviceID, s.DeviceInfo, s.ExpiresAt, time.Now(), time.Now(),
	).Scan(&s.ID)
}

func (r *postgresRepo) GetSessionByToken(ctx context.Context, token string) (*domain.Session, error) {
	query := `SELECT id, user_id, refresh_token, device_id, device_info, is_revoked, expires_at, created_at, updated_at 
			  FROM user_sessions WHERE refresh_token = $1`
	s := &domain.Session{}
	err := r.readDB.QueryRowContext(ctx, query, token).Scan(
		&s.ID, &s.UserID, &s.RefreshToken, &s.DeviceID, &s.DeviceInfo, &s.IsRevoked, &s.ExpiresAt, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return s, nil
}

func (r *postgresRepo) RevokeSession(ctx context.Context, token string) error {
	query := `UPDATE user_sessions SET is_revoked = true, updated_at = $1 WHERE refresh_token = $2`
	_, err := r.db.ExecContext(ctx, query, time.Now(), token)
	return err
}

func (r *postgresRepo) RevokeUserSessions(ctx context.Context, userID string) error {
	query := `UPDATE user_sessions SET is_revoked = true, updated_at = $1 WHERE user_id = $2 AND is_revoked = false`
	_, err := r.db.ExecContext(ctx, query, time.Now(), userID)
	return err
}

func (r *postgresRepo) IsTrustedDevice(ctx context.Context, userID, userRole, deviceIDHash string) (bool, error) {
	if deviceIDHash == "" {
		return false, nil
	}

	query := `SELECT EXISTS (
		SELECT 1
		FROM auth_trusted_devices
		WHERE user_id = $1
		  AND user_role = $2
		  AND device_id_hash = $3
		  AND revoked_at IS NULL
	)`
	var trusted bool
	err := r.readDB.QueryRowContext(ctx, query, userID, userRole, deviceIDHash).Scan(&trusted)
	return trusted, err
}

func (r *postgresRepo) TrustDevice(ctx context.Context, userID, userRole, deviceIDHash string, deviceInfo []byte) error {
	if deviceIDHash == "" {
		return nil
	}
	if len(deviceInfo) == 0 {
		deviceInfo = []byte(`{}`)
	}

	query := `INSERT INTO auth_trusted_devices (
			user_id,
			user_role,
			device_id_hash,
			device_info,
			trusted_at,
			last_seen_at,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4::jsonb, NOW(), NOW(), NOW(), NOW())
		ON CONFLICT (user_id, user_role, device_id_hash)
		DO UPDATE SET
			device_info = EXCLUDED.device_info,
			revoked_at = NULL,
			last_seen_at = NOW(),
			updated_at = NOW()`
	_, err := r.db.ExecContext(ctx, query, userID, userRole, deviceIDHash, string(deviceInfo))
	return err
}

func (r *postgresRepo) TouchTrustedDevice(ctx context.Context, userID, userRole, deviceIDHash string) error {
	if deviceIDHash == "" {
		return nil
	}

	query := `UPDATE auth_trusted_devices
		SET last_seen_at = NOW(), updated_at = NOW()
		WHERE user_id = $1
		  AND user_role = $2
		  AND device_id_hash = $3
		  AND revoked_at IS NULL`
	_, err := r.db.ExecContext(ctx, query, userID, userRole, deviceIDHash)
	return err
}

// Auth Repository Implementation
func (r *postgresRepo) SaveOTP(ctx context.Context, otp *domain.OTPLog) error {
	query := `INSERT INTO otp_logs (phone_number, code, expires_at, is_used, created_at) VALUES ($1, $2, $3, $4, $5)`
	_, err := r.db.ExecContext(ctx, query, otp.PhoneNumber, otp.Code, otp.ExpiresAt, false, time.Now())
	return err
}

func (r *postgresRepo) VerifyOTP(ctx context.Context, phoneNumber, code string) (*domain.OTPLog, error) {
	query := `SELECT id, phone_number, code, expires_at, is_used, created_at FROM otp_logs WHERE phone_number = $1 AND code = $2 ORDER BY created_at DESC LIMIT 1`
	otp := &domain.OTPLog{}
	err := r.readDB.QueryRowContext(ctx, query, phoneNumber, code).Scan(
		&otp.ID, &otp.PhoneNumber, &otp.Code, &otp.ExpiresAt, &otp.IsUsed, &otp.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return otp, nil
}

func (r *postgresRepo) MarkOTPAsUsed(ctx context.Context, id string) error {
	query := `UPDATE otp_logs SET is_used = true WHERE id = $1`
	_, err := r.db.ExecContext(ctx, query, id)
	return err
}

func (r *postgresRepo) IsFeatureFlagEnabled(ctx context.Context, key string, defaultValue bool) (bool, error) {
	query := `SELECT is_enabled FROM feature_flags WHERE key = $1 LIMIT 1`
	var enabled bool
	err := r.readDB.QueryRowContext(ctx, query, key).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultValue, nil
	}
	if err != nil {
		return defaultValue, err
	}
	return enabled, nil
}

// Audit Repository Implementation
func (r *postgresRepo) CreateAuditLog(ctx context.Context, l *domain.AuditLog) error {
	query := `INSERT INTO audit_logs (actor_id, action, target_id, payload, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id`
	return r.db.QueryRowContext(ctx, query, l.ActorID, l.Action, l.TargetID, l.Payload, time.Now()).Scan(&l.ID)
}

func (r *postgresRepo) GetAuditLogs(ctx context.Context, limit, offset int) ([]*domain.AuditLog, error) {
	query := `SELECT id, actor_id, action, target_id, payload, created_at FROM audit_logs ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	rows, err := r.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var logs []*domain.AuditLog
	for rows.Next() {
		l := &domain.AuditLog{}
		if err := rows.Scan(&l.ID, &l.ActorID, &l.Action, &l.TargetID, &l.Payload, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

// Courier Repository Implementation
func (r *postgresRepo) CreateProfile(ctx context.Context, p *domain.CourierProfile) error {
	query := `INSERT INTO courier_profiles (user_id, vehicle_type, vehicle_plate, status, courier_score, created_at, updated_at) 
			  VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`
	return r.db.QueryRowContext(ctx, query, p.UserID, p.VehicleType, p.VehiclePlate, p.Status, 100.0, time.Now(), time.Now()).Scan(&p.ID)
}

func (r *postgresRepo) GetProfileByUserID(ctx context.Context, userID string) (*domain.CourierProfile, error) {
	return scanCourierProfile(r.readDB.QueryRowContext(ctx, courierProfileSelect+` WHERE user_id = $1`, userID))
}

func (r *postgresRepo) GetProfileByIdentityHash(ctx context.Context, nikHash string) (*domain.CourierProfile, error) {
	return scanCourierProfile(r.readDB.QueryRowContext(ctx, courierProfileSelect+` WHERE nik_hash = $1`, nikHash))
}

const courierProfileSelect = `SELECT id, user_id, vehicle_type, vehicle_plate, current_zone_id, status, onboarding_status, verification_status, courier_score, is_verified, verified_at, created_at, updated_at, nik_hash, identity_verification_attempts, identity_review_required, identity_verified_at, identity_verification_cache
	FROM courier_profiles`

func scanCourierProfile(row *sql.Row) (*domain.CourierProfile, error) {
	p := &domain.CourierProfile{}
	err := row.Scan(
		&p.ID, &p.UserID, &p.VehicleType, &p.VehiclePlate, &p.CurrentZoneID, &p.Status, &p.OnboardingStatus, &p.VerificationStatus, &p.CourierScore, &p.IsVerified, &p.VerifiedAt, &p.CreatedAt, &p.UpdatedAt,
		&p.NIKHash, &p.IdentityVerificationAttempts, &p.IdentityReviewRequired, &p.IdentityVerifiedAt, &p.IdentityVerificationCache,
	)
	if err != nil {
		return nil, err
	}
	// Deprecated JSON alias (LEG-2026-001 decision 5).
	if domain.DeprecatedCourierScoreAliasEnabled() {
		score := p.CourierScore
		p.CourierScoreDeprecated = &score
	}
	return p, nil
}

func (r *postgresRepo) IncrementIdentityAttempts(ctx context.Context, profileID string) (int, error) {
	var attempts int
	err := r.db.QueryRowContext(ctx, `UPDATE courier_profiles
		SET identity_verification_attempts = identity_verification_attempts + 1, updated_at = NOW()
		WHERE id = $1
		RETURNING identity_verification_attempts`, profileID).Scan(&attempts)
	return attempts, err
}

func (r *postgresRepo) SaveIdentityVerification(ctx context.Context, profileID, nikHash string, cache []byte) error {
	if len(cache) == 0 {
		cache = []byte("{}")
	}
	_, err := r.db.ExecContext(ctx, `UPDATE courier_profiles
		SET nik_hash = NULLIF($2, ''), identity_verified_at = NOW(), identity_review_required = FALSE,
		    identity_verification_cache = $3, updated_at = NOW()
		WHERE id = $1`, profileID, nikHash, cache)
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return domain.ErrIdentityHashTaken
	}
	return err
}

func (r *postgresRepo) MarkIdentityReviewRequired(ctx context.Context, profileID string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE courier_profiles
		SET identity_review_required = TRUE, updated_at = NOW()
		WHERE id = $1`, profileID)
	return err
}

func (r *postgresRepo) SaveFaceVerification(ctx context.Context, userID, status, provider string, score float64, failureReason string, metadata []byte) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if len(metadata) == 0 {
		metadata = []byte("{}")
	}
	var scoreArg any
	if score > 0 {
		scoreArg = score
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO courier_face_verifications
		(courier_id, verification_type, status, provider, liveness_score, failure_reason, metadata)
		VALUES ($1, 'registration', $2, $3, $4, NULLIF($5, ''), $6)`,
		userID, status, provider, scoreArg, failureReason, metadata); err != nil {
		return err
	}
	if status == "verified" {
		if _, err = tx.ExecContext(ctx, `UPDATE courier_profiles
			SET face_enrolled = TRUE, face_verified_at = NOW(), face_liveness_score = $2, updated_at = NOW()
			WHERE user_id = $1`, userID, scoreArg); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *postgresRepo) UpdateProfile(ctx context.Context, p *domain.CourierProfile) error {
	query := `UPDATE courier_profiles SET vehicle_type = $1, vehicle_plate = $2, current_zone_id = $3, status = $4, onboarding_status = $5, verification_status = $6, is_verified = $7, verified_at = $8, updated_at = $9 WHERE id = $10`
	_, err := r.db.ExecContext(ctx, query, p.VehicleType, p.VehiclePlate, p.CurrentZoneID, p.Status, p.OnboardingStatus, p.VerificationStatus, p.IsVerified, p.VerifiedAt, time.Now(), p.ID)
	return err
}

func (r *postgresRepo) ActivateProfile(ctx context.Context, userID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var profileID, onboardingStatus string
	var checklistPassed, hasVehicle, hasVerifiedDocuments bool
	err = tx.QueryRowContext(ctx, `
		SELECT cp.id, cp.onboarding_status,
		       COALESCE((cp.onboarding_checklist->>'passed')::boolean, FALSE),
		       EXISTS (SELECT 1 FROM courier_vehicles cv WHERE cv.courier_profile_id = cp.id),
		       courier_profile_documents_eligible(cp.id)
		FROM courier_profiles cp
		WHERE cp.user_id = $1
		FOR UPDATE`, userID).Scan(&profileID, &onboardingStatus, &checklistPassed, &hasVehicle, &hasVerifiedDocuments)
	if err != nil {
		return err
	}
	if !checklistPassed || !hasVehicle || !hasVerifiedDocuments {
		return errors.New("courier onboarding is not ready for activation")
	}
	if onboardingStatus == "DRAFT" || onboardingStatus == "REJECTED" || onboardingStatus == "NEEDS_UPDATE" || onboardingStatus == "DEACTIVATED" {
		return errors.New("courier onboarding state cannot be activated")
	}
	if onboardingStatus == "SUBMITTED" {
		if _, err = tx.ExecContext(ctx, `UPDATE courier_profiles SET onboarding_status = 'VERIFYING', updated_at = NOW() WHERE id = $1`, profileID); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE courier_profiles
		SET status = 'active', onboarding_status = 'ACTIVE', verification_status = 'approved',
		    is_verified = TRUE, verified_at = NOW(), updated_at = NOW()
		WHERE id = $1`, profileID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET status = 'active', updated_at = NOW() WHERE id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *postgresRepo) AddDocument(ctx context.Context, d *domain.CourierDocument) error {
	query := `INSERT INTO courier_documents (
		courier_id, doc_type, file_url, document_status, verification_source, created_at
	) VALUES ($1, $2, $3, 'pending_review', 'self_declared', $4) RETURNING id`
	return r.db.QueryRowContext(ctx, query, d.CourierID, d.DocumentType, d.DocumentURL, time.Now()).Scan(&d.ID)
}

func (r *postgresRepo) GetDocuments(ctx context.Context, courierID string) ([]*domain.CourierDocument, error) {
	query := `SELECT id, courier_id, doc_type, file_url, document_status,
		verification_source, document_number, issued_at, expires_at, revoked_at,
		is_verified, created_at
		FROM courier_documents
		WHERE courier_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC`
	rows, err := r.readDB.QueryContext(ctx, query, courierID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var docs []*domain.CourierDocument
	for rows.Next() {
		d := &domain.CourierDocument{}
		if err := rows.Scan(
			&d.ID, &d.CourierID, &d.DocumentType, &d.DocumentURL, &d.DocumentStatus,
			&d.VerificationSource, &d.DocumentNumber, &d.IssuedAt, &d.ExpiresAt,
			&d.RevokedAt, &d.IsVerified, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return docs, nil
}

func (r *postgresRepo) VerifyDocument(ctx context.Context, docID string, source string) error {
	query := `UPDATE courier_documents
		SET document_status = 'verified', is_verified = true, verified_at = NOW(),
			verification_source = COALESCE(NULLIF($2, ''), verification_source), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL`
	_, err := r.db.ExecContext(ctx, query, docID, source)
	return err
}

// CanAccessPrivateCourierDocument enforces owner-or-compliance-admin access
// before the private upload handler serves a courier document.
func (r *postgresRepo) CanAccessPrivateCourierDocument(ctx context.Context, userID, storageKey string) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM courier_documents cd
			JOIN courier_profiles cp ON cp.id = cd.courier_id
			WHERE cd.storage_key = $1
			  AND cd.deleted_at IS NULL
			  AND (
				cp.user_id = $2
				OR EXISTS (
					SELECT 1 FROM users actor
					WHERE actor.id = $2
					  AND actor.role IN ('super_admin', 'ops_security', 'ops_admin')
				)
			  )
		)`
	var allowed bool
	err := r.readDB.QueryRowContext(ctx, query, storageKey, userID).Scan(&allowed)
	return allowed, err
}

func (r *postgresRepo) ListProfiles(ctx context.Context, limit, offset int) ([]*domain.CourierProfile, error) {
	query := `SELECT id, user_id, vehicle_type, vehicle_plate, current_zone_id, status, onboarding_status, verification_status, courier_score, is_verified, verified_at, created_at, updated_at
			  FROM courier_profiles ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	rows, err := r.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var profiles []*domain.CourierProfile
	for rows.Next() {
		p := &domain.CourierProfile{}
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.VehicleType, &p.VehiclePlate, &p.CurrentZoneID, &p.Status, &p.OnboardingStatus, &p.VerificationStatus, &p.CourierScore, &p.IsVerified, &p.VerifiedAt, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		// Deprecated JSON alias (LEG-2026-001 decision 5).
		if domain.DeprecatedCourierScoreAliasEnabled() {
			score := p.CourierScore
			p.CourierScoreDeprecated = &score
		}
		profiles = append(profiles, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return profiles, nil
}

func (r *postgresRepo) UpdateStatus(ctx context.Context, id string, status domain.CourierStatus) error {
	// $1 is used both as the assigned value (status = $1) and as the right-hand
	// side of string comparisons in the CASE arms. Without an explicit cast
	// Postgres deduces two types for the same parameter - text from the
	// comparison and character varying from the column - and rejects the whole
	// statement before executing it:
	//
	//	inconsistent types deduced for parameter $1 ... text versus character varying (42P08)
	//
	// Verified with PREPARE against a real database. The effect was that
	// SuspendCourier always failed, so a courier could never be suspended.
	query := `UPDATE courier_profiles
		SET status = $1::text,
		    onboarding_status = CASE WHEN $1::text = 'suspended' THEN 'SUSPENDED' ELSE onboarding_status END,
		    verification_status = CASE WHEN $1::text = 'suspended' THEN 'suspended' ELSE verification_status END,
		    updated_at = $2
		WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, status, time.Now(), id)
	return err
}

func (r *postgresRepo) SetZone(ctx context.Context, id string, zoneID string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err = tx.ExecContext(ctx, `
		UPDATE courier_profiles
		SET current_zone_id = $1,
		    home_zone_id = COALESCE(home_zone_id, $1),
		    updated_at = $2
		WHERE id = $3`, zoneID, time.Now(), id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO courier_zones (courier_id, zone_id, is_primary)
		VALUES ($1, $2, NOT EXISTS (
			SELECT 1 FROM courier_zones WHERE courier_id = $1 AND is_primary = TRUE AND removed_at IS NULL
		))
		ON CONFLICT (courier_id, zone_id) DO UPDATE SET removed_at = NULL`, id, zoneID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *postgresRepo) UpdateLivenessStatus(ctx context.Context, id string, status bool) error {
	query := `UPDATE courier_profiles SET liveness_verified = $1, updated_at = $2 WHERE id = $3`
	_, err := r.db.ExecContext(ctx, query, status, time.Now(), id)
	return err
}

func (r *postgresRepo) LogLocalSecurityEvent(ctx context.Context, log *domain.CourierLocalSecurityLog) error {
	query := `
		INSERT INTO courier_local_security_logs (courier_id, action_type, method, order_id, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	_, err := r.db.ExecContext(ctx, query, log.CourierID, log.ActionType, log.Method, log.OrderID, log.CreatedAt)
	return err
}

func (r *postgresRepo) GetBoolConfig(ctx context.Context, key string, defaultValue bool) bool {
	var valString string
	err := r.readDB.QueryRowContext(ctx, "SELECT value FROM system_configs WHERE key = $1 LIMIT 1", key).Scan(&valString)
	if err != nil {
		return defaultValue
	}
	return valString == "true" || valString == "1" || valString == "yes"
}

func (r *postgresRepo) GetStringConfig(ctx context.Context, key string, defaultValue string) string {
	var valString string
	err := r.readDB.QueryRowContext(ctx, "SELECT value FROM system_configs WHERE key = $1 LIMIT 1", key).Scan(&valString)
	if err != nil {
		return defaultValue
	}
	return valString
}

// GetIntConfig membaca angka dari system_configs.
//
// Kolom `value` bertipe JSONB (lihat database/migrations/00019_add_system_configs.sql),
// sehingga `SELECT value` ke string akan memuat bentuk JSON-nya. `#>> '{}'` mengambil
// teks di dalamnya tanpa tanda kutip, sama seperti yang sudah dipakai payment-service
// (`postgres_repository.go:487`). Tanpa cast itu, "3" terbaca sebagai `3` yang masih
// JSON dan gagal diurai.
//
// Setiap kegagalan - baris tidak ada, nilai bukan angka, koneksi putus - jatuh ke
// defaultValue. Itu penting: rate limiter yang menganggap konfigurasi tak terbaca
// sebagai "tanpa batas" akan berubah menjadi celah saat database sedang bermasalah.
func (r *postgresRepo) GetIntConfig(ctx context.Context, key string, defaultValue int) int {
	var raw string
	err := r.readDB.QueryRowContext(ctx, "SELECT value #>> '{}' FROM system_configs WHERE key = $1 LIMIT 1", key).Scan(&raw)
	if err != nil {
		return defaultValue
	}
	parsed, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil {
		return defaultValue
	}
	return parsed
}

func (r *postgresRepo) UpdateBankProfile(ctx context.Context, userID, bankName, accountNumber, accountHolder string) error {
	query := `
		UPDATE users
		SET bank_code = $1, bank_account_number = $2, bank_account_name = $3, bank_verified = false, updated_at = $4
		WHERE id = $5
	`
	res, err := r.db.ExecContext(ctx, query, bankName, accountNumber, accountHolder, time.Now(), userID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}
