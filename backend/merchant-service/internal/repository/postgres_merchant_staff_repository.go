package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"tembus/merchant-service/internal/domain"
)

// postgresMerchantStaffRepository — implementasi domain.StaffRepository.
// Semua akses staff lewat repo ini; constraint corporate-only di enforce
// service layer (merchant.business_type == 'perusahaan').
type postgresMerchantStaffRepository struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewPostgresMerchantStaffRepository(db, readDB *sql.DB) domain.StaffRepository {
	return &postgresMerchantStaffRepository{db: db, readDB: readDB}
}

const staffColumns = `id, merchant_id, user_id, role, invite_token, invited_by, status, permissions, created_at, updated_at, invite_email, invite_phone, invite_expires_at, invite_attempts, invite_last_attempt_at, accepted_at`

func scanStaff(row interface{ Scan(...any) error }) (*domain.MerchantStaff, error) {
	var s domain.MerchantStaff
	var uid, invitedBy, inviteEmail, invitePhone sql.NullString
	var inviteExpiresAt, inviteLastAttemptAt, acceptedAt sql.NullTime
	err := row.Scan(
		&s.ID, &s.MerchantID, &uid, &s.Role, &s.InviteToken, &invitedBy, &s.Status, &s.Permissions,
		&s.CreatedAt, &s.UpdatedAt, &inviteEmail, &invitePhone, &inviteExpiresAt, &s.InviteAttempts, &inviteLastAttemptAt, &acceptedAt,
	)
	if err != nil {
		return nil, err
	}
	if uid.Valid {
		v := uid.String
		s.UserID = &v
	}
	if invitedBy.Valid {
		s.InvitedBy = invitedBy.String
	}
	if inviteEmail.Valid {
		s.InviteEmail = inviteEmail.String
	}
	if invitePhone.Valid {
		s.InvitePhone = invitePhone.String
	}
	if inviteExpiresAt.Valid {
		s.InviteExpiresAt = inviteExpiresAt.Time
	}
	if inviteLastAttemptAt.Valid {
		value := inviteLastAttemptAt.Time
		s.InviteLastAttemptAt = &value
	}
	if acceptedAt.Valid {
		value := acceptedAt.Time
		s.AcceptedAt = &value
	}
	return &s, nil
}

// Create — simpan undangan baru (status pending).
func (r *postgresMerchantStaffRepository) Create(ctx context.Context, s *domain.MerchantStaff) error {
	query := `INSERT INTO merchant_staff
		(merchant_id, user_id, role, invite_token, invited_by, status, permissions, invite_email, invite_phone, invite_expires_at)
		VALUES ($1, $2, $3, $4, $5, 'pending', $6, $7, $8, $9)
		RETURNING id, created_at, updated_at`
	err := r.db.QueryRowContext(ctx, query,
		s.MerchantID, nullableString(s.UserID), s.Role, s.InviteToken, s.InvitedBy, s.Permissions, nullableInviteText(s.InviteEmail), nullableInviteText(s.InvitePhone), s.InviteExpiresAt,
	).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert staff: %w", err)
	}
	return nil
}

// AcceptInvite atomically checks expiry/rate-limit and binds the invite to the
// authenticated user. The row lock prevents two devices from consuming the
// same invitation successfully.
func (r *postgresMerchantStaffRepository) AcceptInvite(ctx context.Context, token, userID string) (*domain.MerchantStaff, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin staff invite acceptance: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `SELECT `+staffColumns+` FROM merchant_staff WHERE invite_token = $1 FOR UPDATE`, token)
	st, err := scanStaff(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("undangan tidak ditemukan")
	}
	if err != nil {
		return nil, fmt.Errorf("load staff invite: %w", err)
	}
	now := time.Now().UTC()
	if st.Status != string(domain.StaffStatusPending) {
		return nil, errors.New("undangan sudah digunakan atau dicabut")
	}
	if !st.InviteExpiresAt.IsZero() && !now.Before(st.InviteExpiresAt) {
		// Penandaan revoked harus DI LUAR transaksi ini.
		//
		// Dua cacat sebelumnya: (1) error-nya ditelan `_, _ =`, dan (2) yang lebih
		// serius, UPDATE itu berjalan di dalam transaksi yang selalu di-rollback
		// oleh defer ketika fungsi mengembalikan error kedaluwarsa — sehingga
		// undangan kedaluwarsa TIDAK PERNAH benar-benar ditandai revoked, dan
		// pemeriksaan berikutnya tetap melihatnya sebagai 'pending'.
		//
		// Kegagalan penandaan dicatat: undangan yang tetap 'pending' setelah
		// kedaluwarsa adalah keadaan yang perlu diketahui operator.
		if _, revokeErr := r.db.ExecContext(ctx,
			`UPDATE merchant_staff SET status = 'revoked', updated_at = NOW() WHERE id = $1`, st.ID); revokeErr != nil {
			slog.ErrorContext(ctx, "merchant staff invite expiry not persisted as revoked",
				"staff_id", st.ID, "error", revokeErr)
		}
		return nil, errors.New("undangan sudah kedaluwarsa")
	}
	if st.InviteLastAttemptAt != nil && now.Sub(*st.InviteLastAttemptAt) < 15*time.Minute && st.InviteAttempts >= 5 {
		return nil, errors.New("terlalu banyak percobaan menerima undangan; coba lagi setelah beberapa saat")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE merchant_staff SET invite_attempts = CASE WHEN invite_last_attempt_at IS NULL OR invite_last_attempt_at < NOW() - INTERVAL '15 minutes' THEN 1 ELSE invite_attempts + 1 END, invite_last_attempt_at = NOW(), updated_at = NOW() WHERE id = $1`, st.ID); err != nil {
		return nil, fmt.Errorf("record staff invite attempt: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE merchant_staff SET user_id = $2, status = 'active', accepted_at = NOW(), updated_at = NOW() WHERE id = $1 AND status = 'pending'`, st.ID, userID); err != nil {
		return nil, fmt.Errorf("activate staff invite: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit staff invite acceptance: %w", err)
	}
	st.UserID = &userID
	st.Status = string(domain.StaffStatusActive)
	acceptedAt := now
	st.AcceptedAt = &acceptedAt
	return st, nil
}

// ListByMerchant — semua staff toko (termasuk pending/revoked).
func (r *postgresMerchantStaffRepository) ListByMerchant(ctx context.Context, merchantID string) ([]*domain.MerchantStaff, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT `+staffColumns+` FROM merchant_staff
		WHERE merchant_id = $1
		ORDER BY created_at DESC`, merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*domain.MerchantStaff
	for rows.Next() {
		s, err := scanStaff(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetByID — satu staff by id di toko tertentu (scope merchant → anti-BOLA).
func (r *postgresMerchantStaffRepository) GetByID(ctx context.Context, merchantID, staffID string) (*domain.MerchantStaff, error) {
	row := r.readDB.QueryRowContext(ctx, `
		SELECT `+staffColumns+` FROM merchant_staff WHERE id = $1 AND merchant_id = $2`, staffID, merchantID)
	s, err := scanStaff(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// GetByToken — ambil undangan by invite_token (untuk staff accept).
func (r *postgresMerchantStaffRepository) GetByToken(ctx context.Context, token string) (*domain.MerchantStaff, error) {
	row := r.readDB.QueryRowContext(ctx, `
		SELECT `+staffColumns+` FROM merchant_staff WHERE invite_token = $1`, token)
	s, err := scanStaff(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// SetUserAndActivate — accept invite: set user_id + status active.
func (r *postgresMerchantStaffRepository) SetUserAndActivate(ctx context.Context, id string, userID string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE merchant_staff
		SET user_id = $2, status = 'active', updated_at = NOW()
		WHERE id = $1 AND status = 'pending'`, id, userID)
	if err != nil {
		return fmt.Errorf("activate staff: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return errors.New("undangan sudah digunakan atau dicabut")
	}
	return nil
}

// UpdateRole — ubah role + permissions staff.
func (r *postgresMerchantStaffRepository) UpdateRole(ctx context.Context, id string, role string, permissions int) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE merchant_staff
		SET role = $2, permissions = $3, updated_at = NOW()
		WHERE id = $1`, id, role, permissions)
	if err != nil {
		return fmt.Errorf("update staff role: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// UpdateStatus — set status aktif/revoked.
func (r *postgresMerchantStaffRepository) UpdateStatus(ctx context.Context, id string, status string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE merchant_staff SET status = $2, updated_at = NOW() WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("update staff status: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// GetActiveByUser staff aktif milik user (auth staff → merchant).
func (r *postgresMerchantStaffRepository) GetActiveByUser(ctx context.Context, userID string) (*domain.MerchantStaff, error) {
	row := r.readDB.QueryRowContext(ctx, `
		SELECT `+staffColumns+` FROM merchant_staff WHERE user_id = $1 AND status = 'active'
		LIMIT 1`, userID)
	s, err := scanStaff(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return s, err
}

// SetUserRole — set role user (accept invite → 'merchant_staff').
func (r *postgresMerchantStaffRepository) SetUserRole(ctx context.Context, userID, role string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET role = $2 WHERE id = $1`, userID, role)
	if err != nil {
		return fmt.Errorf("set user role: %w", err)
	}
	return nil
}

// StaffName lookup: join users untuk nama/email staff (dipanggil service).
func (r *postgresMerchantStaffRepository) enrichNames(ctx context.Context, staff []*domain.MerchantStaff) error {
	for _, s := range staff {
		if s.UserID == nil {
			continue
		}
		var name, email sql.NullString
		err := r.readDB.QueryRowContext(ctx, `
			-- 'users' tidak punya kolom 'name'; kolom nama pengguna adalah
			-- 'full_name'. Query lama selalu gagal 42703 sebelum eksekusi, dan
			-- galatnya ditelan 'continue' di bawah sehingga nama staf selalu
			-- kosong tanpa jejak.
			SELECT full_name, email FROM users WHERE id = $1`, *s.UserID).Scan(&name, &email)
		if err != nil {
			continue // best-effort; jangan gagal list karena nama kosong
		}
		if name.Valid {
			v := name.String
			s.StaffName = &v
		}
		if email.Valid {
			v := email.String
			s.StaffEmail = &v
		}
	}
	return nil
}

func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func nullableInviteText(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// Ensure time import used (ke depan bisa dipakai untuk audit).
var _ = time.Time{}
