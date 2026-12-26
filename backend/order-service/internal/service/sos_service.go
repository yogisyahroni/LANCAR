package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/pkg/resilience"
)

type DefaultSosService struct {
	sosRepo  domain.SosRepository
	notifSvc domain.NotificationService
}

func NewSosService(sr domain.SosRepository, ns domain.NotificationService) *DefaultSosService {
	return &DefaultSosService{
		sosRepo:  sr,
		notifSvc: ns,
	}
}

func (s *DefaultSosService) TriggerSOS(ctx context.Context, req domain.SosTriggerRequest) (uuid.UUID, error) {
	// 1. Simpan incident ke database
	incident := &domain.SosIncident{
		ID:              uuid.New(),
		VictimCourierID: req.VictimID,
		Latitude:        req.Latitude,
		Longitude:       req.Longitude,
		Status:          domain.SosStatusBroadcasted,
		CreatedAt:       time.Now(),
		UpdatedAt:       time.Now(),
	}

	if err := s.sosRepo.CreateIncident(ctx, incident); err != nil {
		return uuid.Nil, fmt.Errorf("failed to create sos incident: %w", err)
	}

	// 2. Cari max 5 kurir yang sedang online dalam radius 5KM menggunakan PostGIS ST_DWithin
	const radiusMeters = 5000.0 // 5 KM
	const maxHelpers = 5

	nearbyCouriers, err := s.sosRepo.GetNearbyCouriersForSOS(ctx, req.Latitude, req.Longitude, radiusMeters, maxHelpers)
	if err != nil {
		slog.ErrorContext(ctx, "SOS: gagal mencari kurir terdekat via PostGIS",
			"incident_id", incident.ID,
			"error", err,
		)
		// Jangan gagalkan incident, broadcast tetap dilakukan via log agar tim ops tahu
		return incident.ID, nil
	}

	if len(nearbyCouriers) == 0 {
		slog.WarnContext(ctx, "SOS: tidak ada kurir online dalam radius 5KM",
			"incident_id", incident.ID,
			"lat", req.Latitude,
			"lng", req.Longitude,
		)
		return incident.ID, nil
	}

	slog.InfoContext(ctx, "SOS: ditemukan kurir terdekat",
		"incident_id", incident.ID,
		"courier_count", len(nearbyCouriers),
	)

	// 3. Kumpulkan semua User ID kurir penolong
	userIDs := make([]uuid.UUID, 0, len(nearbyCouriers))
	for _, c := range nearbyCouriers {
		userIDs = append(userIDs, c.UserID)
	}

	// 4. Ambil FCM token dari tabel user_devices (satu user bisa punya banyak device)
	tokensMap, err := s.sosRepo.GetFCMTokensByUserIDs(ctx, userIDs)
	if err != nil {
		slog.ErrorContext(ctx, "SOS: gagal mengambil FCM token dari user_devices",
			"incident_id", incident.ID,
			"error", err,
		)
		return incident.ID, nil
	}

	// 5. Buat payload notifikasi FCM
	payload := map[string]string{
		"type":        "sos_emergency_dispatch",
		"incident_id": incident.ID.String(),
		"victim_lat":  fmt.Sprintf("%f", req.Latitude),
		"victim_lng":  fmt.Sprintf("%f", req.Longitude),
		"title":       "⚠️ PANGGILAN DARURAT (SOS)",
		"body":        "Rekan Anda membutuhkan bantuan! Ketuk untuk melihat lokasi dan memberikan pertolongan.",
	}

	// 6. Kirimkan FCM ke setiap kurir secara paralel menggunakan goroutine
	var wg sync.WaitGroup
	for _, courier := range nearbyCouriers {
		tokens, ok := tokensMap[courier.UserID]
		if !ok || len(tokens) == 0 {
			slog.WarnContext(ctx, "SOS: kurir tidak punya FCM token aktif",
				"incident_id", incident.ID,
				"user_id", courier.UserID,
				"distance_m", courier.DistanceMeters,
			)
			continue
		}

		for _, token := range tokens {
			wg.Add(1)
			go func(fcmToken string, uid uuid.UUID, distM float64) {
				defer wg.Done()
				if err := sendFCMPushNotification(fcmToken, payload); err != nil {
					slog.ErrorContext(context.Background(), "SOS: gagal kirim FCM ke kurir",
						"incident_id", incident.ID,
						"user_id", uid,
						"distance_m", distM,
						"error", err,
					)
				} else {
					slog.InfoContext(context.Background(), "SOS: FCM terkirim ke kurir penolong",
						"incident_id", incident.ID,
						"user_id", uid,
						"distance_m", distM,
					)
				}
			}(token, courier.UserID, courier.DistanceMeters)
		}
	}
	// Tunggu semua goroutine FCM selesai (max 10 detik, non-blocking terhadap response HTTP)
	go func() {
		wg.Wait()
		slog.InfoContext(context.Background(), "SOS: broadcast selesai",
			"incident_id", incident.ID,
			"target_count", len(nearbyCouriers),
		)
	}()

	return incident.ID, nil
}

func (s *DefaultSosService) AcceptSOS(ctx context.Context, req domain.SosAcceptRequest) (*domain.SosIncident, error) {
	incident, err := s.sosRepo.GetIncidentByID(ctx, req.IncidentID)
	if err != nil {
		return nil, fmt.Errorf("failed to find incident: %w", err)
	}

	count, err := s.sosRepo.GetHelperCountByIncident(ctx, req.IncidentID)
	if err != nil {
		return nil, fmt.Errorf("failed to check helper count: %w", err)
	}

	if count >= 5 {
		return nil, errors.New("kuota penolong penuh (max 5)")
	}

	if err := s.sosRepo.AddHelperToIncident(ctx, req.IncidentID, req.HelperID); err != nil {
		return nil, fmt.Errorf("failed to add helper to incident: %w", err)
	}

	if incident.Status == domain.SosStatusBroadcasted {
		incident.Status = domain.SosStatusAccepted
		incident.UpdatedAt = time.Now()
		if err := s.sosRepo.UpdateIncident(ctx, incident); err != nil {
			slog.ErrorContext(ctx, "failed to update incident status to accepted", "error", err)
		}
	}

	// BUG-2: Notify the victim that a helper is coming
	go func() {
		helperName, err := s.sosRepo.GetUserNameByID(context.Background(), req.HelperID)
		if err != nil {
			helperName = "Seorang Kurir"
			slog.Warn("failed to get helper name for SOS accept notification", "error", err)
		}

		victimUserID, err := s.sosRepo.GetUserIDByCourierProfileID(context.Background(), incident.VictimCourierID)
		if err != nil {
			slog.Error("failed to get victim user id for SOS accept notification", "error", err)
			return
		}

		s.sendFCMPushNotification(context.Background(), []uuid.UUID{victimUserID}, "sos_helper_accepted", map[string]string{
			"incident_id": incident.ID.String(),
			"helper_name": helperName,
			"message":     fmt.Sprintf("%s sedang menuju lokasimu untuk memberikan bantuan.", helperName),
		})
	}()

	return incident, nil
}

func (s *DefaultSosService) SubmitHelperReport(ctx context.Context, req domain.SosSubmitReportRequest) error {
	incident, err := s.sosRepo.GetIncidentByID(ctx, req.IncidentID)
	if err != nil {
		return fmt.Errorf("failed to find incident: %w", err)
	}

	if incident.Status != domain.SosStatusAccepted && incident.Status != domain.SosStatusBroadcasted {
		return errors.New("SOS incident is already resolved or in invalid state")
	}

	// Only a courier on this incident may report on it.
	//
	// The consensus that decides prank-vs-real is built from these reports, so an
	// outsider filing one can push the vote on an incident they have nothing to do
	// with - and the report is attributed to a courier who never went to the scene.
	// Checked before the report is stored and before consensus is triggered.
	reportHelpers, err := s.sosRepo.GetHelpersByIncident(ctx, req.IncidentID)
	if err != nil {
		return fmt.Errorf("failed to read helpers for incident: %w", err)
	}
	canReport := false
	for _, h := range reportHelpers {
		if h.HelperCourierID == req.HelperID {
			canReport = true
			break
		}
	}
	if !canReport {
		slog.WarnContext(ctx, "SOS helper report refused: courier is not a helper for this incident",
			"incident_id", req.IncidentID, "courier_id", req.HelperID)
		return fmt.Errorf("incident is not assigned to this courier")
	}

	if err := s.sosRepo.UpdateHelperReport(ctx, req.IncidentID, req.HelperID, req.Verdict, req.PhotoURL); err != nil {
		return fmt.Errorf("failed to submit helper report: %w", err)
	}

	// Trigger consensus check asynchronously or synchronously
	return s.CheckAndResolveConsensus(ctx, req.IncidentID)
}

func (s *DefaultSosService) CheckAndResolveConsensus(ctx context.Context, incidentID uuid.UUID) error {
	incident, err := s.sosRepo.GetIncidentByID(ctx, incidentID)
	if err != nil {
		return fmt.Errorf("failed to find incident: %w", err)
	}

	if incident.Status != domain.SosStatusAccepted && incident.Status != domain.SosStatusBroadcasted {
		return nil // already resolved
	}

	helpers, err := s.sosRepo.GetHelpersByIncident(ctx, incidentID)
	if err != nil {
		return fmt.Errorf("failed to fetch helpers for consensus: %w", err)
	}

	var fakeCount, realCount int
	var fakeHelpers, realHelpers []domain.SosHelper

	for _, h := range helpers {
		if h.Verdict != nil {
			if *h.Verdict == "PRANK" {
				fakeCount++
				fakeHelpers = append(fakeHelpers, h)
			} else if *h.Verdict == "REAL" {
				realCount++
				realHelpers = append(realHelpers, h)
			}
		}
	}

	now := time.Now()

	// Timeout logic check (e.g. 30 mins)
	isTimeout := now.Sub(incident.CreatedAt) > 30*time.Minute

	// Consensus logic: 3 votes wins.
	if fakeCount >= 3 || (isTimeout && fakeCount > realCount) {
		return s.executeResolution(ctx, incident, domain.SosStatusResolvedFake, fakeHelpers)
	} else if realCount >= 3 || (isTimeout && realCount >= fakeCount && realCount > 0) {
		return s.executeResolution(ctx, incident, domain.SosStatusResolvedReal, realHelpers)
	} else if isTimeout && fakeCount == 0 && realCount == 0 {
		// No one reported, just close it
		incident.Status = domain.SosStatusAbandoned
		incident.UpdatedAt = now
		// Kegagalan menyimpan status TIDAK boleh ditelan: insiden yang tetap
		// terlihat aktif akan terus disapu sebagai kedaluwarsa, dan pemanggil
		// mengira sudah ditutup.
		if err := s.sosRepo.UpdateIncident(ctx, incident); err != nil {
			return fmt.Errorf("tutup insiden SOS %s sebagai abandoned: %w", incident.ID, err)
		}
		// Set helpers to abandoned. Satu helper gagal tidak boleh menyembunyikan
		// sisanya, tetapi kegagalannya tetap harus dilaporkan.
		var helperErrs []error
		for _, h := range helpers {
			if err := s.sosRepo.UpdateHelperStatus(ctx, incidentID, h.HelperCourierID, string(domain.SosStatusAbandoned)); err != nil {
				helperErrs = append(helperErrs, fmt.Errorf("helper %s: %w", h.HelperCourierID, err))
			}
		}
		if len(helperErrs) > 0 {
			return fmt.Errorf("insiden %s ditutup tetapi status %d helper gagal dicatat: %w",
				incident.ID, len(helperErrs), errors.Join(helperErrs...))
		}
		return nil
	} else if isTimeout && fakeCount == realCount {
		incident.Status = domain.SosStatusDisputed
		incident.UpdatedAt = now
		if err := s.sosRepo.UpdateIncident(ctx, incident); err != nil {
			return fmt.Errorf("tandai insiden SOS %s sebagai disputed: %w", incident.ID, err)
		}
		return nil
	}

	// Not enough votes yet, and not timed out
	return nil
}

func (s *DefaultSosService) CloseStaleIncidents(ctx context.Context) error {
	incidents, err := s.sosRepo.GetStaleIncidents(ctx, 30*time.Minute)
	if err != nil {
		return fmt.Errorf("failed to get stale incidents: %w", err)
	}

	for _, inc := range incidents {
		slog.InfoContext(ctx, "Closing stale SOS incident", "incident_id", inc.ID)
		if err := s.CheckAndResolveConsensus(ctx, inc.ID); err != nil {
			slog.ErrorContext(ctx, "failed to close stale SOS incident", "incident_id", inc.ID, "error", err)
		}
	}
	return nil
}

func (s *DefaultSosService) executeResolution(ctx context.Context, incident *domain.SosIncident, status domain.SosStatus, winningHelpers []domain.SosHelper) error {
	now := time.Now()
	incident.Status = status
	incident.ResolvedAt = &now
	incident.UpdatedAt = now

	if err := s.sosRepo.UpdateIncident(ctx, incident); err != nil {
		return err
	}

	if status == domain.SosStatusResolvedFake {
		// Penalty to victim: 100k
		go deductFakeSosPenalty(ctx, incident.VictimCourierID, 100000, incident.ID.String())

		// Check and apply suspend/terminate
		count, err := s.sosRepo.CountFakeSOSByVictim(ctx, incident.VictimCourierID)
		if err == nil {
			if count == 2 {
				slog.WarnContext(ctx, "Courier suspended due to 2nd fake SOS", "courier", incident.VictimCourierID)
				// Penangguhan TIDAK boleh menggagalkan resolve insiden yang sudah
				// terjadi, tetapi kegagalannya juga tidak boleh hilang: driver yang
				// dilaporkan melakukan SOS palsu tetap bisa mengambil order, dan
				// tidak ada yang tahu bahwa tindakan pencegahannya tidak tersimpan.
				if suspendErr := s.sosRepo.SuspendCourier(ctx, incident.VictimCourierID, 3*24*time.Hour); suspendErr != nil {
					slog.ErrorContext(ctx, "SOS fake: suspend NOT persisted — courier remains active",
						"courier", incident.VictimCourierID,
						"incident_id", incident.ID,
						"fake_sos_count", count,
						"error", suspendErr)
				}
			} else if count >= 3 {
				slog.WarnContext(ctx, "Courier terminated due to 3 or more fake SOS", "courier", incident.VictimCourierID)
				if termErr := s.sosRepo.TerminateCourier(ctx, incident.VictimCourierID); termErr != nil {
					slog.ErrorContext(ctx, "SOS fake: termination NOT persisted — courier remains active",
						"courier", incident.VictimCourierID,
						"incident_id", incident.ID,
						"fake_sos_count", count,
						"error", termErr)
				}
			}
		}

		// Reward winning helpers (divide 100k equally, up to 33.3k each, but maybe just 20k flat per helper as agreed)
		for _, h := range winningHelpers {
			go creditSosHelperReward(ctx, h.HelperCourierID, 20000, incident.ID.String())
			if pmErr := s.sosRepo.SetPriorityMultiplier(context.Background(), h.HelperCourierID, 24*time.Hour); pmErr != nil {
				slog.ErrorContext(ctx, "SOS helper priority multiplier NOT applied",
					"helper", h.HelperCourierID, "incident_id", incident.ID, "error", pmErr)
			}
		}
	} else if status == domain.SosStatusResolvedReal {
		for _, h := range winningHelpers {
			if pmErr := s.sosRepo.SetPriorityMultiplier(context.Background(), h.HelperCourierID, 24*time.Hour); pmErr != nil {
				slog.ErrorContext(ctx, "SOS helper priority multiplier NOT applied",
					"helper", h.HelperCourierID, "incident_id", incident.ID, "error", pmErr)
			}
		}
	}

	// 🚨 Send FCM to the Victim to CLEAR their local Tamper alarm
	go func() {
		victimUserID, err := s.sosRepo.GetUserIDByCourierProfileID(context.Background(), incident.VictimCourierID)
		if err == nil {
			s.sendFCMPushNotification(context.Background(), []uuid.UUID{victimUserID}, "sos_resolved", map[string]string{
				"incident_id": incident.ID.String(),
				"title":       "🚨 SOS Selesai",
				"message":     "Insiden SOS telah ditutup. Sistem peringatan dinormalkan kembali.",
			})
		}
	}()

	// MINOR-2: Notify all helpers that the case is closed
	go func() {
		allHelpers, err := s.sosRepo.GetHelpersByIncident(context.Background(), incident.ID)
		if err == nil {
			var helperUserIDs []uuid.UUID
			for _, h := range allHelpers {
				if uid, err := s.sosRepo.GetUserIDByCourierProfileID(context.Background(), h.HelperCourierID); err == nil {
					helperUserIDs = append(helperUserIDs, uid)
				}
			}
			if len(helperUserIDs) > 0 {
				s.sendFCMPushNotification(context.Background(), helperUserIDs, "sos_case_closed", map[string]string{
					"incident_id": incident.ID.String(),
					"title":       "✅ Kasus SOS Ditutup",
					"message":     "Kasus darurat telah diselesaikan, terima kasih atas respons Anda.",
				})
			}
		}
	}()

	return nil
}

// postSosWallet memanggil satu endpoint uang di payment-service dengan percobaan
// ulang yang aman.
//
// Kenapa retry aman di sini: penerimanya idempoten per reference_id. Lihat
// payment-service/internal/service/wallet_service.go — DeductFakeSosPenalty dan
// CreditSosHelperReward memeriksa GetTransactionByReferenceID sebelum uang
// bergerak, dan reference_id-nya adalah ID insiden, bukan ID percobaan. Sebelum
// 2026-12-19 kedua fungsi itu TIDAK memeriksanya, dan menambahkan retry di sini
// akan menjadi cacat; test regresinya ada di
// payment-service/internal/service/sos_idempotency_test.go.
//
// Kenapa request dibangun ulang tiap percobaan: body adalah io.Reader sekali
// pakai. Mengulang request yang sama akan mengirim body kosong pada percobaan
// kedua dan menghasilkan 400 yang terbaca seperti kesalahan pemanggil.
//
// Yang juga diperbaiki di sini: fungsi lama tidak pernah memeriksa status
// respons sama sekali, sehingga 500 dari payment-service ditelan diam-diam dan
// penalti yang tidak pernah tercatat tampak seperti berhasil. Pemanggilnya
// berjalan di goroutine sendiri, jadi kegagalan hanya bisa terlihat lewat log —
// karena itu kegagalan kini dicatat dengan tingkat error, bukan hilang.
func postSosWallet(ctx context.Context, path, referenceID string, payload map[string]any) error {
	paymentServiceURL := os.Getenv("PAYMENT_SERVICE_URL")
	if paymentServiceURL == "" {
		paymentServiceURL = "http://payment-service:8084"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode sos wallet payload: %w", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	var (
		lastErr  error
		lastResp *http.Response
	)
	retryErr := resilience.WithRetry(ctx, resilience.DefaultRetryConfig(), func() (bool, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, paymentServiceURL+path, bytes.NewReader(body))
		if err != nil {
			lastErr = fmt.Errorf("build sos wallet request: %w", err)
			return false, lastErr
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-API-Key", os.Getenv("INTERNAL_API_KEY"))

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("sos wallet call failed: %w", err)
			return true, lastErr
		}
		if resp.StatusCode >= 500 {
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("sos wallet status %d for reference %s", resp.StatusCode, referenceID)
			return true, lastErr
		}
		lastErr = nil
		lastResp = resp
		return false, nil
	})
	if retryErr != nil {
		return lastErr
	}
	defer lastResp.Body.Close()
	if lastResp.StatusCode < 200 || lastResp.StatusCode >= 300 {
		return fmt.Errorf("sos wallet rejected reference %s: status %d", referenceID, lastResp.StatusCode)
	}
	return nil
}

func deductFakeSosPenalty(ctx context.Context, victimID uuid.UUID, amount int64, referenceID string) {
	payload := map[string]any{
		"victim_id":    victimID,
		"amount":       amount,
		"reference_id": referenceID,
	}
	if err := postSosWallet(ctx, "/api/internal/wallet/sos-penalty", referenceID, payload); err != nil {
		// Tingkat error, bukan warn: uang tidak berpindah dan tidak ada yang
		// akan memperbaikinya sendiri. Kegagalan harus terlihat di log.
		slog.ErrorContext(ctx, "SOS penalty NOT applied", "reference_id", referenceID, "amount", amount, "error", err)
	}
}

func creditSosHelperReward(ctx context.Context, helperID uuid.UUID, amount int64, referenceID string) {
	payload := map[string]any{
		"helper_id":    helperID,
		"amount":       amount,
		"reference_id": referenceID,
	}
	if err := postSosWallet(ctx, "/api/internal/wallet/sos-reward", referenceID, payload); err != nil {
		slog.ErrorContext(ctx, "SOS helper reward NOT applied", "reference_id", referenceID, "amount", amount, "error", err)
	}
}

func (s *DefaultSosService) ArriveAtSOS(ctx context.Context, req domain.SosArriveRequest) error {
	incident, err := s.sosRepo.GetIncidentByID(ctx, req.IncidentID)
	if err != nil {
		return fmt.Errorf("failed to get incident: %w", err)
	}

	if incident.Status == domain.SosStatusResolvedFake || incident.Status == domain.SosStatusResolvedReal {
		return fmt.Errorf("incident is already resolved")
	}

	// Only a courier who accepted this incident may declare arrival.
	//
	// This check used to be missing: ArriveAtSOS took the incident by ID, checked
	// its status and resolved it (sos_service.go:494-517). Any authenticated courier
	// who knew or guessed an incident UUID could therefore close someone else's SOS.
	// The victim's emergency ends silently, the responding couriers are told by push
	// that help arrived, and the resolution is attributed to a stranger - on a
	// safety feature that is the entire value of the feature gone.
	//
	// Checked before any side effect: no helper status, no incident update, no push.
	helpers, err := s.sosRepo.GetHelpersByIncident(ctx, req.IncidentID)
	if err != nil {
		return fmt.Errorf("failed to read helpers for incident: %w", err)
	}
	isHelper := false
	for _, h := range helpers {
		if h.HelperCourierID == req.HelperID {
			isHelper = true
			break
		}
	}
	if !isHelper {
		slog.WarnContext(ctx, "SOS arrival refused: courier is not a helper for this incident",
			"incident_id", req.IncidentID, "courier_id", req.HelperID)
		return fmt.Errorf("incident is not assigned to this courier")
	}

	// Update helper status to ARRIVED
	if err := s.sosRepo.UpdateHelperStatus(ctx, req.IncidentID, req.HelperID, "ARRIVED"); err != nil {
		slog.ErrorContext(ctx, "failed to update helper status to ARRIVED", "error", err)
	}

	// Resolve the incident
	now := time.Now()
	incident.Status = domain.SosStatusResolvedReal
	incident.ResolvedAt = &now
	incident.UpdatedAt = now

	if err := s.sosRepo.UpdateIncident(ctx, incident); err != nil {
		return fmt.Errorf("failed to resolve incident: %w", err)
	}

	// Notify Victim
	victimUserID, err := s.sosRepo.GetUserIDByCourierProfileID(context.Background(), incident.VictimCourierID)
	if err == nil {
		s.sendFCMPushNotification(context.Background(), []uuid.UUID{victimUserID}, "sos_resolved", map[string]string{
			"incident_id": incident.ID.String(),
			"message":     "Bantuan telah tiba di lokasi Anda.",
		})
	}

	// Notify other helpers that it's resolved
	allHelpers, err := s.sosRepo.GetHelpersByIncident(context.Background(), incident.ID)
	if err == nil {
		var helperUserIDs []uuid.UUID
		for _, h := range allHelpers {
			if h.HelperCourierID != req.HelperID {
				if uid, err := s.sosRepo.GetUserIDByCourierProfileID(context.Background(), h.HelperCourierID); err == nil {
					helperUserIDs = append(helperUserIDs, uid)
				}
			}
		}
		if len(helperUserIDs) > 0 {
			s.sendFCMPushNotification(context.Background(), helperUserIDs, "sos_case_closed", map[string]string{
				"incident_id": incident.ID.String(),
				"message":     "Bantuan sudah ditangani oleh kurir lain. Anda bisa kembali bekerja.",
			})
		}
	}

	return nil
}

func (s *DefaultSosService) MarkAsTampered(ctx context.Context, req domain.SosTamperRequest) error {
	incident, err := s.sosRepo.GetIncidentByID(ctx, req.IncidentID)
	if err != nil {
		return fmt.Errorf("failed to get incident: %w", err)
	}

	if incident.Status == domain.SosStatusResolvedFake || incident.Status == domain.SosStatusResolvedReal {
		return fmt.Errorf("incident is already resolved")
	}

	// Only the victim of this incident may report its own GPS as tampered.
	//
	// Tamper marking flags the incident and suspends the caller's account for three
	// days. Without this check any courier could flag someone else's incident, and
	// the account that actually got suspended would be an uninvolved one.
	if incident.VictimCourierID != req.VictimID {
		slog.WarnContext(ctx, "SOS tamper report refused: caller is not the victim of this incident",
			"incident_id", req.IncidentID, "caller_id", req.VictimID)
		return fmt.Errorf("incident does not belong to this courier")
	}

	slog.WarnContext(ctx, "SUSPICIOUS: GPS TURNED OFF DURING SOS",
		"incident_id", req.IncidentID,
		"victim_id", req.VictimID,
	)

	err = s.sosRepo.MarkAsTampered(ctx, req.IncidentID)
	if err != nil {
		return err
	}

	// Otomatis bekukan akun selama 3 hari karena sabotase
	if err := s.sosRepo.SuspendCourier(ctx, req.VictimID, 3*24*time.Hour); err != nil {
		slog.ErrorContext(ctx, "failed to auto-suspend courier for GPS tampering", "error", err, "victim_id", req.VictimID)
	}

	return nil
}

// sendFCMPushNotification mengirim FCM data-only push notification ke satu device token
// melalui NOTIFICATION_PUSH_PROVIDER_URL (notification-service internal endpoint).
// Ini adalah fire-and-forget — dipanggil dari goroutine paralel.
func sendFCMPushNotification(deviceToken string, data map[string]string) error {
	pushURL := os.Getenv("NOTIFICATION_PUSH_PROVIDER_URL")
	if pushURL == "" {
		return fmt.Errorf("NOTIFICATION_PUSH_PROVIDER_URL tidak dikonfigurasi di environment")
	}

	payload := map[string]interface{}{
		"device_token": deviceToken,
		"data":         data,
		"priority":     "high",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("gagal encode FCM payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, pushURL+"/internal/push", bytes.NewBuffer(body))
	if err != nil {
		return fmt.Errorf("gagal membuat HTTP request ke push provider: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	pushToken := os.Getenv("NOTIFICATION_PUSH_PROVIDER_TOKEN")
	if pushToken != "" {
		req.Header.Set("Authorization", "Bearer "+pushToken)
	}

	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("FCM provider HTTP error: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("FCM provider menolak request, status: %d", resp.StatusCode)
	}
	return nil
}

func (s *DefaultSosService) sendFCMPushNotification(ctx context.Context, userIDs []uuid.UUID, pushType string, data map[string]string) {
	if data == nil {
		data = make(map[string]string)
	}
	data["type"] = pushType

	tokensMap, err := s.sosRepo.GetFCMTokensByUserIDs(ctx, userIDs)
	if err != nil {
		slog.ErrorContext(ctx, "failed to get FCM tokens for push notification", "error", err)
		return
	}

	for _, tokens := range tokensMap {
		for _, token := range tokens {
			go func(t string) {
				if err := sendFCMPushNotification(t, data); err != nil {
					// FCM registration tokens are credentials. Never put the token
					// itself into logs; the structured error remains actionable.
					slog.WarnContext(ctx, "failed to send FCM push notification", "error", err)
				}
			}(token)
		}
	}
}
