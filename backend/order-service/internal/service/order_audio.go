package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"tembus/order-service/internal/domain"
)

// F8: rekaman audio perjalanan.
//
// Aturan bentuk data (retensi, alasan akses, kelengkapan consent, enkripsi)
// hidup di domain. Berkas ini hanya menyambungkan aturan itu ke order, sesi
// pengguna, dan penyimpanan. Urutan tiap method sengaja: mahal atau berbahaya
// paling akhir, sehingga permintaan yang jelas ditolak tidak menyentuh database
// atau kripto.

func (s *orderServiceImpl) rideAudioWired() error {
	if s.rideAudioRepo == nil {
		return errors.New("ride audio repository is not wired")
	}
	return nil
}

// rideAudioOrder mengambil order dan memastikan itu perjalanan ride. Order
// parcel atau food tidak punya dua pihak di dalam kendaraan yang bisa merekam.
func (s *orderServiceImpl) rideAudioOrder(ctx context.Context, orderID string) (*domain.Order, error) {
	order, err := s.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	if !domain.IsRideOrder(order) {
		return nil, domain.ErrNotFound
	}
	return order, nil
}

// rideAudioPolicy membaca tiga konfigurasi efektif. Fail closed: tanpa
// pembaca konfigurasi fitur dianggap OFF, bukan ON dengan default.
func (s *orderServiceImpl) rideAudioPolicy(ctx context.Context) (domain.RideAudioPolicy, error) {
	if s.configRepo == nil {
		return domain.RideAudioPolicy{}, domain.ErrRideAudioDisabled
	}
	enabled, err := s.rideAudioBoolConfig(ctx, domain.RideAudioConfigEnabled, false)
	if err != nil {
		return domain.RideAudioPolicy{}, err
	}
	dualConsent, err := s.rideAudioBoolConfig(ctx, domain.RideAudioConfigDualConsentRequired, true)
	if err != nil {
		return domain.RideAudioPolicy{}, err
	}
	retention := s.configRepo.GetIntConfig(ctx, domain.RideAudioConfigRetentionDays, domain.DefaultRideAudioRetentionDays)
	return domain.NormalizeRideAudioPolicy(enabled, retention, dualConsent), nil
}

// rideAudioBoolConfig membaca konfigurasi JSON boolean. ConfigRepository tidak
// punya getter boolean, dan menambahkan method ke interface itu memaksa semua
// test double yang sudah ada ikut berubah.
func (s *orderServiceImpl) rideAudioBoolConfig(ctx context.Context, key string, fallback bool) (bool, error) {
	cfg, err := s.configRepo.GetConfig(ctx, key)
	if err != nil {
		return false, err
	}
	if cfg == nil {
		return fallback, nil
	}
	var value bool
	if err := json.Unmarshal(cfg.Value, &value); err != nil {
		return fallback, nil
	}
	return value, nil
}

// rideAudioKey membaca kunci enkripsi at-rest. Dipanggil sebelum database
// disentuh: merekam tanpa kunci sah berarti audio tersimpan tanpa enkripsi, dan
// itu lebih buruk daripada tidak merekam.
func (s *orderServiceImpl) rideAudioKey() ([]byte, error) {
	return domain.LoadRideAudioKey(os.Getenv(domain.RideAudioKeyEnv))
}

// rideAudioPartyFor memastikan pengguna memang pihak yang disebut pada order.
// Pihak diambil dari body, jadi tanpa pemeriksaan ini penumpang dapat mencatat
// persetujuan atas nama kurir dan memenuhi syarat dua pihak sendirian.
func (s *orderServiceImpl) rideAudioPartyFor(order *domain.Order, userID string, party domain.RideAudioParty) error {
	switch party {
	case domain.RideAudioPartyCustomer:
		if order.CustomerID != userID {
			return domain.ErrForbidden
		}
		return nil
	case domain.RideAudioPartyCourier:
		if order.CourierID == nil || *order.CourierID != userID {
			return domain.ErrForbidden
		}
		return nil
	default:
		return fmt.Errorf("%w: pihak %q tidak dikenal", domain.ErrRideAudioInvalidInput, party)
	}
}

// rideAudioTwoPartyConsent memastikan kedua pihak setuju pada versi kebijakan
// yang sama. Persetujuan pada dokumen berbeda tidak dihitung sebagai sepakat:
// dua tanda tangan di dua teks berbeda bukan satu kesepakatan.
func rideAudioTwoPartyConsent(consents []domain.RideAudioConsent) error {
	var customerVersion, courierVersion string
	for _, c := range consents {
		switch c.Party {
		case domain.RideAudioPartyCustomer:
			if customerVersion == "" {
				customerVersion = c.PolicyVersion
			}
		case domain.RideAudioPartyCourier:
			if courierVersion == "" {
				courierVersion = c.PolicyVersion
			}
		}
	}
	if customerVersion == "" || courierVersion == "" || customerVersion != courierVersion {
		return domain.ErrRideAudioConsentMissing
	}
	return nil
}

// SubmitRideAudioConsent mencatat persetujuan satu pihak.
func (s *orderServiceImpl) SubmitRideAudioConsent(ctx context.Context, userID, orderID string, req domain.RideAudioConsentRequest) error {
	if err := s.rideAudioWired(); err != nil {
		return err
	}
	order, err := s.rideAudioOrder(ctx, orderID)
	if err != nil {
		return err
	}
	policy, err := s.rideAudioPolicy(ctx)
	if err != nil {
		return err
	}
	if !policy.Enabled {
		return domain.ErrRideAudioDisabled
	}
	if err := s.rideAudioPartyFor(order, userID, req.Party); err != nil {
		return err
	}
	consent := domain.RideAudioConsent{
		OrderID:       order.ID,
		Party:         req.Party,
		UserID:        userID,
		PolicyVersion: strings.TrimSpace(req.PolicyVersion),
	}
	if err := domain.ValidateRideAudioConsent(consent); err != nil {
		return err
	}
	return s.rideAudioRepo.SaveRideAudioConsent(ctx, consent)
}

// StartRideAudioRecording membuka sesi rekaman untuk kurir yang ditugaskan.
func (s *orderServiceImpl) StartRideAudioRecording(ctx context.Context, courierUserID, orderID string) (domain.RideAudioSession, error) {
	if err := s.rideAudioWired(); err != nil {
		return domain.RideAudioSession{}, err
	}
	policy, err := s.rideAudioPolicy(ctx)
	if err != nil {
		return domain.RideAudioSession{}, err
	}
	if !policy.Enabled {
		return domain.RideAudioSession{}, domain.ErrRideAudioDisabled
	}
	if _, err := s.rideAudioKey(); err != nil {
		return domain.RideAudioSession{}, err
	}
	order, err := s.rideAudioOrder(ctx, orderID)
	if err != nil {
		return domain.RideAudioSession{}, err
	}
	if order.CourierID == nil || *order.CourierID != courierUserID {
		return domain.RideAudioSession{}, domain.ErrForbidden
	}
	existing := domain.RideAudioStatus("")
	meta, err := s.rideAudioRepo.GetRideAudioRecording(ctx, order.ID)
	switch {
	case err == nil:
		existing = meta.Status
	case !errors.Is(err, domain.ErrNotFound):
		return domain.RideAudioSession{}, err
	}
	if policy.DualConsentRequired {
		consents, err := s.rideAudioRepo.ListRideAudioConsents(ctx, order.ID)
		if err != nil {
			return domain.RideAudioSession{}, err
		}
		if err := rideAudioTwoPartyConsent(consents); err != nil {
			return domain.RideAudioSession{}, err
		}
	}
	session, err := domain.ValidateRideAudioStart(domain.RideAudioStartInput{
		OrderID:       order.ID,
		CourierID:     courierUserID,
		Stage:         order.Status,
		Existing:      existing,
		RetentionDays: policy.RetentionDays,
		Now:           time.Now(),
	})
	if err != nil {
		return domain.RideAudioSession{}, err
	}
	if err := s.rideAudioRepo.OpenRideAudioSession(ctx, session.OrderID, session.CourierID, session.RetentionUntil); err != nil {
		return domain.RideAudioSession{}, err
	}
	return session, nil
}

// UploadRideAudioRecording mengenkripsi audio dari perangkat kurir lalu
// menyimpannya. Ukuran plaintext dibatasi handler lewat MaxBytesReader; batas
// domain memeriksa ulang hasilnya.
func (s *orderServiceImpl) UploadRideAudioRecording(ctx context.Context, courierUserID, orderID string, req domain.RideAudioUploadRequest) error {
	if err := s.rideAudioWired(); err != nil {
		return err
	}
	policy, err := s.rideAudioPolicy(ctx)
	if err != nil {
		return err
	}
	if !policy.Enabled {
		return domain.ErrRideAudioDisabled
	}
	key, err := s.rideAudioKey()
	if err != nil {
		return err
	}
	order, err := s.rideAudioOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if order.CourierID == nil || *order.CourierID != courierUserID {
		return domain.ErrForbidden
	}
	ciphertext, nonce, err := domain.SealRideAudio(req.Audio, key)
	if err != nil {
		return err
	}
	upload := domain.RideAudioUpload{
		OrderID:         order.ID,
		CourierID:       courierUserID,
		Ciphertext:      ciphertext,
		Nonce:           nonce,
		KeyVersion:      domain.RideAudioKeyVersion,
		SHA256:          domain.HashRideAudioSHA256(req.Audio),
		SizeBytes:       int64(len(req.Audio)),
		DurationSeconds: req.DurationSeconds,
		ContentType:     strings.TrimSpace(req.ContentType),
		RecordedAt:      req.RecordedAt,
	}
	if err := domain.ValidateRideAudioUpload(upload); err != nil {
		return err
	}
	return s.rideAudioRepo.StoreRideAudioUpload(ctx, upload)
}

// GetRideAudioStatus melaporkan status ke pihak yang terlibat. Tetap menjawab
// saat flag OFF supaya klien tahu fitur mati alih-alih menebak dari error.
func (s *orderServiceImpl) GetRideAudioStatus(ctx context.Context, userID, orderID string) (domain.RideAudioStatusView, error) {
	if err := s.rideAudioWired(); err != nil {
		return domain.RideAudioStatusView{}, err
	}
	order, err := s.rideAudioOrder(ctx, orderID)
	if err != nil {
		return domain.RideAudioStatusView{}, err
	}
	if order.CustomerID != userID && (order.CourierID == nil || *order.CourierID != userID) {
		return domain.RideAudioStatusView{}, domain.ErrForbidden
	}
	policy, err := s.rideAudioPolicy(ctx)
	if err != nil {
		return domain.RideAudioStatusView{}, err
	}
	view := domain.RideAudioStatusView{
		Enabled:             policy.Enabled,
		DualConsentRequired: policy.DualConsentRequired,
		RetentionDays:       policy.RetentionDays,
	}
	consents, err := s.rideAudioRepo.ListRideAudioConsents(ctx, order.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.RideAudioStatusView{}, err
	}
	view.CustomerConsented, view.CourierConsented = domain.RideAudioConsentComplete(consents, "")
	meta, err := s.rideAudioRepo.GetRideAudioRecording(ctx, order.ID)
	switch {
	case err == nil:
		view.Recording = &meta
	case !errors.Is(err, domain.ErrNotFound):
		return domain.RideAudioStatusView{}, err
	}
	return view, nil
}

// AttachRideAudioIncident menautkan rekaman ke laporan insiden. Sengaja tidak
// digerbangi flag: kill switch mematikan perekaman baru, bukan akses ke bukti
// yang sudah ada saat sedang ditangani.
func (s *orderServiceImpl) AttachRideAudioIncident(ctx context.Context, actorID, orderID, incidentID string) error {
	if err := s.rideAudioWired(); err != nil {
		return err
	}
	if strings.TrimSpace(incidentID) == "" {
		return fmt.Errorf("%w: insiden wajib diisi", domain.ErrRideAudioInvalidInput)
	}
	order, err := s.rideAudioOrder(ctx, orderID)
	if err != nil {
		return err
	}
	return s.rideAudioRepo.AttachRideAudioIncident(ctx, order.ID, incidentID)
}

// PlayRideAudio membuka rekaman hanya untuk peninjauan insiden, lalu mencatat
// aksesnya. Audit ditulis sebelum audio dikembalikan: audio tanpa jejak akses
// tidak boleh keluar dari sistem.
func (s *orderServiceImpl) PlayRideAudio(ctx context.Context, requesterID, orderID string, purpose domain.RideAudioPurpose) (domain.RideAudioPlaybackResult, error) {
	if err := s.rideAudioWired(); err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	if err := domain.EnsureRideAudioPurposeAllowed(purpose); err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	key, err := s.rideAudioKey()
	if err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	meta, err := s.rideAudioRepo.GetRideAudioRecording(ctx, orderID)
	if err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	if err := domain.AuthorizeRideAudioPlayback(domain.RideAudioAccessInput{
		RequesterID: requesterID,
		Purpose:     purpose,
		Recording:   meta,
	}); err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	playback, err := s.rideAudioRepo.LoadRideAudioCiphertext(ctx, orderID)
	if err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	plain, err := domain.OpenRideAudio(playback.Ciphertext, playback.Nonce, key)
	if err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	if meta.SHA256 != nil && *meta.SHA256 != domain.HashRideAudioSHA256(plain) {
		return domain.RideAudioPlaybackResult{}, fmt.Errorf("%w: sidik jari rekaman tidak cocok", domain.ErrRideAudioNotPlayable)
	}
	payload, _ := json.Marshal(map[string]string{
		"purpose":     string(purpose),
		"incident_id": derefString(meta.IncidentID),
	})
	if err := s.rideAudioRepo.WriteRideAudioAudit(ctx, requesterID, "RIDE_AUDIO_PLAYBACK", orderID, payload); err != nil {
		return domain.RideAudioPlaybackResult{}, err
	}
	contentType := meta.ContentType
	if contentType == "" {
		contentType = "audio/mp4"
	}
	return domain.RideAudioPlaybackResult{Audio: plain, ContentType: contentType}, nil
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
