package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"tembus/payment-service/internal/domain"

	"github.com/google/uuid"
)

func (s *walletService) DeductFakeSosPenalty(ctx context.Context, victimID uuid.UUID, amount int64, referenceID string) error {
	// reference_id wajib: seluruh penalti SOS memakai kunci jurnal
	// "LEDGER-SOS-PENALTY-<reference_id>", dan kolom idempotency_key dijaga
	// UNIQUE. Tanpa penolakan ini, insiden kedua dengan reference_id kosong akan
	// ditolak database sebagai duplikat insiden pertama — penalti nyata tidak
	// tercatat dan tidak ada yang tahu.
	if strings.TrimSpace(referenceID) == "" {
		return errors.New("reference_id wajib diisi untuk penalti SOS")
	}

	// Idempotensi: kiriman ulang untuk insiden yang sama harus sukses tanpa efek.
	//
	// Diperiksa DI DALAM transaksi, setelah dompet korban diketahui, karena
	// reference_id satu insiden dipakai bersama oleh penalti korban DAN hadiah
	// penolong pada dompet yang berbeda. Lookup yang hanya memakai reference_id
	// akan menemukan baris dompet lain lalu menyimpulkan "sudah diproses" —
	// penalti nyata tidak pernah tercatat, tanpa galat dan tanpa jejak.
	var victimWalletID uuid.UUID
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		wallet, err := s.GetBalance(txCtx, victimID)
		if err != nil {
			return err
		}
		victimWalletID = wallet.ID

		// Lookup ber-scope: pertanyaan "sudah pernah ditangani?" dijawab query
		// dengan wallet_id, bukan diperiksa setelah baris dompet lain terbaca.
		existing, err := s.repo.GetTransactionByReferenceIDScoped(txCtx, wallet.ID, referenceID)
		if err != nil {
			return fmt.Errorf("failed to check SOS penalty idempotency: %w", err)
		}
		if existing != nil {
			slog.InfoContext(txCtx, "SOS penalty already applied, ignoring duplicate",
				"reference_id", referenceID, "amount", existing.Amount)
			return nil
		}

		// Update Balance (Allow negative balance)
		err = s.repo.UpdateBalance(txCtx, wallet.ID, -amount, wallet.Version)
		if err != nil {
			return err
		}

		// Create Transaction Log
		walletTx := &domain.WalletTransaction{
			WalletID:    wallet.ID,
			Type:        domain.TypeAdjustment,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "sos_fake_penalty", "incident_id": referenceID},
		}
		if err = s.repo.CreateTransaction(txCtx, walletTx); err != nil {
			return err
		}

		// SOS Fake Penalty is an adjustment
		journal := &domain.LedgerJournal{
			JournalType:    "adjustment",
			ReferenceType:  "sos_incident",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-SOS-PENALTY-%s", referenceID),
			Reason:         "Penalty for fake SOS",
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "courier_payable", DebitIDR: amount, CreditIDR: 0},
			{AccountName: "platform_fee_revenue", DebitIDR: 0, CreditIDR: amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for SOS penalty: %w", err)
		}

		return nil
	})

	// Balapan paralel: dua permintaan dengan reference_id sama bisa sama-sama
	// lolos pre-check lalu bertabrakan di unique index idempotency_key. Yang
	// kalah menerima 23505. Uang sudah berpindah tepat sekali oleh pemenang, jadi
	// replay identik harus sukses tanpa efek — bukan galat mentah yang membuat
	// pemanggil mengulang selamanya. Perlakuan ini sama dengan Deposit
	// (isUniqueViolation) dan dibuktikan sos_unique_race_test.go.
	if err != nil && isUniqueViolation(err) {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, victimWalletID, referenceID)
		if lookupErr == nil && existing != nil {
			slog.InfoContext(ctx, "SOS penalty replay after unique conflict",
				"reference_id", referenceID, "amount", existing.Amount)
			return nil
		}
	}

	return err
}

func (s *walletService) CreditSosHelperReward(ctx context.Context, helperID uuid.UUID, amount int64, referenceID string) error {
	// Alasannya sama dengan DeductFakeSosPenalty: kunci jurnal diturunkan dari
	// reference_id dan dijaga UNIQUE, jadi reference_id kosong membuat seluruh
	// hadiah berbagi satu kunci.
	if strings.TrimSpace(referenceID) == "" {
		return errors.New("reference_id wajib diisi untuk hadiah SOS")
	}

	// Sama seperti DeductFakeSosPenalty: reference_id satu insiden dipakai bersama
	// oleh penalti korban dan hadiah penolong pada dompet berbeda, jadi idempotensi
	// diperiksa di dalam transaksi dan hanya bila baris itu milik dompet penolong.
	var helperWalletID uuid.UUID
	err := s.repo.WithTx(ctx, func(txCtx context.Context) error {
		wallet, err := s.GetBalance(txCtx, helperID)
		if err != nil {
			return err
		}
		helperWalletID = wallet.ID

		// Lookup ber-scope, sama seperti penalti: baris milik dompet korban pada
		// referensi yang sama bukan bukti hadiah ini sudah dibayar.
		existing, err := s.repo.GetTransactionByReferenceIDScoped(txCtx, wallet.ID, referenceID)
		if err != nil {
			return fmt.Errorf("failed to check SOS reward idempotency: %w", err)
		}
		if existing != nil {
			slog.InfoContext(txCtx, "SOS reward already applied, ignoring duplicate",
				"reference_id", referenceID, "amount", existing.Amount)
			return nil
		}

		// Update Balance
		err = s.repo.UpdateBalance(txCtx, wallet.ID, amount, wallet.Version)
		if err != nil {
			return err
		}

		// Create Transaction Log
		walletTx := &domain.WalletTransaction{
			WalletID:    wallet.ID,
			Type:        domain.TypeAdjustment,
			Amount:      amount,
			Fee:         0,
			Status:      domain.StatusCompleted,
			ReferenceID: referenceID,
			Metadata:    map[string]any{"source": "sos_helper_reward", "incident_id": referenceID},
		}
		if err = s.repo.CreateTransaction(txCtx, walletTx); err != nil {
			return err
		}

		// SOS Helper Reward adjustment
		journal := &domain.LedgerJournal{
			JournalType:    "adjustment",
			ReferenceType:  "sos_incident",
			ReferenceID:    referenceID,
			IdempotencyKey: fmt.Sprintf("LEDGER-SOS-REWARD-%s", referenceID),
			Reason:         "Reward for helping SOS",
			CreatedBy:      "system",
			ActorRole:      "system",
		}
		entries := []domain.LedgerEntry{
			{AccountName: "dispute_reserve", DebitIDR: amount, CreditIDR: 0}, // or platform_fee_revenue
			{AccountName: "courier_payable", DebitIDR: 0, CreditIDR: amount},
		}
		if err = s.ledgerRepo.CreateJournalWithEntries(txCtx, journal, entries); err != nil {
			return fmt.Errorf("failed to write ledger for SOS reward: %w", err)
		}

		return nil
	})

	// Alasannya sama dengan DeductFakeSosPenalty: kalah balapan pada unique
	// index idempotency_key berarti pemenang sudah menulis hadiah yang sama,
	// jadi replay identik harus sukses tanpa menambah saldo lagi.
	if err != nil && isUniqueViolation(err) {
		existing, lookupErr := s.repo.GetTransactionByReferenceIDScoped(ctx, helperWalletID, referenceID)
		if lookupErr == nil && existing != nil {
			slog.InfoContext(ctx, "SOS reward replay after unique conflict",
				"reference_id", referenceID, "amount", existing.Amount)
			return nil
		}
	}

	return err
}
