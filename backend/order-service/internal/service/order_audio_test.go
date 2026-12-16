package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

const (
	rideAudioServiceOrderID  = "b67c69b8-0000-4000-8000-0000000000b1"
	rideAudioServiceCustomer = "f567a612-8272-4c04-b42b-8f1f80817018"
	rideAudioServiceCourier  = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
	rideAudioServiceIncident = "5c7f2f0e-0000-4000-8000-0000000000c1"
)

// --- doubles ---

type rideAudioOrderRepoStub struct {
	domain.OrderRepository
	order *domain.Order
	err   error
}

func (s *rideAudioOrderRepoStub) GetByID(context.Context, string) (*domain.Order, error) {
	return s.order, s.err
}

type rideAudioConfigRepoStub struct {
	domain.ConfigRepository
	values    map[string]json.RawMessage
	retention int
	err       error
}

func (s *rideAudioConfigRepoStub) GetConfig(_ context.Context, key string) (*domain.SystemConfig, error) {
	if s.err != nil {
		return nil, s.err
	}
	value, ok := s.values[key]
	if !ok {
		return nil, nil
	}
	return &domain.SystemConfig{Key: key, Value: value}, nil
}

func (s *rideAudioConfigRepoStub) GetIntConfig(_ context.Context, _ string, fallback int) int {
	if s.retention != 0 {
		return s.retention
	}
	return fallback
}

type rideAudioRepoStub struct {
	consents  []domain.RideAudioConsent
	meta      *domain.RideAudioRecordingMeta
	playback  domain.RideAudioPlayback
	upload    *domain.RideAudioUpload
	opened    int
	audits    int
	attached  string
	storeErr  error
	attachErr error
	metaErr   error
	loadErr   error
}

func (s *rideAudioRepoStub) OpenRideAudioSession(context.Context, string, string, time.Time) error {
	s.opened++
	return nil
}

func (s *rideAudioRepoStub) SaveRideAudioConsent(_ context.Context, consent domain.RideAudioConsent) error {
	s.consents = append(s.consents, consent)
	return nil
}

func (s *rideAudioRepoStub) ListRideAudioConsents(context.Context, string) ([]domain.RideAudioConsent, error) {
	return s.consents, nil
}

func (s *rideAudioRepoStub) StoreRideAudioUpload(_ context.Context, upload domain.RideAudioUpload) error {
	if s.storeErr != nil {
		return s.storeErr
	}
	copied := upload
	s.upload = &copied
	return nil
}

func (s *rideAudioRepoStub) GetRideAudioRecording(context.Context, string) (domain.RideAudioRecordingMeta, error) {
	if s.metaErr != nil {
		return domain.RideAudioRecordingMeta{}, s.metaErr
	}
	if s.meta == nil {
		return domain.RideAudioRecordingMeta{}, domain.ErrNotFound
	}
	return *s.meta, nil
}

func (s *rideAudioRepoStub) LoadRideAudioCiphertext(context.Context, string) (domain.RideAudioPlayback, error) {
	if s.loadErr != nil {
		return domain.RideAudioPlayback{}, s.loadErr
	}
	return s.playback, nil
}

func (s *rideAudioRepoStub) AttachRideAudioIncident(_ context.Context, _, incidentID string) error {
	if s.attachErr != nil {
		return s.attachErr
	}
	s.attached = incidentID
	return nil
}

func (s *rideAudioRepoStub) PurgeExpiredRideAudio(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}

func (s *rideAudioRepoStub) WriteRideAudioAudit(context.Context, string, string, string, []byte) error {
	s.audits++
	return nil
}

// --- helpers ---

func rideAudioEnabledConfig(dualConsent bool) *rideAudioConfigRepoStub {
	dual := "false"
	if dualConsent {
		dual = "true"
	}
	return &rideAudioConfigRepoStub{values: map[string]json.RawMessage{
		domain.RideAudioConfigEnabled:             json.RawMessage("true"),
		domain.RideAudioConfigDualConsentRequired: json.RawMessage(dual),
	}}
}

func rideAudioServiceOrder(status domain.OrderStatus) *domain.Order {
	courier := rideAudioServiceCourier
	return &domain.Order{
		ID:         rideAudioServiceOrderID,
		Model:      "can_ride",
		Status:     status,
		CustomerID: rideAudioServiceCustomer,
		CourierID:  &courier,
	}
}

func newRideAudioTestService(orderRepo domain.OrderRepository, configRepo domain.ConfigRepository, repo domain.RideAudioRepository) *orderServiceImpl {
	return &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{
		orderRepo:     orderRepo,
		configRepo:    configRepo,
		rideAudioRepo: repo,
	}}
}

func rideAudioStrPtr(v string) *string { return &v }

// --- tests ---

func TestSubmitRideAudioConsentRejectsPartyClaimedForOtherUser(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)

	err := svc.SubmitRideAudioConsent(context.Background(), rideAudioServiceCustomer, rideAudioServiceOrderID,
		domain.RideAudioConsentRequest{Party: domain.RideAudioPartyCourier, PolicyVersion: "v1"})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("err = %v, mau ErrForbidden", err)
	}
	if len(repo.consents) != 0 {
		t.Fatalf("consent tersimpan %d, mau 0", len(repo.consents))
	}
}

func TestSubmitRideAudioConsentDisabledByDefault(t *testing.T) {
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		&rideAudioConfigRepoStub{},
		repo,
	)
	err := svc.SubmitRideAudioConsent(context.Background(), rideAudioServiceCustomer, rideAudioServiceOrderID,
		domain.RideAudioConsentRequest{Party: domain.RideAudioPartyCustomer, PolicyVersion: "v1"})
	if !errors.Is(err, domain.ErrRideAudioDisabled) {
		t.Fatalf("err = %v, mau ErrRideAudioDisabled", err)
	}
}

func TestStartRideAudioRecordingRequiresBothConsents(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{consents: []domain.RideAudioConsent{
		{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCustomer, UserID: rideAudioServiceCustomer, PolicyVersion: "v1"},
	}}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	if _, err := svc.StartRideAudioRecording(context.Background(), rideAudioServiceCourier, rideAudioServiceOrderID); !errors.Is(err, domain.ErrRideAudioConsentMissing) {
		t.Fatalf("err = %v, mau ErrRideAudioConsentMissing", err)
	}
	if repo.opened != 0 {
		t.Fatalf("sesi dibuka %d, mau 0", repo.opened)
	}
}

func TestStartRideAudioRecordingRejectsDifferentPolicyVersions(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{consents: []domain.RideAudioConsent{
		{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCustomer, UserID: rideAudioServiceCustomer, PolicyVersion: "v1"},
		{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCourier, UserID: rideAudioServiceCourier, PolicyVersion: "v2"},
	}}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	if _, err := svc.StartRideAudioRecording(context.Background(), rideAudioServiceCourier, rideAudioServiceOrderID); !errors.Is(err, domain.ErrRideAudioConsentMissing) {
		t.Fatalf("err = %v, mau ErrRideAudioConsentMissing", err)
	}
}

func TestStartRideAudioRecordingRejectsDuplicateSession(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{
		consents: []domain.RideAudioConsent{
			{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCustomer, UserID: rideAudioServiceCustomer, PolicyVersion: "v1"},
			{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCourier, UserID: rideAudioServiceCourier, PolicyVersion: "v1"},
		},
		meta: &domain.RideAudioRecordingMeta{OrderID: rideAudioServiceOrderID, Status: domain.RideAudioStatusRecording},
	}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	if _, err := svc.StartRideAudioRecording(context.Background(), rideAudioServiceCourier, rideAudioServiceOrderID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err = %v, mau ErrConflict", err)
	}
	if repo.opened != 0 {
		t.Fatalf("sesi dibuka %d, mau 0", repo.opened)
	}
}

func TestStartRideAudioRecordingFailsClosedWithoutKey(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, "")
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	if _, err := svc.StartRideAudioRecording(context.Background(), rideAudioServiceCourier, rideAudioServiceOrderID); !errors.Is(err, domain.ErrRideAudioKeyInvalid) {
		t.Fatalf("err = %v, mau ErrRideAudioKeyInvalid", err)
	}
	if repo.opened != 0 {
		t.Fatalf("sesi dibuka %d, mau 0", repo.opened)
	}
}

func TestStartRideAudioRecordingOpensSession(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{consents: []domain.RideAudioConsent{
		{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCustomer, UserID: rideAudioServiceCustomer, PolicyVersion: "v1"},
		{OrderID: rideAudioServiceOrderID, Party: domain.RideAudioPartyCourier, UserID: rideAudioServiceCourier, PolicyVersion: "v1"},
	}}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	session, err := svc.StartRideAudioRecording(context.Background(), rideAudioServiceCourier, rideAudioServiceOrderID)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if session.Status != domain.RideAudioStatusRecording || repo.opened != 1 {
		t.Fatalf("session = %+v, dibuka %d", session, repo.opened)
	}
	days := time.Until(session.RetentionUntil).Hours() / 24
	if days < 4.9 || days > 5.1 {
		t.Fatalf("retensi %.2f hari, mau 5", days)
	}
}

func TestUploadRideAudioRecordingStoresCiphertextAndFingerprint(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	plain := []byte("audio percakapan")
	err := svc.UploadRideAudioRecording(context.Background(), rideAudioServiceCourier, rideAudioServiceOrderID, domain.RideAudioUploadRequest{
		Audio:           plain,
		DurationSeconds: 30,
		ContentType:     "audio/mp4",
		RecordedAt:      time.Now(),
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if repo.upload == nil {
		t.Fatal("upload tidak tersimpan")
	}
	if string(repo.upload.Ciphertext) == string(plain) {
		t.Fatal("ciphertext sama dengan plaintext")
	}
	if repo.upload.SHA256 != domain.HashRideAudioSHA256(plain) {
		t.Fatalf("sha = %q", repo.upload.SHA256)
	}
	if repo.upload.SizeBytes != int64(len(plain)) {
		t.Fatalf("ukuran = %d", repo.upload.SizeBytes)
	}
}

func TestUploadRideAudioRecordingRejectsNonAssignedCourier(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		rideAudioEnabledConfig(true),
		repo,
	)
	err := svc.UploadRideAudioRecording(context.Background(), "orang-lain", rideAudioServiceOrderID, domain.RideAudioUploadRequest{
		Audio: []byte("x"), DurationSeconds: 1, ContentType: "audio/mp4", RecordedAt: time.Now(),
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("err = %v, mau ErrForbidden", err)
	}
	if repo.upload != nil {
		t.Fatal("upload dari kurir lain tersimpan")
	}
}

func TestGetRideAudioStatusAnswersWhileFlagOff(t *testing.T) {
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		&rideAudioConfigRepoStub{},
		repo,
	)
	view, err := svc.GetRideAudioStatus(context.Background(), rideAudioServiceCustomer, rideAudioServiceOrderID)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if view.Enabled {
		t.Fatal("status melaporkan fitur aktif saat flag OFF")
	}
}

func TestGetRideAudioStatusRejectsOutsider(t *testing.T) {
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusOnTrip)},
		&rideAudioConfigRepoStub{},
		&rideAudioRepoStub{},
	)
	if _, err := svc.GetRideAudioStatus(context.Background(), "orang-lain", rideAudioServiceOrderID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("err = %v, mau ErrForbidden", err)
	}
}

func TestAttachRideAudioIncidentNotGatedByFlag(t *testing.T) {
	repo := &rideAudioRepoStub{}
	svc := newRideAudioTestService(
		&rideAudioOrderRepoStub{order: rideAudioServiceOrder(domain.StatusCompleted)},
		&rideAudioConfigRepoStub{},
		repo,
	)
	if err := svc.AttachRideAudioIncident(context.Background(), "admin-1", rideAudioServiceOrderID, rideAudioServiceIncident); err != nil {
		t.Fatalf("attach: %v", err)
	}
	if repo.attached != rideAudioServiceIncident {
		t.Fatalf("tertaut = %q", repo.attached)
	}
	if err := svc.AttachRideAudioIncident(context.Background(), "admin-1", rideAudioServiceOrderID, "  "); !errors.Is(err, domain.ErrRideAudioInvalidInput) {
		t.Fatalf("insiden kosong: err = %v", err)
	}
}

func TestPlayRideAudioReturnsPlaintextAndWritesAudit(t *testing.T) {
	keyHex := strings.Repeat("ab", 32)
	t.Setenv(domain.RideAudioKeyEnv, keyHex)
	key, err := domain.LoadRideAudioKey(keyHex)
	if err != nil {
		t.Fatalf("kunci: %v", err)
	}
	plain := []byte("bukti insiden")
	ciphertext, nonce, err := domain.SealRideAudio(plain, key)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	hash := domain.HashRideAudioSHA256(plain)
	repo := &rideAudioRepoStub{
		meta: &domain.RideAudioRecordingMeta{
			OrderID:       rideAudioServiceOrderID,
			Status:        domain.RideAudioStatusUploaded,
			IncidentID:    rideAudioStrPtr(rideAudioServiceIncident),
			HasCiphertext: true,
			SHA256:        &hash,
			ContentType:   "audio/mp4",
		},
		playback: domain.RideAudioPlayback{Meta: domain.RideAudioRecordingMeta{}, Ciphertext: ciphertext, Nonce: nonce, KeyVersion: 1},
	}
	svc := newRideAudioTestService(&rideAudioOrderRepoStub{}, &rideAudioConfigRepoStub{}, repo)

	result, err := svc.PlayRideAudio(context.Background(), "admin-1", rideAudioServiceOrderID, domain.RideAudioPurposeIncidentReview)
	if err != nil {
		t.Fatalf("playback: %v", err)
	}
	if string(result.Audio) != string(plain) {
		t.Fatalf("audio = %q", result.Audio)
	}
	if repo.audits != 1 {
		t.Fatalf("audit ditulis %d, mau 1", repo.audits)
	}
}

func TestPlayRideAudioRejectsAdvertisingBeforeReadingCiphertext(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{meta: &domain.RideAudioRecordingMeta{
		OrderID: rideAudioServiceOrderID, Status: domain.RideAudioStatusUploaded,
		IncidentID: rideAudioStrPtr(rideAudioServiceIncident), HasCiphertext: true,
	}}
	svc := newRideAudioTestService(&rideAudioOrderRepoStub{}, &rideAudioConfigRepoStub{}, repo)

	if _, err := svc.PlayRideAudio(context.Background(), "admin-1", rideAudioServiceOrderID, domain.RideAudioPurposeAdvertising); !errors.Is(err, domain.ErrRideAudioPurposeForbidden) {
		t.Fatalf("err = %v, mau ErrRideAudioPurposeForbidden", err)
	}
	if repo.audits != 0 {
		t.Fatalf("audit ditulis %d untuk permintaan iklan", repo.audits)
	}
}

func TestPlayRideAudioRejectsRecordingWithoutIncident(t *testing.T) {
	t.Setenv(domain.RideAudioKeyEnv, strings.Repeat("ab", 32))
	repo := &rideAudioRepoStub{meta: &domain.RideAudioRecordingMeta{
		OrderID: rideAudioServiceOrderID, Status: domain.RideAudioStatusUploaded, HasCiphertext: true,
	}}
	svc := newRideAudioTestService(&rideAudioOrderRepoStub{}, &rideAudioConfigRepoStub{}, repo)

	if _, err := svc.PlayRideAudio(context.Background(), "admin-1", rideAudioServiceOrderID, domain.RideAudioPurposeIncidentReview); !errors.Is(err, domain.ErrRideAudioNotPlayable) {
		t.Fatalf("err = %v, mau ErrRideAudioNotPlayable", err)
	}
	if repo.audits != 0 {
		t.Fatalf("audit ditulis %d padahal akses ditolak", repo.audits)
	}
}
