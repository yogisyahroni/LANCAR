package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

// F7: bukti verifikasi telepon penumpang dibaca dari users.phone_verified_at.
//
// Fixture memakai helper dari test F6 (openBookerVerificationDB/seedBookerUser)
// karena keduanya menyiapkan tabel users yang sama; menduplikasi seed hanya
// menambah satu tempat yang bisa menyimpang dari skema.
//
// Bukti adalah waktu, bukan boolean: test di sini memastikan nilai yang tersimpan
// dikembalikan apa adanya, sementara NULL, akun terhapus, dan id tak dikenal
// dibaca sebagai "tidak ada bukti" tanpa menjadi error.

func TestPassengerPhoneVerifiedAtReturnsTheStampedProof(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	userID := seedBookerUser(t, db)

	verifiedAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	if _, err := db.Exec(`UPDATE users SET phone_verified_at = $2 WHERE id = $1::uuid`, userID, verifiedAt); err != nil {
		t.Fatalf("stamp phone_verified_at: %v", err)
	}

	got, err := NewPassengerVerificationRepo(db).PassengerPhoneVerifiedAt(ctx, userID)
	if err != nil {
		t.Fatalf("baca bukti verifikasi: %v", err)
	}
	if !got.Equal(verifiedAt) {
		t.Fatalf("waktu verifikasi = %s, want %s", got, verifiedAt)
	}
}

func TestPassengerPhoneVerifiedAtNullMeansNoEvidence(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	userID := seedBookerUser(t, db)

	got, err := NewPassengerVerificationRepo(db).PassengerPhoneVerifiedAt(ctx, userID)
	if err != nil {
		t.Fatalf("NULL seharusnya bukan error: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("menganggap %s sebagai bukti padahal kolom NULL", got)
	}
}

func TestPassengerPhoneVerifiedAtIgnoresDeletedAccount(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	userID := seedBookerUser(t, db)

	if _, err := db.Exec(`
		UPDATE users SET phone_verified_at = now(), deleted_at = now()
		 WHERE id = $1::uuid`, userID); err != nil {
		t.Fatalf("siapkan akun terhapus: %v", err)
	}

	got, err := NewPassengerVerificationRepo(db).PassengerPhoneVerifiedAt(ctx, userID)
	if err != nil {
		t.Fatalf("akun terhapus seharusnya bukan error: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("akun terhapus tetap menghasilkan bukti %s", got)
	}
}

func TestPassengerPhoneVerifiedAtUnknownOrMalformedIDHasNoEvidence(t *testing.T) {
	db := openBookerVerificationDB(t)
	ctx := context.Background()
	repo := NewPassengerVerificationRepo(db)

	for name, id := range map[string]string{
		"uuid tak dikenal": uuid.NewString(),
		"bukan uuid":       "bukan-uuid",
		"kosong":           "",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := repo.PassengerPhoneVerifiedAt(ctx, id)
			if err != nil {
				t.Fatalf("id %q seharusnya bukan error: %v", id, err)
			}
			if !got.IsZero() {
				t.Fatalf("id %q menghasilkan bukti %s", id, got)
			}
		})
	}
}
