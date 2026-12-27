package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"tembus/payment-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

type postgresWalletRepository struct {
	db     *sql.DB
	readDB *sql.DB
}

type txKey struct{}

func (r *postgresWalletRepository) execContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx.ExecContext(ctx, query, args...)
	}
	return r.db.ExecContext(ctx, query, args...)
}

func (r *postgresWalletRepository) queryRowContext(ctx context.Context, isWrite bool, query string, args ...any) *sql.Row {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx.QueryRowContext(ctx, query, args...)
	}
	if isWrite {
		return r.db.QueryRowContext(ctx, query, args...)
	}
	return r.readDB.QueryRowContext(ctx, query, args...)
}

func (r *postgresWalletRepository) queryContext(ctx context.Context, isWrite bool, query string, args ...any) (*sql.Rows, error) {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx.QueryContext(ctx, query, args...)
	}
	if isWrite {
		return r.db.QueryContext(ctx, query, args...)
	}
	return r.readDB.QueryContext(ctx, query, args...)
}

func (r *postgresWalletRepository) WithTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}

	txCtx := context.WithValue(ctx, txKey{}, tx)
	if err := fn(txCtx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func NewPostgresWalletRepository(db, readDB *sql.DB) domain.WalletRepository {
	return &postgresWalletRepository{
		db:     db,
		readDB: readDB,
	}
}

func (r *postgresWalletRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	// For Extreme Security, we check both tables but in practice, we should know the role.
	// We'll try customers first.
	query := `SELECT id, customer_id as user_id, balance::bigint, hold_balance, hold_minimum_required, currency, status, version, created_at, updated_at FROM customer_wallets WHERE customer_id = $1`

	var w domain.Wallet
	err := r.queryRowContext(ctx, false, query, userID).Scan(
		&w.ID, &w.UserID, &w.Balance, &w.HoldBalance, &w.HoldMinimumRequired, &w.Currency, &w.Status, &w.Version, &w.CreatedAt, &w.UpdatedAt,
	)

	if err == nil {
		return &w, nil
	}

	if err != sql.ErrNoRows {
		return nil, err
	}

	// Try couriers
	query = `SELECT id, courier_id as user_id, balance::bigint, hold_balance, hold_minimum_required, currency, status, version, created_at, updated_at FROM courier_wallets WHERE courier_id = $1`
	err = r.queryRowContext(ctx, false, query, userID).Scan(
		&w.ID, &w.UserID, &w.Balance, &w.HoldBalance, &w.HoldMinimumRequired, &w.Currency, &w.Status, &w.Version, &w.CreatedAt, &w.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &w, nil
}

func (r *postgresWalletRepository) Create(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	var role string
	err := r.queryRowContext(
		ctx, false,
		`SELECT role
		 FROM users
		 WHERE id = $1
		   AND deleted_at IS NULL`,
		userID,
	).Scan(&role)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("wallet owner %s was not found", userID)
	}
	if err != nil {
		return nil, err
	}

	// SECURITY 2026 — Cegah SQL Injection via Second-Order / Dynamic Table Name:
	// String concatenation untuk nama tabel (meski role dari DB) adalah anti-pattern.
	// Jika kolom `users.role` pernah terkompromi atau di-manipulasi melalui injection
	// di tempat lain, kode ini akan mengeksekusi SQL arbitrer.
	// Real incident: Second-order SQL injection via data dari DB (OWASP A03:2021).
	// Fix: gunakan allowlist eksplisit dengan switch-case — tidak ada concatenation.
	var query string
	switch role {
	case "customer":
		query = `INSERT INTO customer_wallets (customer_id) VALUES ($1)
		         RETURNING id, customer_id as user_id, balance::bigint, hold_balance, hold_minimum_required, currency, status, version, created_at, updated_at`
	case "courier":
		query = `INSERT INTO courier_wallets (courier_id) VALUES ($1)
		         RETURNING id, courier_id as user_id, balance::bigint, hold_balance, hold_minimum_required, currency, status, version, created_at, updated_at`
	default:
		return nil, fmt.Errorf("wallet owner role %q is not supported", role)
	}

	var w domain.Wallet
	err = r.queryRowContext(ctx, true, query, userID).Scan(
		&w.ID, &w.UserID, &w.Balance, &w.HoldBalance, &w.HoldMinimumRequired, &w.Currency, &w.Status, &w.Version, &w.CreatedAt, &w.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return &w, nil
}

func (r *postgresWalletRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error) {
	w := &domain.Wallet{}
	query := `SELECT id, customer_id as user_id, balance::bigint, hold_balance, hold_minimum_required, currency, status, version, created_at, updated_at
	          FROM customer_wallets WHERE id = $1`
	err := r.queryRowContext(ctx, false, query, id).Scan(
		&w.ID, &w.UserID, &w.Balance, &w.HoldBalance, &w.HoldMinimumRequired, &w.Currency, &w.Status, &w.Version, &w.CreatedAt, &w.UpdatedAt,
	)
	if err == nil {
		return w, nil
	}

	query = `SELECT id, courier_id as user_id, balance::bigint, hold_balance, hold_minimum_required, currency, status, version, created_at, updated_at
	          FROM courier_wallets WHERE id = $1`
	err = r.queryRowContext(ctx, false, query, id).Scan(
		&w.ID, &w.UserID, &w.Balance, &w.HoldBalance, &w.HoldMinimumRequired, &w.Currency, &w.Status, &w.Version, &w.CreatedAt, &w.UpdatedAt,
	)
	if err != nil {
		return nil, errors.New("wallet not found")
	}
	return w, nil
}

// UpdateHold menambah/mengurangi hold_balance. Positif = freeze saldo ke hold,
// negatif = rilis hold. Optimistic locking via version (FOOD-BIKE-023/024).
func (r *postgresWalletRepository) UpdateHold(ctx context.Context, walletID uuid.UUID, holdDelta int64, version int) error {
	// Try updating customer_wallets first
	query := `UPDATE customer_wallets SET hold_balance = hold_balance + $1, version = version + 1, updated_at = $2 
	          WHERE id = $3 AND version = $4`

	res, err := r.execContext(ctx, query, holdDelta, time.Now(), walletID, version)
	if err != nil {
		// AUD-008: error database BUKAN "wallet ini bukan milik customer".
		// Menelannya lalu mencoba tabel courier membuat error koneksi hilang dan
		// bisa menulis hold ke tabel wallet yang salah.
		return fmt.Errorf("update hold customer wallet %s: %w", walletID, err)
	}
	if count, rowsErr := res.RowsAffected(); rowsErr == nil && count > 0 {
		return nil
	}

	// Try courier_wallets
	query = `UPDATE courier_wallets SET hold_balance = hold_balance + $1, version = version + 1, updated_at = $2 
	          WHERE id = $3 AND version = $4`

	res, err = r.execContext(ctx, query, holdDelta, time.Now(), walletID, version)
	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return errors.New("concurrent update detected or wallet not found")
	}

	return nil
}

// UpdateHoldMinimum menetapkan hold_minimum_required tanpa menyentuh balance.
func (r *postgresWalletRepository) UpdateHoldMinimum(ctx context.Context, walletID uuid.UUID, minimum int64) error {
	query := `UPDATE customer_wallets SET hold_minimum_required = $1, version = version + 1, updated_at = $2 
	          WHERE id = $3`
	res, err := r.execContext(ctx, query, minimum, time.Now(), walletID)
	if err != nil {
		// AUD-008: alasan yang sama seperti UpdateHold.
		return fmt.Errorf("update hold minimum customer wallet %s: %w", walletID, err)
	}
	if count, rowsErr := res.RowsAffected(); rowsErr == nil && count > 0 {
		return nil
	}

	query = `UPDATE courier_wallets SET hold_minimum_required = $1, version = version + 1, updated_at = $2 
	          WHERE id = $3`
	res, err = r.execContext(ctx, query, minimum, time.Now(), walletID)
	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return errors.New("wallet not found")
	}

	return nil
}

func (r *postgresWalletRepository) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	// Try updating customer_wallets first
	query := `UPDATE customer_wallets SET balance = balance + $1, version = version + 1, updated_at = $2 
	          WHERE id = $3 AND version = $4`

	res, err := r.execContext(ctx, query, amount, time.Now(), walletID, version)
	if err != nil {
		// AUD-008: fallback ke tabel courier hanya sah ketika tabel customer
		// benar-benar TIDAK punya barisnya. Error database diteruskan apa adanya,
		// karena menyamarkannya bisa memindahkan saldo ke wallet yang salah.
		return fmt.Errorf("update customer wallet balance %s: %w", walletID, err)
	}
	if count, rowsErr := res.RowsAffected(); rowsErr == nil && count > 0 {
		return nil
	}

	// Try courier_wallets
	query = `UPDATE courier_wallets SET balance = balance + $1, version = version + 1, updated_at = $2 
	          WHERE id = $3 AND version = $4`

	res, err = r.execContext(ctx, query, amount, time.Now(), walletID, version)
	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if rows == 0 {
		return errors.New("concurrent update detected or wallet not found")
	}

	return nil
}

// walletTransactionColumns dipakai bersama oleh semua pembacaan transaksi.
// amount/fee bertipe NUMERIC; cast ke bigint agar bisa di-scan ke int64
// (nominal minor unit selalu utuh).
const walletTransactionColumns = `id, wallet_id, type, amount::bigint, fee::bigint, status, reference_id, metadata, created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

// scanWalletTransaction mengisi satu baris transaksi. metadata JSONB di-scan
// sebagai byte lalu di-unmarshal karena map[string]any bukan Scanner.
func scanWalletTransaction(row rowScanner, tx *domain.WalletTransaction) error {
	var metadata []byte
	if err := row.Scan(
		&tx.ID, &tx.WalletID, &tx.Type, &tx.Amount, &tx.Fee, &tx.Status, &tx.ReferenceID, &metadata, &tx.CreatedAt, &tx.UpdatedAt,
	); err != nil {
		return err
	}
	tx.Metadata = map[string]any{}
	if len(metadata) > 0 {
		if err := json.Unmarshal(metadata, &tx.Metadata); err != nil {
			return fmt.Errorf("decode metadata: %w", err)
		}
	}
	return nil
}

func (r *postgresWalletRepository) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	// Determine if wallet_id is customer or courier
	var exists bool
	err := r.queryRowContext(ctx, false, "SELECT EXISTS(SELECT 1 FROM customer_wallets WHERE id = $1)", tx.WalletID).Scan(&exists)
	if err != nil {
		// AUD-008: EXISTS yang gagal bukan berarti "wallet ini milik courier".
		// Menebak tabel dari sebuah error berarti menulis transaksi wallet ke
		// buku milik wallet lain — dan transaksi itulah yang dipakai rekonsiliasi
		// saldo. Error-nya diteruskan supaya pemanggil tahu transaksi tidak tercatat.
		return fmt.Errorf("tentukan pemilik wallet %s: %w", tx.WalletID, err)
	}
	table := "customer_wallet_transactions"
	if !exists {
		// Fallback sah: wallet ini memang tidak ada di tabel customer.
		table = "courier_wallet_transactions"
	}

	// lib/pq tidak bisa meng-encode map[string]any; metadata harus dikirim
	// sebagai JSON byte. nil diperlakukan sebagai objek kosong agar NOT NULL
	// default {} terpenuhi.
	metadata := tx.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("encode metadata: %w", err)
	}

	query := `INSERT INTO ` + table + ` (wallet_id, type, amount, fee, status, reference_id, metadata) 
	          VALUES ($1, $2, $3, $4, $5, $6, $7) 
	          ON CONFLICT (wallet_id, type, reference_id)
	          WHERE reference_id IS NOT NULL AND reference_id <> ''
	          DO NOTHING
	          RETURNING id, created_at, updated_at`

	err = r.queryRowContext(ctx, true, query,
		tx.WalletID, tx.Type, tx.Amount, tx.Fee, tx.Status, tx.ReferenceID, metadataJSON,
	).Scan(&tx.ID, &tx.CreatedAt, &tx.UpdatedAt)

	// Replay: (wallet_id, type, reference_id) already holds a row, so the insert
	// was refused and RETURNING produced nothing. That is not a failure for an
	// idempotent caller - the transaction exists, so hand back the stored one.
	// Returning the error instead would make a duplicated provider webhook or a
	// retry look like a broken payment while the money is already recorded.
	if errors.Is(err, sql.ErrNoRows) && tx.ReferenceID != "" {
		storedQuery := `SELECT ` + walletTransactionColumns + `
		                 FROM ` + table + `
		                 WHERE wallet_id = $1 AND type = $2 AND reference_id = $3
		                 LIMIT 1`
		if storedErr := scanWalletTransaction(
			r.queryRowContext(ctx, false, storedQuery, tx.WalletID, tx.Type, tx.ReferenceID), tx,
		); storedErr != nil {
			return fmt.Errorf("baca transaksi tersimpan untuk referensi %s: %w", tx.ReferenceID, storedErr)
		}
		return nil
	}

	return err
}

func (r *postgresWalletRepository) GetTransactions(ctx context.Context, walletID uuid.UUID, limit, offset int) ([]*domain.WalletTransaction, error) {
	// Try customer transactions first
	query := `SELECT ` + walletTransactionColumns + `
	          FROM customer_wallet_transactions WHERE wallet_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`

	rows, err := r.queryContext(ctx, false, query, walletID, limit, offset)
	if err != nil {
		// AUD-008: kegagalan membaca tabel customer BUKAN bukti bahwa transaksi
		// ini milik courier. Dulu kode lanjut membaca tabel courier, sehingga
		// error koneksi tampil sebagai "tidak ada transaksi" — dan pada
		// rekonsiliasi saldo, "tidak ada transaksi" adalah kesimpulan yang salah.
		return nil, fmt.Errorf("baca transaksi customer wallet %s: %w", walletID, err)
	}
	defer func() { _ = rows.Close() }()

	var txs []*domain.WalletTransaction
	for rows.Next() {
		var tx domain.WalletTransaction
		if err := scanWalletTransaction(rows, &tx); err != nil {
			return nil, err
		}
		txs = append(txs, &tx)
	}

	return txs, rows.Err()
}

// GetTransactionByReferenceIDScoped menjawab "apakah dompet ini sudah menangani
// referensi ini?" tanpa menebak dompet maupun tabel.
//
// Versi tanpa scope di bawah mencari hanya dengan reference_id lalu mencoba
// tabel customer sebelum courier, keduanya LIMIT 1. Index unik transaksi wallet
// adalah (wallet_id, type, reference_id), jadi satu reference_id sah muncul di
// beberapa dompet — dan pembacaan tanpa scope mengembalikan baris dompet lain
// seolah-olah milik pemanggil.
//
// Di sini wallet_id ikut disaring pada kedua tabel dalam satu query. wallet_id
// adalah UUID yang unik lintas kedua tabel, jadi menebak tabel tidak diperlukan
// lagi: satu round trip, dan jawabannya tidak bergantung pada urutan tabel.
func (r *postgresWalletRepository) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	if referenceID == "" {
		return nil, errors.New("reference_id cannot be empty")
	}

	query := `SELECT ` + walletTransactionColumns + `
	          FROM customer_wallet_transactions
	          WHERE wallet_id = $1 AND reference_id = $2
	          UNION ALL
	          SELECT ` + walletTransactionColumns + `
	          FROM courier_wallet_transactions
	          WHERE wallet_id = $1 AND reference_id = $2
	          LIMIT 1`

	var tx domain.WalletTransaction
	err := scanWalletTransaction(r.queryRowContext(ctx, false, query, walletID, referenceID), &tx)
	if errors.Is(err, sql.ErrNoRows) {
		// Dompet ini belum pernah menangani referensi itu — jawaban normal bagi
		// pemanggil idempoten, bukan galat.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &tx, nil
}

// GetTransactionsByReferenceID mengembalikan SEMUA baris untuk sebuah referensi.
//
// Versi di bawahnya mencari dengan reference_id saja lalu LIMIT 1, sehingga ia
// diam-diam memilih satu dompet saat referensi yang sama tercatat di beberapa.
// Webhook provider memakai baris itu untuk memindahkan saldo, jadi menebak di
// sini berarti mengkredit dompet orang lain. Daftar lengkap membuat pemanggil
// bisa melihat ambiguitasnya dan menolak, alih-alih menebak.
func (r *postgresWalletRepository) GetTransactionsByReferenceID(ctx context.Context, referenceID string) ([]*domain.WalletTransaction, error) {
	if referenceID == "" {
		return nil, errors.New("reference_id cannot be empty")
	}

	query := `SELECT ` + walletTransactionColumns + `
	          FROM customer_wallet_transactions WHERE reference_id = $1
	          UNION ALL
	          SELECT ` + walletTransactionColumns + `
	          FROM courier_wallet_transactions WHERE reference_id = $1`

	rows, err := r.queryContext(ctx, false, query, referenceID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var txs []*domain.WalletTransaction
	for rows.Next() {
		var tx domain.WalletTransaction
		if err := scanWalletTransaction(rows, &tx); err != nil {
			return nil, err
		}
		txs = append(txs, &tx)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return txs, nil
}

func (r *postgresWalletRepository) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	if referenceID == "" {
		return nil, errors.New("reference_id cannot be empty")
	}

	var tx domain.WalletTransaction
	// Try customer transactions first
	query := `SELECT ` + walletTransactionColumns + `
	          FROM customer_wallet_transactions WHERE reference_id = $1 LIMIT 1`

	err := scanWalletTransaction(r.queryRowContext(ctx, false, query, referenceID), &tx)
	if errors.Is(err, sql.ErrNoRows) {
		// Fallback ke tabel courier hanya bila tabel customer tidak punya baris;
		// error lain (koneksi, decode) tidak boleh ditelan.
		query = `SELECT ` + walletTransactionColumns + `
		          FROM courier_wallet_transactions WHERE reference_id = $1 LIMIT 1`
		err = scanWalletTransaction(r.queryRowContext(ctx, false, query, referenceID), &tx)
	}
	if err != nil {
		return nil, err
	}

	return &tx, nil
}

func (r *postgresWalletRepository) IsRefundProcessed(ctx context.Context, referenceID string) (bool, error) {
	if referenceID == "" {
		return false, nil
	}
	var exists bool
	query := `SELECT EXISTS(SELECT 1 FROM customer_wallet_transactions WHERE reference_id = $1 AND type = 'REFUND')`
	err := r.readDB.QueryRowContext(ctx, query, referenceID).Scan(&exists)
	if err != nil || exists {
		return exists, err
	}
	query = `SELECT EXISTS(SELECT 1 FROM courier_wallet_transactions WHERE reference_id = $1 AND type = 'REFUND')`
	err = r.readDB.QueryRowContext(ctx, query, referenceID).Scan(&exists)
	return exists, err
}

// UpdateTransactionStatus memperbarui status transaksi (COMPLETED/FAILED) berdasarkan
// reference_id. Dipanggil oleh walletService setelah disbursement selesai/gagal.
// Mencoba customer_wallet_transactions terlebih dahulu, lalu courier_wallet_transactions.
func (r *postgresWalletRepository) UpdateTransactionStatus(ctx context.Context, referenceID string, status domain.TransactionStatus) error {
	if referenceID == "" {
		return errors.New("UpdateTransactionStatus: referenceID wajib diisi")
	}
	query := `UPDATE customer_wallet_transactions
	          SET status = $1, updated_at = NOW()
	          WHERE reference_id = $2`
	res, err := r.db.ExecContext(ctx, query, string(status), referenceID)
	if err != nil {
		return fmt.Errorf("UpdateTransactionStatus customer: %w", err)
	}
	if count, _ := res.RowsAffected(); count > 0 {
		return nil
	}
	// Coba tabel kurir
	query = `UPDATE courier_wallet_transactions
	         SET status = $1, updated_at = NOW()
	         WHERE reference_id = $2`
	res, err = r.db.ExecContext(ctx, query, string(status), referenceID)
	if err != nil {
		return fmt.Errorf("UpdateTransactionStatus courier: %w", err)
	}
	if count, _ := res.RowsAffected(); count == 0 {
		return fmt.Errorf("UpdateTransactionStatus: transaksi dengan reference_id %s tidak ditemukan", referenceID)
	}
	return nil
}

// GetWithdrawByIdempotencyKey mencari transaksi WITHDRAWAL yang sudah tercatat
// untuk idempotency_key ini. Mengembalikan (nil, nil) bila belum ada sehingga
// service bisa membedakan "belum pernah" dari error database.
func (r *postgresWalletRepository) GetWithdrawByIdempotencyKey(ctx context.Context, idempotencyKey string) (*domain.WalletTransaction, error) {
	if idempotencyKey == "" {
		return nil, errors.New("GetWithdrawByIdempotencyKey: idempotencyKey wajib diisi")
	}

	var tx domain.WalletTransaction
	scan := func(row *sql.Row) error {
		return scanWalletTransaction(row, &tx)
	}

	query := `SELECT id, wallet_id, type, amount::bigint, fee::bigint, status, reference_id, metadata, created_at, updated_at
	          FROM customer_wallet_transactions
	          WHERE metadata->>'idempotency_key' = $1 AND type = 'WITHDRAWAL'
	          ORDER BY created_at DESC LIMIT 1`
	err := scan(r.queryRowContext(ctx, false, query, idempotencyKey))

	if errors.Is(err, sql.ErrNoRows) {
		query = `SELECT id, wallet_id, type, amount::bigint, fee::bigint, status, reference_id, metadata, created_at, updated_at
		         FROM courier_wallet_transactions
		         WHERE metadata->>'idempotency_key' = $1 AND type = 'WITHDRAWAL'
		         ORDER BY created_at DESC LIMIT 1`
		err = scan(r.queryRowContext(ctx, false, query, idempotencyKey))
	}

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("GetWithdrawByIdempotencyKey: %w", err)
	}
	return &tx, nil
}

// Settings Repository
func (r *postgresWalletRepository) GetSetting(ctx context.Context, key string) (string, error) {
	var value string
	// system_configs stores value as JSONB, we use #>> '{}' to get it as text
	err := r.readDB.QueryRowContext(ctx, "SELECT value #>> '{}' FROM system_configs WHERE key = $1", key).Scan(&value)
	return value, err
}

func (r *postgresWalletRepository) GetFee(ctx context.Context, role string) (int64, error) {
	key := "withdrawal_fee_customer"
	if role == "courier" {
		key = "withdrawal_fee_courier"
	}

	val, err := r.GetSetting(ctx, key)
	if err != nil {
		return 0, fmt.Errorf("fee setting %s is not configured: %w", key, err)
	}

	fee, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("fee setting %s is invalid: %w", key, err)
	}
	return fee, nil
}

func (r *postgresWalletRepository) HasActiveSOS(ctx context.Context, userID uuid.UUID) (bool, error) {
	var count int
	err := r.queryRowContext(
		ctx, false,
		`SELECT COUNT(*)
		 FROM courier_sos_incidents si
		 JOIN courier_profiles cp ON cp.id = si.victim_courier_id
		 WHERE cp.user_id = $1
		   AND si.status IN ('broadcasted', 'accepted')`,
		userID,
	).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *postgresWalletRepository) RecordUniversalIdempotency(ctx context.Context, key string, opType string, reqHash string, respHash string, respPayload []byte) error {
	query := `
		INSERT INTO universal_idempotency_records (idempotency_key, operation_type, request_hash, response_hash, response_payload, status, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, 'completed', NOW(), NOW() + INTERVAL '7 days')
		ON CONFLICT (idempotency_key, operation_type) DO UPDATE
		SET response_payload = EXCLUDED.response_payload, status = 'completed'
	`
	_, err := r.execContext(ctx, query, key, opType, reqHash, respHash, respPayload)
	return err
}

func (r *postgresWalletRepository) GetUniversalIdempotency(ctx context.Context, key string, opType string) ([]byte, bool, error) {
	query := `SELECT response_payload FROM universal_idempotency_records WHERE idempotency_key = $1 AND operation_type = $2 AND status = 'completed'`
	var payload []byte
	err := r.queryRowContext(ctx, false, query, key, opType).Scan(&payload)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return payload, true, nil
}

func (r *postgresWalletRepository) ReconcileWalletLedger(ctx context.Context, walletID uuid.UUID, walletType string) (*domain.WalletReconciliationResult, error) {
	var balanceIDR int64
	var ledgerSumIDR int64

	walletTable := "customer_wallets"
	txTable := "customer_wallet_transactions"
	if walletType == "courier" {
		walletTable = "courier_wallets"
		txTable = "courier_wallet_transactions"
	}

	err := r.queryRowContext(ctx, false, fmt.Sprintf("SELECT balance::bigint FROM %s WHERE id = $1", walletTable), walletID).Scan(&balanceIDR)
	if err != nil {
		return nil, fmt.Errorf("failed to get wallet balance for reconciliation: %w", err)
	}

	queryLedger := fmt.Sprintf(`
		SELECT COALESCE(SUM(
			CASE 
				WHEN type IN ('DEPOSIT', 'REFUND') THEN amount - fee
				WHEN type IN ('WITHDRAWAL', 'PAYMENT') THEN -(amount + fee)
				ELSE amount
			END
		), 0) FROM %s WHERE wallet_id = $1 AND status = 'COMPLETED'
	`, txTable)

	err = r.queryRowContext(ctx, false, queryLedger, walletID).Scan(&ledgerSumIDR)
	if err != nil {
		return nil, fmt.Errorf("failed to sum ledger transactions for reconciliation: %w", err)
	}

	mismatch := balanceIDR - ledgerSumIDR
	status := "matched"
	if mismatch != 0 {
		status = "mismatched"
	}

	res := &domain.WalletReconciliationResult{
		WalletID:         walletID,
		WalletType:       walletType,
		WalletBalanceIDR: balanceIDR,
		LedgerSumIDR:     ledgerSumIDR,
		MismatchIDR:      mismatch,
		Status:           status,
		ReconciledAt:     time.Now(),
	}

	logQuery := `
		INSERT INTO wallet_reconciliation_logs (wallet_type, wallet_id, wallet_balance_idr, ledger_sum_idr, mismatch_idr, status, reconciled_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
	`
	// Baris log ini ADALAH bukti bahwa rekonsiliasi pernah dijalankan.
	//
	// Sebelumnya error-nya dibuang, sehingga rekonsiliasi bisa melaporkan hasil
	// (termasuk ditemukannya selisih) tanpa meninggalkan satu baris pun yang dapat
	// diaudit. Rekonsiliasi yang tidak tercatat sama saja dengan rekonsiliasi yang
	// tidak pernah terjadi ketika seseorang memeriksanya nanti. Karena itu
	// kegagalannya dikembalikan, bukan ditelan.
	if _, logErr := r.execContext(ctx, logQuery, walletType, walletID, balanceIDR, ledgerSumIDR, mismatch, status); logErr != nil {
		return nil, fmt.Errorf("catat hasil rekonsiliasi wallet %s: %w", walletID, logErr)
	}

	return res, nil
}
