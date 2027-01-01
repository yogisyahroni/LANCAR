package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"net/http"
	"strings"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/pkg/resilience"
	"tembus/order-service/pkg/alerting"
	"time"
)

// ─────────────────────────────────────────────────────────────────────────────
// ProcessPendingSettlements adalah cron runner — dijalankan setiap 5 menit
// dari goroutine background di cmd/main.go.
// ─────────────────────────────────────────────────────────────────────────────
func (s *merchantSettlementService) ProcessPendingSettlements(ctx context.Context) error {
	autoEnabled := s.configRepo.GetStringConfig(ctx, "merchant_settlement_auto_enabled", "true")
	if autoEnabled != "true" {
		slog.InfoContext(ctx, "merchant_settlement: auto settlement disabled via config, skipping cron")
		return nil
	}

	// Ambil maksimal 50 record per run (batching untuk hindari long lock)
	settlements, err := s.repo.GetPendingHoldingReleased(ctx, time.Now(), 50)
	if err != nil {
		return fmt.Errorf("ProcessPendingSettlements: fetch failed: %w", err)
	}

	if len(settlements) == 0 {
		return nil
	}

	slog.InfoContext(ctx, "merchant_settlement: processing batch", "count", len(settlements))

	maxRetry := s.configRepo.GetIntConfig(ctx, "merchant_settlement_max_retry", 3)
	retryDelayHours := s.configRepo.GetIntConfig(ctx, "merchant_settlement_retry_delay_hours", 1)

	for _, settlement := range settlements {
		// Atomic transition HOLDING → PROCESSING (safe untuk multi-instance / race condition)
		moved, err := s.repo.AtomicSetStatus(ctx, settlement.ID, domain.SettlementStatusHolding, domain.SettlementStatusProcessing)
		if err != nil {
			slog.ErrorContext(ctx, "merchant_settlement: AtomicSetStatus failed",
				"settlement_id", settlement.ID, "error", err)
			continue
		}
		if !moved {
			// Sudah diproses oleh instance lain — skip dengan aman
			slog.InfoContext(ctx, "merchant_settlement: skip (already moved by another instance)",
				"settlement_id", settlement.ID)
			continue
		}

		// Proses disbursement dalam goroutine agar tidak blocking batch loop
		go func(s *merchantSettlementService, settlement *domain.MerchantSettlement, maxRetry, retryDelayHours int) {
			disbCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			if err := s.disburseToMerchant(disbCtx, settlement, maxRetry, retryDelayHours); err != nil {
				slog.ErrorContext(disbCtx, "merchant_settlement: disbursement failed",
					"settlement_id", settlement.ID, "error", err)
			}
		}(s, settlement, maxRetry, retryDelayHours)
	}

	return nil
}

// disburseToMerchant melakukan transfer ke rekening merchant via integration-gateway.
// Dipanggil dari goroutine oleh ProcessPendingSettlements.
func (s *merchantSettlementService) disburseToMerchant(ctx context.Context, settlement *domain.MerchantSettlement, maxRetry, retryDelayHours int) error {
	merchantUUID, err := uuid.Parse(settlement.MerchantID)
	if err != nil {
		return s.markFailed(ctx, settlement, fmt.Sprintf("invalid merchant_id: %s", settlement.MerchantID), maxRetry, retryDelayHours)
	}

	// 1. Ambil info rekening dan konteks market merchant dari merchants table.
	bankInfo, err := s.repo.GetMerchantBankInfo(ctx, merchantUUID)
	if err != nil {
		return s.markFailed(ctx, settlement, fmt.Sprintf("failed to get merchant bank info: %v", err), maxRetry, retryDelayHours)
	}

	// 2. Validasi bank info lengkap
	if !bankInfo.BankVerified {
		return s.markFailed(ctx, settlement,
			"merchant bank account not verified by admin — disbursement blocked",
			maxRetry, retryDelayHours)
	}
	if bankInfo.BankAccountCooldownUntil != nil && time.Now().Before(*bankInfo.BankAccountCooldownUntil) {
		return s.markFailed(ctx, settlement,
			fmt.Sprintf("merchant bank account cooldown active until %s — disbursement blocked", bankInfo.BankAccountCooldownUntil.UTC().Format(time.RFC3339)),
			maxRetry, retryDelayHours)
	}
	if settlement.CurrencyCode != "" && (settlement.CurrencyCode != bankInfo.CurrencyCode || settlement.MarketCode != bankInfo.MarketCode) {
		return s.markFailed(ctx, settlement,
			"merchant payout market/currency does not match verified payout account context",
			maxRetry, retryDelayHours)
	}
	if settlement.CurrencyCode != "" && !strings.EqualFold(settlement.CurrencyCode, "IDR") {
		return s.markFailed(ctx, settlement,
			"merchant payout currency is not supported by the configured payout gateway",
			maxRetry, retryDelayHours)
	}
	if bankInfo.BankCode == nil || *bankInfo.BankCode == "" ||
		bankInfo.BankAccountNumber == nil || *bankInfo.BankAccountNumber == "" ||
		bankInfo.BankAccountName == nil || *bankInfo.BankAccountName == "" {
		return s.markFailed(ctx, settlement,
			"merchant bank info incomplete (bank_code/account_number/account_name missing)",
			maxRetry, retryDelayHours)
	}

	// 2026 Financial Sanity Check: Block zero, negative, or abnormally large automated payouts
	if settlement.NetPayoutIDR <= 0 {
		return s.markFailed(ctx, settlement,
			fmt.Sprintf("invalid net payout amount IDR %d (must be > 0)", settlement.NetPayoutIDR),
			maxRetry, retryDelayHours)
	}
	if settlement.NetPayoutIDR > 500000000 {
		return s.markFailed(ctx, settlement,
			fmt.Sprintf("net payout amount IDR %d exceeds automated disbursement threshold (Rp 500M limit)", settlement.NetPayoutIDR),
			maxRetry, retryDelayHours)
	}

	// 3. Simpan bank snapshot ke metadata SEBELUM disburse (audit trail)
	settlement.Metadata["bank_snapshot"] = map[string]any{
		"bank_code":             *bankInfo.BankCode,
		"bank_account_name":     *bankInfo.BankAccountName,
		"masked_account_number": maskAccountNumber(*bankInfo.BankAccountNumber),
		"disbursed_amount_idr":  settlement.NetPayoutIDR,
		"disbursed_at":          time.Now().Format(time.RFC3339),
	}

	// 4. Panggil integration-gateway untuk disburse
	// ReferenceID HARUS stabil per settlement, bukan per percobaan.
	//
	// Sebelumnya nilai ini memakai time.Now().UnixMilli(), sehingga setiap
	// percobaan mengirim referensi berbeda untuk kewajiban yang sama. Provider
	// memakai ReferenceID sebagai identitas operasi; dengan referensi berbeda,
	// percobaan ulang setelah timeout dibaca sebagai pencairan BARU dan merchant
	// bisa dibayar dua kali. Ditambah lagi, reference yang tersimpan di baris
	// settlement hanya milik percobaan terakhir, sehingga rekonsiliasi tidak dapat
	// mencocokkan pencairan dengan settlement-nya.
	//
	// Turunan dari settlement.ID juga membuat dua settlement berbeda tidak pernah
	// bertabrakan, dan percobaan ulang mengirim identitas yang identik.
	disbRef := "SETTLE-" + settlement.ID.String()
	disbPayload := map[string]any{
		"ReferenceID":        disbRef,
		"Amount":             float64(settlement.NetPayoutIDR),
		"BeneficiaryName":    *bankInfo.BankAccountName,
		"BeneficiaryAccount": *bankInfo.BankAccountNumber,
		"BeneficiaryBank":    *bankInfo.BankCode,
		"Notes":              fmt.Sprintf("TEMBUS Merchant Settlement - PaymentLink %s", settlement.PaymentLinkID),
	}

	bodyBytes, err := json.Marshal(disbPayload)
	if err != nil {
		return s.markFailed(ctx, settlement, fmt.Sprintf("marshal disbursement payload failed: %v", err), maxRetry, retryDelayHours)
	}

	// Percobaan ulang cepat SEBELUM menyerahkan kegagalan ke penjadwal per jam.
	//
	// Kenapa aman: disbRef = "SETTLE-"+settlement.ID adalah identitas kewajiban,
	// bukan identitas percobaan, dan kedua adapter provider meneruskannya sebagai
	// X-Idempotency-Key (integration-gateway/internal/provider/xendit.go dan
	// midtrans.go). Percobaan ulang karena itu mengirim operasi yang sama, bukan
	// pencairan baru.
	//
	// Kenapa perlu: jalur lambat di bawah menjadwalkan ulang kegagalan dalam
	// satuan JAM (merchant_settlement_retry_delay_hours, default 1). Tanpa retry
	// di sini, satu gangguan jaringan beberapa detik berarti merchant menunggu
	// satu jam untuk uang yang seharusnya sudah berpindah — padahal percobaan
	// kedua sedetik kemudian hampir pasti berhasil.
	//
	// Request dibangun ulang tiap percobaan, bukan di-Clone: req.Body adalah
	// io.Reader sekali pakai, dan Clone berbagi Body yang sama. Percobaan kedua
	// akan mengirim badan kosong dan ditolak 400 — kegagalan yang terbaca seperti
	// kesalahan payload, bukan seperti kesalahan jaringan.
	var (
		lastErr  error
		lastResp *http.Response
	)
	retryErr := resilience.WithRetry(ctx, resilience.DefaultRetryConfig(), func() (bool, error) {
		attemptReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
			s.gatewayURL+"/api/internal/payment/disburse",
			bytes.NewReader(bodyBytes))
		if err != nil {
			lastErr = err
			return false, lastErr
		}
		attemptReq.Header.Set("Content-Type", "application/json")
		if s.internalAPIKey != "" {
			attemptReq.Header.Set("X-Internal-Api-Key", s.internalAPIKey)
		}

		resp, err := s.httpClient.Do(attemptReq)
		if err != nil {
			lastErr = err
			return true, lastErr
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("disbursement gateway status %d", resp.StatusCode)
			return true, lastErr
		}
		lastErr = nil
		lastResp = resp
		return false, nil
	})
	if retryErr != nil {
		return s.markFailed(ctx, settlement, fmt.Sprintf("disburse HTTP request failed: %v", lastErr), maxRetry, retryDelayHours)
	}
	resp := lastResp
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var errBody map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&errBody)
		return s.markFailed(ctx, settlement,
			fmt.Sprintf("disbursement gateway rejected (status %d): %v", resp.StatusCode, errBody),
			maxRetry, retryDelayHours)
	}

	// Pending bukan sukses dan bukan gagal. Provider (DOKU 2024300) sudah
	// menerima instruksi transfer tetapi dana belum settled:
	//
	//   - jangan UpdateCompleted: ledger rilis dan notifikasi "dana sudah
	//     masuk" akan berbohong ke merchant;
	//   - jangan markFailed/requeue: percobaan ulang memakai disbRef yang
	//     sama dan berisiko mengirim transfer kedua;
	//   - biarkan settlement di PROCESSING sampai rekonsiliasi status
	//     provider (QueryDisbursement) memastikan hasil akhirnya.
	//
	// Sapuan cron berikutnya hanya mengambil status HOLDING, sehingga baris
	// PROCESSING ini tidak akan di-disburse ulang secara otomatis.
	if settlementPayoutPending(resp) {
		slog.WarnContext(ctx, "merchant_settlement: disbursement pending at provider - awaiting reconciliation",
			"settlement_id", settlement.ID, "disbursement_ref", disbRef)
		return nil
	}

	// 5. Disbursement berhasil: update COMPLETED
	if err := s.repo.UpdateCompleted(ctx, settlement.ID, disbRef); err != nil {
		slog.ErrorContext(ctx, "merchant_settlement: UpdateCompleted failed after successful disburse — NEEDS RECONCILIATION",
			"settlement_id", settlement.ID, "disbursement_ref", disbRef, "error", err)
		// Jangan return error — uang sudah ditransfer. Ini kasus yang butuh manual reconciliation.
		// Dalam production: kirim alert ke Slack/Telegram + PagerDuty.
		return nil
	}

	s.postSettlementReleaseJournal(ctx, settlement, disbRef)

	slog.InfoContext(ctx, "merchant_settlement: COMPLETED",
		"settlement_id", settlement.ID,
		"merchant_id", settlement.MerchantID,
		"net_payout_idr", settlement.NetPayoutIDR,
		"disbursement_ref", disbRef)

	// 6. Notifikasi merchant: dana sudah masuk
	//
	// Notifikasi TIDAK boleh menjatuhkan proses. Dua cacat yang ditutup di sini:
	//
	//  1. notificationSvc bisa nil — service dikonstruksi tanpa notifier pada worker
	//     yang tidak perlu push. Pemanggilan metode pada pointer nil menyebabkan
	//     panik, dan panik itu terjadi SETELAH uang berpindah.
	//  2. Panik di dalam goroutine tidak dapat ditangkap pemanggil; ia menjatuhkan
	//     seluruh proses. Karena ProcessPendingSettlements memproses batch, satu
	//     merchant tanpa notifier akan menghentikan pencairan merchant lain di batch
	//     yang sama.
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.ErrorContext(ctx, "merchant_settlement: notification goroutine panicked",
					"settlement_id", settlement.ID, "panic", r)
			}
		}()
		if s.notificationSvc == nil {
			slog.WarnContext(ctx, "merchant_settlement: notification service unavailable, skipping merchant notice",
				"settlement_id", settlement.ID)
			return
		}
		notifCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.notificationSvc.Send(notifCtx, domain.NotificationRequest{
			UserID:  settlement.MerchantID,
			Title:   "Dana Telah Cair! 🎉",
			Message: fmt.Sprintf("Dana sebesar Rp %s untuk pesanan dari payment link Anda telah berhasil ditransfer ke rekening %s.", formatIDR(settlement.NetPayoutIDR), *bankInfo.BankCode),
			Channel: domain.ChannelPush,
			Data: map[string]string{
				"type":             "merchant_settlement_completed",
				"settlement_id":    settlement.ID.String(),
				"payment_link_id":  settlement.PaymentLinkID,
				"disbursement_ref": disbRef,
			},
		}); err != nil {
			slog.ErrorContext(notifCtx, "merchant_settlement: merchant notified of payout FAILED",
				"settlement_id", settlement.ID, "error", err)
		}
	}()

	return nil
}

// markFailed menangani kegagalan disbursement.
// Jika retry masih tersisa: requeue ke HOLDING dengan delay.
// Jika sudah habis: set FAILED permanen.
func (s *merchantSettlementService) markFailed(ctx context.Context, settlement *domain.MerchantSettlement, reason string, maxRetry, retryDelayHours int) error {
	slog.ErrorContext(ctx, "merchant_settlement: disbursement error",
		"settlement_id", settlement.ID, "reason", reason, "retry_count", settlement.RetryCount)

	if settlement.RetryCount < maxRetry {
		// Masih bisa retry: set ulang ke HOLDING dengan delay
		retryAt := time.Now().Add(time.Duration(retryDelayHours) * time.Hour)

		// Urutan dan jumlah panggilan di sini menentukan uang merchant.
		//
		// Sebelumnya RequeueForRetry dipanggil DUA kali untuk satu kegagalan
		// (sekali dengan error ditangani, sekali lagi dengan `_ =`) dan
		// UpdateFailed ditelan. Panggilan kedua tidak menambah nilai apa pun: ia
		// hanya menimpa jadwal retry yang sudah benar dengan nilai yang sama, dan
		// bila berbeda ia menyesatkan. Yang benar: catat kegagalan SEKALI, jadwalkan
		// retry SEKALI, dan jangan sembunyikan kegagalan keduanya.
		var persistErrs []error
		if updateErr := s.repo.UpdateFailed(ctx, settlement.ID, reason); updateErr != nil {
			slog.ErrorContext(ctx, "merchant_settlement: UpdateFailed failed",
				"settlement_id", settlement.ID, "error", updateErr)
			persistErrs = append(persistErrs, fmt.Errorf("catat kegagalan settlement: %w", updateErr))
		}
		if requeueErr := s.repo.RequeueForRetry(ctx, settlement.ID, retryAt); requeueErr != nil {
			slog.ErrorContext(ctx, "merchant_settlement: RequeueForRetry failed",
				"settlement_id", settlement.ID, "retry_at", retryAt, "error", requeueErr)
			persistErrs = append(persistErrs,
				fmt.Errorf("jadwalkan ulang settlement (retry_at %s): %w", retryAt.Format(time.RFC3339), requeueErr))
		}

		baseErr := fmt.Errorf("settlement %s failed (retry %d/%d): %s",
			settlement.ID, settlement.RetryCount+1, maxRetry, reason)
		if len(persistErrs) > 0 {
			// Kegagalan menyimpan status TIDAK boleh hilang: tanpa catatan,
			// settlement ini tidak akan pernah dicoba lagi dan tidak ada yang tahu.
			return errors.Join(append([]error{baseErr}, persistErrs...)...)
		}
		return baseErr
	}

	// Retry habis: set FAILED permanen
	var updateErr error
	if err := s.repo.UpdateFailed(ctx, settlement.ID, reason); err != nil {
		slog.ErrorContext(ctx, "merchant_settlement: UpdateFailed failed",
			"settlement_id", settlement.ID, "error", err)
		updateErr = err
	}
	alerting.AlertMerchantSettlementPermanentFailure(settlement.ID.String(), maxRetry)
	slog.ErrorContext(ctx, "merchant_settlement: PERMANENTLY FAILED — manual intervention required",
		"settlement_id", settlement.ID, "merchant_id", settlement.MerchantID, "reason", reason)
	baseErr := fmt.Errorf("settlement %s PERMANENTLY FAILED after %d retries: %s", settlement.ID, maxRetry, reason)
	if updateErr != nil {
		// Settlement yang gagal permanen TETAPI statusnya tidak tersimpan akan
		// terus terlihat "PROCESSING" dan dipungut ulang oleh sapuan berikutnya.
		return errors.Join(baseErr, fmt.Errorf("catat status FAILED permanen: %w", updateErr))
	}
	return baseErr
}
