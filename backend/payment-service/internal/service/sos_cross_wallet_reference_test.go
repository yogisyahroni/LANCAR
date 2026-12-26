package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// Kedua fungsi SOS memakai reference_id yang SAMA untuk satu insiden: penalti
// korban dan hadiah penolong sama-sama menulis baris dengan
// reference_id = incident_id dan Type = ADJUSTMENT, hanya wallet-nya berbeda
// (dompet korban vs dompet penolong).
//
// Idempotensinya dulu diperiksa lewat GetTransactionByReferenceID, yang mencari
// dengan reference_id saja tanpa scope wallet. Akibatnya, untuk insiden yang
// penaltinya sudah tercatat, hadiah penolong menemukan baris MILIK KORBAN, lalu
// menyimpulkan "sudah pernah diproses" dan berhenti tanpa suara. Penolong tidak
// pernah dibayar, tidak ada galat, dan tidak ada log yang membedakannya dari
// kiriman ulang yang sah.
//
// Test ini menuntut pemeriksaan idempotensi melihat wallet (dan tipe), bukan
// sekadar "ada baris untuk referensi ini".

// TestSosRewardIsNotSkippedByPenaltyOnAnotherWallet: baris dengan reference_id
// yang sama tetapi wallet lain BUKAN bukti bahwa hadiah ini sudah dibayar.
func TestSosRewardIsNotSkippedByPenaltyOnAnotherWallet(t *testing.T) {
	incidentID := "incident-shared-ref"
	helperWallet := uuid.New()
	victimWallet := uuid.New()
	repo := &sosRepo{
		walletID: helperWallet,
		existing: &domain.WalletTransaction{
			// Baris milik dompet korban (penalti), bukan dompet penolong.
			WalletID:    victimWallet,
			Type:        domain.TypeAdjustment,
			Amount:      5000,
			ReferenceID: incidentID,
		},
	}
	svc, written := newSOSService(repo)

	if err := svc.CreditSosHelperReward(context.Background(), uuid.New(), 3000, incidentID); err != nil {
		t.Fatalf("hadiah penolong gagal: %v", err)
	}
	if len(repo.balanceMoves) != 1 {
		t.Fatalf("hadiah dilewati karena baris milik wallet lain: saldo digerakkan %d kali, want 1", len(repo.balanceMoves))
	}
	if len(*written) != 1 {
		t.Fatalf("jurnal hadiah tidak ditulis: %d, want 1", len(*written))
	}
}

// TestSosPenaltyIsNotSkippedByRewardOnAnotherWallet is the mirror case: a reward
// already recorded on the helper's wallet must not swallow the victim's penalty.
func TestSosPenaltyIsNotSkippedByRewardOnAnotherWallet(t *testing.T) {
	incidentID := "incident-shared-ref-2"
	victimWallet := uuid.New()
	helperWallet := uuid.New()
	repo := &sosRepo{
		walletID: victimWallet,
		existing: &domain.WalletTransaction{
			WalletID:    helperWallet,
			Type:        domain.TypeAdjustment,
			Amount:      3000,
			ReferenceID: incidentID,
		},
	}
	svc, written := newSOSService(repo)

	if err := svc.DeductFakeSosPenalty(context.Background(), uuid.New(), 5000, incidentID); err != nil {
		t.Fatalf("penalti gagal: %v", err)
	}
	if len(repo.balanceMoves) != 1 {
		t.Fatalf("penalti dilewati karena baris milik wallet lain: saldo digerakkan %d kali, want 1", len(repo.balanceMoves))
	}
	if len(*written) != 1 {
		t.Fatalf("jurnal penalti tidak ditulis: %d, want 1", len(*written))
	}
}
