package domain

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	rideAudioTestOrderID  = "b67c69b8-0000-4000-8000-0000000000a1"
	rideAudioTestCourier  = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
	rideAudioTestCustomer = "f567a612-8272-4c04-b42b-8f1f80817018"
)

func rideAudioTestKey() []byte {
	return []byte("0123456789abcdef0123456789abcdef")
}

func TestRideAudioSealOpenRoundTrip(t *testing.T) {
	key := rideAudioTestKey()
	ciphertext, nonce, err := SealRideAudio([]byte("percakapan di dalam mobil"), key)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if len(nonce) != 12 {
		t.Fatalf("panjang nonce = %d, mau 12", len(nonce))
	}
	if string(ciphertext) == "percakapan di dalam mobil" {
		t.Fatal("ciphertext sama dengan plaintext")
	}
	plain, err := OpenRideAudio(ciphertext, nonce, key)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if string(plain) != "percakapan di dalam mobil" {
		t.Fatalf("plaintext = %q", plain)
	}
}

func TestRideAudioOpenRejectsWrongInput(t *testing.T) {
	key := rideAudioTestKey()
	ciphertext, nonce, err := SealRideAudio([]byte("isi"), key)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}

	t.Run("kunci beda", func(t *testing.T) {
		other := []byte("ffffffffffffffffffffffffffffffff")
		if _, err := OpenRideAudio(ciphertext, nonce, other); !errors.Is(err, ErrRideAudioKeyInvalid) {
			t.Fatalf("err = %v, mau ErrRideAudioKeyInvalid", err)
		}
	})
	t.Run("nonce salah panjang", func(t *testing.T) {
		if _, err := OpenRideAudio(ciphertext, nonce[:5], key); !errors.Is(err, ErrRideAudioInvalidInput) {
			t.Fatalf("err = %v, mau ErrRideAudioInvalidInput", err)
		}
	})
	t.Run("ciphertext kosong", func(t *testing.T) {
		if _, err := OpenRideAudio(nil, nonce, key); !errors.Is(err, ErrRideAudioNotPlayable) {
			t.Fatalf("err = %v, mau ErrRideAudioNotPlayable", err)
		}
	})
	t.Run("plaintext kosong saat seal", func(t *testing.T) {
		if _, _, err := SealRideAudio(nil, key); !errors.Is(err, ErrRideAudioInvalidInput) {
			t.Fatalf("err = %v, mau ErrRideAudioInvalidInput", err)
		}
	})
}

func TestLoadRideAudioKey(t *testing.T) {
	valid := strings.Repeat("ab", 32)
	key, err := LoadRideAudioKey(valid)
	if err != nil {
		t.Fatalf("kunci valid ditolak: %v", err)
	}
	if len(key) != 32 {
		t.Fatalf("panjang kunci = %d, mau 32", len(key))
	}
	for name, raw := range map[string]string{
		"kosong":         "",
		"bukan hex":      strings.Repeat("zz", 32),
		"terlalu pendek": strings.Repeat("ab", 16),
	} {
		if _, err := LoadRideAudioKey(raw); !errors.Is(err, ErrRideAudioKeyInvalid) {
			t.Fatalf("%s: err = %v, mau ErrRideAudioKeyInvalid", name, err)
		}
	}
}

func TestClampRideAudioRetentionDays(t *testing.T) {
	cases := map[int]int{0: 5, -3: 5, 1: 1, 5: 5, 30: 30, 31: 30, 90: 30}
	for in, want := range cases {
		if got := ClampRideAudioRetentionDays(in); got != want {
			t.Fatalf("clamp(%d) = %d, mau %d", in, got, want)
		}
	}
	if got := NormalizeRideAudioPolicy(true, 0, false); got.RetentionDays != 5 || got.DualConsentRequired {
		t.Fatalf("normalize = %+v", got)
	}
}

func TestRideAudioPurposeGuardRejectsAdvertisingAndTraining(t *testing.T) {
	for _, ok := range []RideAudioPurpose{RideAudioPurposeIncidentReview, RideAudioPurposeSafetyAudit} {
		if err := EnsureRideAudioPurposeAllowed(ok); err != nil {
			t.Fatalf("alasan %q seharusnya boleh: %v", ok, err)
		}
	}
	for _, bad := range []RideAudioPurpose{RideAudioPurposeAdvertising, RideAudioPurposeModelTraining, "riset", ""} {
		if err := EnsureRideAudioPurposeAllowed(bad); !errors.Is(err, ErrRideAudioPurposeForbidden) {
			t.Fatalf("alasan %q: err = %v, mau ErrRideAudioPurposeForbidden", bad, err)
		}
	}
}

func rideAudioPlayableMeta() RideAudioRecordingMeta {
	incident := "inc-1"
	now := time.Now()
	return RideAudioRecordingMeta{
		ID:             "rec-1",
		OrderID:        rideAudioTestOrderID,
		CourierID:      rideAudioTestCourier,
		Status:         RideAudioStatusUploaded,
		IncidentID:     &incident,
		RetentionUntil: now.Add(24 * time.Hour),
		PurgedAt:       nil,
		HasCiphertext:  true,
	}
}

func TestAuthorizeRideAudioPlayback(t *testing.T) {
	t.Run("lolos setelah tertaut insiden", func(t *testing.T) {
		in := RideAudioAccessInput{RequesterID: "admin-1", Purpose: RideAudioPurposeIncidentReview, Recording: rideAudioPlayableMeta()}
		if err := AuthorizeRideAudioPlayback(in); err != nil {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("alasan iklan ditolak sebelum membaca status", func(t *testing.T) {
		meta := rideAudioPlayableMeta()
		meta.IncidentID = nil
		in := RideAudioAccessInput{RequesterID: "admin-1", Purpose: RideAudioPurposeAdvertising, Recording: meta}
		if err := AuthorizeRideAudioPlayback(in); !errors.Is(err, ErrRideAudioPurposeForbidden) {
			t.Fatalf("err = %v, mau ErrRideAudioPurposeForbidden", err)
		}
	})
	t.Run("belum tertaut insiden", func(t *testing.T) {
		meta := rideAudioPlayableMeta()
		meta.IncidentID = nil
		in := RideAudioAccessInput{RequesterID: "admin-1", Purpose: RideAudioPurposeIncidentReview, Recording: meta}
		if err := AuthorizeRideAudioPlayback(in); !errors.Is(err, ErrRideAudioNotPlayable) {
			t.Fatalf("err = %v, mau ErrRideAudioNotPlayable", err)
		}
	})
	t.Run("permintaan tanpa identitas", func(t *testing.T) {
		in := RideAudioAccessInput{Purpose: RideAudioPurposeIncidentReview, Recording: rideAudioPlayableMeta()}
		if err := AuthorizeRideAudioPlayback(in); !errors.Is(err, ErrForbidden) {
			t.Fatalf("err = %v, mau ErrForbidden", err)
		}
	})
	for name, mutate := range map[string]func(*RideAudioRecordingMeta){
		"masih merekam":         func(m *RideAudioRecordingMeta) { m.Status = RideAudioStatusRecording },
		"sudah dihapus":         func(m *RideAudioRecordingMeta) { now := time.Now(); m.PurgedAt = &now },
		"isi rekaman tidak ada": func(m *RideAudioRecordingMeta) { m.HasCiphertext = false },
	} {
		meta := rideAudioPlayableMeta()
		mutate(&meta)
		in := RideAudioAccessInput{RequesterID: "admin-1", Purpose: RideAudioPurposeIncidentReview, Recording: meta}
		if err := AuthorizeRideAudioPlayback(in); !errors.Is(err, ErrRideAudioNotPlayable) {
			t.Fatalf("%s: err = %v, mau ErrRideAudioNotPlayable", name, err)
		}
	}
}

func TestRideAudioConsentCompleteFiltersPolicyVersion(t *testing.T) {
	consents := []RideAudioConsent{
		{OrderID: rideAudioTestOrderID, Party: RideAudioPartyCustomer, UserID: rideAudioTestCustomer, PolicyVersion: "v1"},
		{OrderID: rideAudioTestOrderID, Party: RideAudioPartyCourier, UserID: rideAudioTestCourier, PolicyVersion: "v2"},
	}
	if customer, courier := RideAudioConsentComplete(consents, "v1"); !customer || courier {
		t.Fatalf("filter v1 = customer %v courier %v", customer, courier)
	}
	if customer, courier := RideAudioConsentComplete(consents, ""); !customer || !courier {
		t.Fatalf("tanpa filter = customer %v courier %v", customer, courier)
	}
	if customer, courier := RideAudioConsentComplete(nil, "v1"); customer || courier {
		t.Fatal("consent kosong dianggap lengkap")
	}
}

func TestValidateRideAudioConsent(t *testing.T) {
	valid := RideAudioConsent{OrderID: rideAudioTestOrderID, Party: RideAudioPartyCustomer, UserID: rideAudioTestCustomer, PolicyVersion: "2026-12-01"}
	if err := ValidateRideAudioConsent(valid); err != nil {
		t.Fatalf("consent valid ditolak: %v", err)
	}
	cases := map[string]RideAudioConsent{
		"order kosong":      {Party: RideAudioPartyCustomer, UserID: rideAudioTestCustomer, PolicyVersion: "v1"},
		"pengguna kosong":   {OrderID: rideAudioTestOrderID, Party: RideAudioPartyCustomer, PolicyVersion: "v1"},
		"pihak tak dikenal": {OrderID: rideAudioTestOrderID, Party: "driver", UserID: rideAudioTestCustomer, PolicyVersion: "v1"},
		"versi kosong":      {OrderID: rideAudioTestOrderID, Party: RideAudioPartyCustomer, UserID: rideAudioTestCustomer},
		"versi kepanjangan": {OrderID: rideAudioTestOrderID, Party: RideAudioPartyCustomer, UserID: rideAudioTestCustomer, PolicyVersion: strings.Repeat("v", MaxRideAudioPolicyVersionLen+1)},
	}
	for name, in := range cases {
		if err := ValidateRideAudioConsent(in); !errors.Is(err, ErrRideAudioInvalidInput) {
			t.Fatalf("%s: err = %v, mau ErrRideAudioInvalidInput", name, err)
		}
	}
}

func TestValidateRideAudioStart(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	session, err := ValidateRideAudioStart(RideAudioStartInput{
		OrderID: rideAudioTestOrderID, CourierID: rideAudioTestCourier,
		Stage: StatusOnTrip, RetentionDays: 0, Now: now,
	})
	if err != nil {
		t.Fatalf("start valid ditolak: %v", err)
	}
	if session.Status != RideAudioStatusRecording {
		t.Fatalf("status = %q", session.Status)
	}
	if !session.RetentionUntil.Equal(now.AddDate(0, 0, 5)) {
		t.Fatalf("retention = %s", session.RetentionUntil)
	}

	if _, err := ValidateRideAudioStart(RideAudioStartInput{OrderID: rideAudioTestOrderID, CourierID: rideAudioTestCourier, Stage: StatusOnTrip, Existing: RideAudioStatusRecording}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplikat: err = %v, mau ErrConflict", err)
	}
	for _, stage := range []OrderStatus{StatusPending, StatusSearching, StatusCompleted, StatusCancelled} {
		if _, err := ValidateRideAudioStart(RideAudioStartInput{OrderID: rideAudioTestOrderID, CourierID: rideAudioTestCourier, Stage: stage}); !errors.Is(err, ErrRideAudioInvalidInput) {
			t.Fatalf("stage %q: err = %v, mau ErrRideAudioInvalidInput", stage, err)
		}
	}
}

func TestValidateRideAudioUpload(t *testing.T) {
	base := RideAudioUpload{
		OrderID:         rideAudioTestOrderID,
		CourierID:       rideAudioTestCourier,
		Ciphertext:      []byte("cipher"),
		Nonce:           []byte("nonce-12byte"),
		KeyVersion:      1,
		SHA256:          strings.Repeat("ab", 32),
		SizeBytes:       6,
		DurationSeconds: 60,
		ContentType:     "audio/mp4",
		RecordedAt:      time.Now(),
	}
	if err := ValidateRideAudioUpload(base); err != nil {
		t.Fatalf("upload valid ditolak: %v", err)
	}
	cases := map[string]func(*RideAudioUpload){
		"order kosong":        func(u *RideAudioUpload) { u.OrderID = "" },
		"kurir kosong":        func(u *RideAudioUpload) { u.CourierID = "" },
		"ciphertext kosong":   func(u *RideAudioUpload) { u.Ciphertext = nil },
		"nonce kosong":        func(u *RideAudioUpload) { u.Nonce = nil },
		"key version nol":     func(u *RideAudioUpload) { u.KeyVersion = 0 },
		"sha bukan hex":       func(u *RideAudioUpload) { u.SHA256 = "tidak-hex" },
		"sha kepanjangan":     func(u *RideAudioUpload) { u.SHA256 = strings.Repeat("ab", 33) },
		"ukuran nol":          func(u *RideAudioUpload) { u.SizeBytes = 0 },
		"ukuran melebihi":     func(u *RideAudioUpload) { u.SizeBytes = MaxRideAudioSizeBytes + 1 },
		"durasi nol":          func(u *RideAudioUpload) { u.DurationSeconds = 0 },
		"durasi melebihi":     func(u *RideAudioUpload) { u.DurationSeconds = MaxRideAudioDurationSeconds + 1 },
		"recorded at kosong":  func(u *RideAudioUpload) { u.RecordedAt = time.Time{} },
		"content type kosong": func(u *RideAudioUpload) { u.ContentType = "" },
	}
	for name, mutate := range cases {
		in := base
		mutate(&in)
		if err := ValidateRideAudioUpload(in); !errors.Is(err, ErrRideAudioInvalidInput) {
			t.Fatalf("%s: err = %v, mau ErrRideAudioInvalidInput", name, err)
		}
	}
}

func TestHashRideAudioSHA256IsLowerHex64(t *testing.T) {
	hash := HashRideAudioSHA256([]byte("isi rekaman"))
	if len(hash) != 64 {
		t.Fatalf("panjang hash = %d", len(hash))
	}
	if !isLowerHex64(hash) {
		t.Fatalf("hash bukan hex huruf kecil: %q", hash)
	}
	if hash != HashRideAudioSHA256([]byte("isi rekaman")) {
		t.Fatal("hash tidak deterministik")
	}
}
