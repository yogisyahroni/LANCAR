package domain

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// F8: perekaman audio perjalanan.
//
// Fitur ini menyimpan suara dua orang yang tidak memberi izin pada platform
// untuk apa pun selain keselamatan. Karena itu aturannya ditulis di sini, di
// lapisan yang tidak tahu tabel dan tidak bisa diakali handler: rekaman hanya
// boleh diputar setelah ada laporan insiden, hanya untuk meninjau insiden, dan
// tidak boleh dipakai untuk iklan atau pelatihan model. Larangan terakhir
// ditegakkan sebagai fungsi yang menolak, bukan sebagai catatan di dokumen,
// karena satu-satunya cara agar larangan itu nyata adalah ada kode yang gagal
// saat seseorang mencoba melanggarnya.
//
// Fitur tetap di belakang flag OFF. Berkas ini tidak membaca flag; service yang
// memutuskan. Pemisahan itu disengaja supaya aturan retensi dan akses bisa
// diuji tanpa database, dan supaya menyalakan flag tidak mengubah arti aturan.

const (
	// RideAudioConfigEnabled adalah kill switch fitur. Default OFF di migrasi,
	// dan aktivasi produksi menunggu dasar legal (dicatat BLOCKED-on-legal).
	RideAudioConfigEnabled = "ride_audio_recording_enabled"
	// RideAudioConfigRetentionDays adalah retensi rekaman tanpa laporan insiden.
	RideAudioConfigRetentionDays = "ride_audio_retention_days"
	// RideAudioConfigDualConsentRequired mewajibkan kedua pihak setuju sebelum
	// rekaman dimulai.
	RideAudioConfigDualConsentRequired = "ride_audio_dual_consent_required"

	// RideAudioKeyEnv menyimpan kunci AES-256 (hex, 32 byte) untuk enkripsi
	// at-rest. Tanpa kunci yang sah dan flag ON, start rekaman ditolak: menulis
	// audio tanpa enkripsi lebih buruk daripada tidak merekam.
	RideAudioKeyEnv = "RIDE_AUDIO_ENC_KEY"

	// RideAudioKeyVersion menandai versi kunci yang dipakai ciphertext. Satu
	// versi sampai rotasi kunci benar-benar dibutuhkan; kolomnya sudah ada agar
	// rotasi tidak menuntut migrasi baru.
	RideAudioKeyVersion = 1

	DefaultRideAudioRetentionDays = 5
	MinRideAudioRetentionDays     = 1
	MaxRideAudioRetentionDays     = 30

	// MinRideAudioSizeBytes menolak unggahan kosong: baris UPLOADED tanpa isi
	// akan lolos CHECK tabel tetapi tidak bisa diputar, dan itu bug yang mahal
	// ditemukan saat insiden.
	MinRideAudioSizeBytes int64 = 1
	// MaxRideAudioSizeBytes membatasi satu rekaman. 64 MiB cukup untuk
	// perjalanan sangat panjang pada bitrate wajar dan mencegah satu permintaan
	// menghabiskan memori proses.
	MaxRideAudioSizeBytes int64 = 64 << 20
	// MaxRideAudioDurationSeconds membatasi durasi yang diklaim klien. Enam jam
	// jauh di atas perjalanan normal, jadi nilai di atasnya adalah kesalahan,
	// bukan perjalanan panjang.
	MaxRideAudioDurationSeconds = 6 * 60 * 60
	// MaxRideAudioPolicyVersionLen mengikuti VARCHAR(32) di tabel consent.
	MaxRideAudioPolicyVersionLen = 32
	// MaxRideAudioContentTypeLen mengikuti VARCHAR(64) di tabel rekaman.
	MaxRideAudioContentTypeLen = 64
)

var (
	// ErrRideAudioInvalidInput menandai masukan yang ditolak sebelum menyentuh
	// penyimpanan. Handler memetakannya ke 400.
	ErrRideAudioInvalidInput = errors.New("invalid ride audio input")
	// ErrRideAudioDisabled berarti flag fitur OFF. Klien tidak boleh menampilkan
	// tombol rekam saat menerima ini.
	ErrRideAudioDisabled = errors.New("ride audio recording disabled")
	// ErrRideAudioConsentMissing berarti salah satu pihak belum setuju (atau
	// kebijakan yang disetujui berbeda versi).
	ErrRideAudioConsentMissing = errors.New("ride audio consent missing")
	// ErrRideAudioNotPlayable berarti rekaman belum tertaut ke laporan insiden,
	// sudah dipurge, atau belum selesai diunggah.
	ErrRideAudioNotPlayable = errors.New("ride audio not playable")
	// ErrRideAudioPurposeForbidden menolak pemakaian di luar peninjauan insiden.
	ErrRideAudioPurposeForbidden = errors.New("ride audio purpose forbidden")
	// ErrRideAudioKeyInvalid berarti kunci enkripsi tidak ada atau bukan 32
	// byte hex.
	ErrRideAudioKeyInvalid = errors.New("ride audio encryption key invalid")
)

// RideAudioParty adalah pihak yang menyetujui perekaman.
type RideAudioParty string

const (
	RideAudioPartyCustomer RideAudioParty = "CUSTOMER"
	RideAudioPartyCourier  RideAudioParty = "COURIER"
)

// RideAudioStatus mengikuti CHECK di ride_audio_recordings.
type RideAudioStatus string

const (
	// RideAudioStatusRecording berarti sesi sudah dibuka tetapi isinya belum
	// diunggah. Baris ini tetap punya retention_until supaya sesi yang
	// ditinggal aplikasi mati tetap dibersihkan worker.
	RideAudioStatusRecording RideAudioStatus = "RECORDING"
	RideAudioStatusUploaded  RideAudioStatus = "UPLOADED"
	RideAudioStatusPurged    RideAudioStatus = "PURGED"
)

// RideAudioPurpose adalah alasan sebuah akses. Himpunannya tertutup dan hanya
// dua nilai pertama yang diizinkan. "advertising" dan "model_training" ada di
// sini justru supaya bisa ditolak dengan pesan yang jelas, bukan supaya bisa
// dipakai.
type RideAudioPurpose string

const (
	RideAudioPurposeIncidentReview RideAudioPurpose = "incident_review"
	RideAudioPurposeSafetyAudit    RideAudioPurpose = "safety_audit"
	RideAudioPurposeAdvertising    RideAudioPurpose = "advertising"
	RideAudioPurposeModelTraining  RideAudioPurpose = "model_training"
)

// EnsureRideAudioPurposeAllowed menolak setiap alasan selain peninjauan
// insiden. Dipanggil sebelum baris rekaman dibaca, sehingga larangan iklan dan
// pelatihan model tidak bergantung pada UI atau niat pemanggil.
func EnsureRideAudioPurposeAllowed(purpose RideAudioPurpose) error {
	switch purpose {
	case RideAudioPurposeIncidentReview, RideAudioPurposeSafetyAudit:
		return nil
	case RideAudioPurposeAdvertising, RideAudioPurposeModelTraining:
		return fmt.Errorf("%w: rekaman audio tidak boleh dipakai untuk %s", ErrRideAudioPurposeForbidden, purpose)
	default:
		return fmt.Errorf("%w: alasan akses %q tidak dikenal", ErrRideAudioPurposeForbidden, purpose)
	}
}

// ClampRideAudioRetentionDays memaksa retensi ke 1..30 dengan default 5.
//
// Nilai di luar rentang tidak ditolak dengan error: konfigurasi yang salah
// ketik oleh admin tidak boleh mematikan fitur keselamatan, tetapi juga tidak
// boleh memperpanjang penyimpanan suara orang di luar batas yang dijanjikan.
// Karena itu nilai dipotong, dan pemotongan itu terlihat di status.
func ClampRideAudioRetentionDays(days int) int {
	switch {
	case days < MinRideAudioRetentionDays:
		return DefaultRideAudioRetentionDays
	case days > MaxRideAudioRetentionDays:
		return MaxRideAudioRetentionDays
	default:
		return days
	}
}

// LoadRideAudioKey men-decode kunci hex 32 byte. Kunci 128-bit ditolak karena
// standar untuk data at-rest di repo ini adalah AES-256-GCM (lihat boarding
// PIN recovery).
func LoadRideAudioKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w: %s kosong", ErrRideAudioKeyInvalid, RideAudioKeyEnv)
	}
	key, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: bukan hex", ErrRideAudioKeyInvalid)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%w: butuh 32 byte, diterima %d", ErrRideAudioKeyInvalid, len(key))
	}
	return key, nil
}

// SealRideAudio mengenkripsi audio dengan AES-256-GCM dan mengembalikan
// ciphertext dan nonce terpisah, sesuai kolom yang disimpan.
//
// Nonce disimpan terpisah karena tanpa nonce ciphertext tidak bisa dibuka, dan
// menaruhnya di dalam ciphertext akan membuat kolom nonce selalu NULL, yang
// bertentangan dengan CHECK tabel.
func SealRideAudio(plain []byte, key []byte) (ciphertext []byte, nonce []byte, err error) {
	if len(plain) == 0 {
		return nil, nil, fmt.Errorf("%w: audio kosong", ErrRideAudioInvalidInput)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrRideAudioKeyInvalid, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrRideAudioKeyInvalid, err)
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, fmt.Errorf("ride audio nonce: %w", err)
	}
	ciphertext = gcm.Seal(nil, nonce, plain, nil)
	return ciphertext, nonce, nil
}

// OpenRideAudio membuka ciphertext hasil SealRideAudio. Gagal berarti kunci
// salah atau data rusak, dan keduanya tidak boleh menghasilkan audio parsial.
func OpenRideAudio(ciphertext, nonce, key []byte) ([]byte, error) {
	if len(ciphertext) == 0 || len(nonce) == 0 {
		return nil, ErrRideAudioNotPlayable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRideAudioKeyInvalid, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRideAudioKeyInvalid, err)
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("%w: nonce %d byte, butuh %d", ErrRideAudioInvalidInput, len(nonce), gcm.NonceSize())
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: ciphertext tidak bisa dibuka", ErrRideAudioKeyInvalid)
	}
	return plain, nil
}

// HashRideAudioSHA256 menghitung sidik jari isi audio. Nilai ini yang dibanding
// kan saat playback supaya ciphertext yang rusak tidak dikirim ke peninjau.
func HashRideAudioSHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func isLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// RideAudioConsent adalah satu persetujuan pihak pada satu perjalanan.
type RideAudioConsent struct {
	OrderID       string
	Party         RideAudioParty
	UserID        string
	PolicyVersion string
}

// ValidateRideAudioConsent memastikan persetujuan bisa disimpan apa adanya.
func ValidateRideAudioConsent(c RideAudioConsent) error {
	if c.OrderID == "" {
		return fmt.Errorf("%w: order wajib diisi", ErrRideAudioInvalidInput)
	}
	if c.UserID == "" {
		return fmt.Errorf("%w: pengguna wajib diketahui", ErrRideAudioInvalidInput)
	}
	switch c.Party {
	case RideAudioPartyCustomer, RideAudioPartyCourier:
	default:
		return fmt.Errorf("%w: pihak %q tidak dikenal", ErrRideAudioInvalidInput, c.Party)
	}
	version := strings.TrimSpace(c.PolicyVersion)
	if version == "" {
		return fmt.Errorf("%w: versi kebijakan wajib diisi", ErrRideAudioInvalidInput)
	}
	if len(version) > MaxRideAudioPolicyVersionLen {
		return fmt.Errorf("%w: versi kebijakan maksimal %d karakter", ErrRideAudioInvalidInput, MaxRideAudioPolicyVersionLen)
	}
	return nil
}

// RideAudioSession adalah sesi rekaman yang sudah ada atau baru dibuka.
type RideAudioSession struct {
	OrderID        string
	CourierID      string
	Status         RideAudioStatus
	RetentionUntil time.Time
}

// RideAudioStartInput adalah permintaan membuka sesi rekaman.
type RideAudioStartInput struct {
	OrderID string
	// CourierID adalah pemilik perangkat yang merekam, diambil dari sesi.
	CourierID string
	// Stage adalah status order saat ini. Rekaman hanya masuk akal setelah
	// perjalanan berjalan; sebelum itu tidak ada yang direkam.
	Stage OrderStatus
	// Existing adalah status sesi yang sudah ada untuk order ini, kosong bila
	// belum ada.
	Existing RideAudioStatus
	// RetentionDays sudah melewati ClampRideAudioRetentionDays.
	RetentionDays int
	// Now dipakai untuk menghitung retention_until sehingga tidak ada dua jam
	// berbeda dalam satu keputusan.
	Now time.Time
}

// ValidateRideAudioStart memutuskan apakah sesi rekaman boleh dibuka.
//
// Urutan sengaja: identitas, lalu pengulangan, lalu status perjalanan. Sesi
// ganda harus 409 dan bukan 400 karena itu permintaan yang sah untuk keadaan
// yang sudah berubah (retry setelah timeout).
func ValidateRideAudioStart(in RideAudioStartInput) (RideAudioSession, error) {
	if in.OrderID == "" {
		return RideAudioSession{}, fmt.Errorf("%w: order wajib diisi", ErrRideAudioInvalidInput)
	}
	if in.CourierID == "" {
		return RideAudioSession{}, fmt.Errorf("%w: kurir wajib diketahui", ErrRideAudioInvalidInput)
	}
	if in.Existing != "" {
		return RideAudioSession{}, fmt.Errorf("%w: order ini sudah punya sesi rekaman", ErrConflict)
	}
	if !rideAudioStageRecordable(in.Stage) {
		return RideAudioSession{}, fmt.Errorf("%w: rekaman hanya untuk perjalanan yang sedang berjalan", ErrRideAudioInvalidInput)
	}
	retentionDays := ClampRideAudioRetentionDays(in.RetentionDays)
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	return RideAudioSession{
		OrderID:        in.OrderID,
		CourierID:      in.CourierID,
		Status:         RideAudioStatusRecording,
		RetentionUntil: now.AddDate(0, 0, retentionDays),
	}, nil
}

// rideAudioStageRecordable membatasi rekaman ke tahap perjalanan. Sebelum
// penumpang naik tidak ada interaksi dua pihak yang perlu direkam, dan sesudah
// selesai rekaman hanya akan menangkap percakapan pribadi tanpa kaitan
// keselamatan.
func rideAudioStageRecordable(stage OrderStatus) bool {
	switch stage {
	case StatusAccepted, StatusDriverArrived, StatusOnTrip, StatusPickupArrived:
		return true
	default:
		return false
	}
}

// RideAudioUpload adalah isi rekaman yang siap disimpan terenkripsi.
//
// Ciphertext di sini sudah final; service yang mengenkripsi. Domain tetap
// memeriksa bentuknya karena baris UPLOADED tanpa nonce atau sha256 akan lolos
// dari handler tetapi gagal di CHECK tabel, dan kegagalan di lapisan penyimpanan
// lebih sulit dijelaskan ke klien.
type RideAudioUpload struct {
	OrderID         string
	CourierID       string
	Ciphertext      []byte
	Nonce           []byte
	KeyVersion      int
	SHA256          string
	SizeBytes       int64
	DurationSeconds int
	ContentType     string
	RecordedAt      time.Time
}

// ValidateRideAudioUpload memeriksa isi sebelum menyentuh database.
func ValidateRideAudioUpload(in RideAudioUpload) error {
	if in.OrderID == "" {
		return fmt.Errorf("%w: order wajib diisi", ErrRideAudioInvalidInput)
	}
	if in.CourierID == "" {
		return fmt.Errorf("%w: kurir wajib diketahui", ErrRideAudioInvalidInput)
	}
	if len(in.Ciphertext) == 0 || len(in.Nonce) == 0 {
		return fmt.Errorf("%w: audio belum terenkripsi", ErrRideAudioInvalidInput)
	}
	if in.KeyVersion < 1 {
		return fmt.Errorf("%w: versi kunci wajib positif", ErrRideAudioInvalidInput)
	}
	if !isLowerHex64(in.SHA256) {
		return fmt.Errorf("%w: sha256 harus 64 karakter hex huruf kecil", ErrRideAudioInvalidInput)
	}
	if in.SizeBytes < MinRideAudioSizeBytes || in.SizeBytes > MaxRideAudioSizeBytes {
		return fmt.Errorf("%w: ukuran audio %d di luar %d..%d byte", ErrRideAudioInvalidInput, in.SizeBytes, MinRideAudioSizeBytes, MaxRideAudioSizeBytes)
	}
	if in.DurationSeconds < 1 || in.DurationSeconds > MaxRideAudioDurationSeconds {
		return fmt.Errorf("%w: durasi audio %d di luar 1..%d detik", ErrRideAudioInvalidInput, in.DurationSeconds, MaxRideAudioDurationSeconds)
	}
	if in.RecordedAt.IsZero() {
		return fmt.Errorf("%w: waktu rekaman wajib diisi", ErrRideAudioInvalidInput)
	}
	contentType := strings.TrimSpace(in.ContentType)
	if contentType == "" {
		return fmt.Errorf("%w: content type wajib diisi", ErrRideAudioInvalidInput)
	}
	if len(contentType) > MaxRideAudioContentTypeLen {
		return fmt.Errorf("%w: content type maksimal %d karakter", ErrRideAudioInvalidInput, MaxRideAudioContentTypeLen)
	}
	return nil
}

// RideAudioRecordingMeta adalah metadata rekaman tanpa isinya. Ini yang boleh
// dikembalikan ke klien untuk indikator dan status.
type RideAudioRecordingMeta struct {
	ID              string          `json:"id"`
	OrderID         string          `json:"order_id"`
	CourierID       string          `json:"courier_id"`
	Status          RideAudioStatus `json:"status"`
	IncidentID      *string         `json:"incident_id,omitempty"`
	RetentionUntil  time.Time       `json:"retention_until"`
	PurgedAt        *time.Time      `json:"purged_at,omitempty"`
	SHA256          *string         `json:"sha256,omitempty"`
	SizeBytes       *int64          `json:"size_bytes,omitempty"`
	DurationSeconds *int            `json:"duration_seconds,omitempty"`
	ContentType     string          `json:"content_type"`
	RecordedAt      *time.Time      `json:"recorded_at,omitempty"`
	HasCiphertext   bool            `json:"has_ciphertext"`
}

// RideAudioPlayback adalah rekaman terenkripsi beserta metadata. Isinya hanya
// dibuka di service setelah keputusan akses lolos.
type RideAudioPlayback struct {
	Meta       RideAudioRecordingMeta
	Ciphertext []byte
	Nonce      []byte
	KeyVersion int
}

// RideAudioAccessInput adalah permintaan memutar rekaman.
type RideAudioAccessInput struct {
	RequesterID string
	Purpose     RideAudioPurpose
	Recording   RideAudioRecordingMeta
}

// AuthorizeRideAudioPlayback memutuskan apakah satu rekaman boleh diputar.
//
// Urutan: alasan akses dulu, baru keberadaan laporan insiden, baru status isi.
// Alasan diperiksa lebih dulu supaya permintaan untuk iklan atau pelatihan model
// tidak pernah sampai membaca baris, berapa pun status rekamannya.
func AuthorizeRideAudioPlayback(in RideAudioAccessInput) error {
	if err := EnsureRideAudioPurposeAllowed(in.Purpose); err != nil {
		return err
	}
	if in.RequesterID == "" {
		return ErrForbidden
	}
	// Akses hanya setelah laporan insiden. Rekaman yang belum tertaut tidak
	// bisa diputar oleh siapa pun, termasuk admin, karena belum ada alasan
	// untuk mendengarnya.
	if in.Recording.IncidentID == nil || *in.Recording.IncidentID == "" {
		return fmt.Errorf("%w: rekaman belum tertaut ke laporan insiden", ErrRideAudioNotPlayable)
	}
	if in.Recording.Status != RideAudioStatusUploaded {
		return fmt.Errorf("%w: rekaman belum selesai diunggah", ErrRideAudioNotPlayable)
	}
	if in.Recording.PurgedAt != nil {
		return fmt.Errorf("%w: rekaman sudah dihapus", ErrRideAudioNotPlayable)
	}
	if !in.Recording.HasCiphertext {
		return fmt.Errorf("%w: isi rekaman tidak ada", ErrRideAudioNotPlayable)
	}
	// Rekaman yang sudah tertaut insiden sengaja tidak ikut tenggat retensi:
	// tenggat itu ada supaya rekaman tanpa laporan cepat hilang, bukan supaya
	// bukti yang sedang ditinjau lenyap di tengah pemeriksaan.
	return nil
}

// RideAudioPolicy adalah konfigurasi efektif setelah dibaca dari system_configs.
// Nilai mentah tidak pernah dipakai langsung supaya clamp dan default hanya ada
// di satu tempat.
type RideAudioPolicy struct {
	Enabled             bool
	RetentionDays       int
	DualConsentRequired bool
}

// NormalizeRideAudioPolicy menerapkan default dan batas ke konfigurasi mentah.
func NormalizeRideAudioPolicy(enabled bool, retentionDays int, dualConsent bool) RideAudioPolicy {
	return RideAudioPolicy{
		Enabled:             enabled,
		RetentionDays:       ClampRideAudioRetentionDays(retentionDays),
		DualConsentRequired: dualConsent,
	}
}

// RideAudioConsentComplete melaporkan pihak mana yang sudah setuju pada versi
// kebijakan yang diminta. Hanya dipakai saat dual consent diwajibkan.
func RideAudioConsentComplete(consents []RideAudioConsent, policyVersion string) (customer, courier bool) {
	for _, c := range consents {
		if strings.TrimSpace(policyVersion) != "" && c.PolicyVersion != policyVersion {
			continue
		}
		switch c.Party {
		case RideAudioPartyCustomer:
			customer = true
		case RideAudioPartyCourier:
			courier = true
		}
	}
	return customer, courier
}

// RideAudioConsentRequest adalah persetujuan yang dikirim satu pihak melalui
// endpoint. Pihaknya disebut eksplisit karena penumpang dan kurir memakai
// aplikasi berbeda dengan rute berbeda.
type RideAudioConsentRequest struct {
	Party         RideAudioParty `json:"party"`
	PolicyVersion string         `json:"policy_version"`
}

// RideAudioUploadRequest adalah audio mentah dari perangkat kurir. Isinya belum
// terenkripsi; service yang menutupnya sebelum menyentuh database.
type RideAudioUploadRequest struct {
	Audio           []byte
	DurationSeconds int
	ContentType     string
	RecordedAt      time.Time
}

// RideAudioStatusView adalah jawaban status yang dipakai indikator di kedua
// aplikasi. Tidak memuat isi rekaman dan tidak memuat identitas pihak lain.
type RideAudioStatusView struct {
	Enabled             bool                    `json:"enabled"`
	DualConsentRequired bool                    `json:"dual_consent_required"`
	RetentionDays       int                     `json:"retention_days"`
	CustomerConsented   bool                    `json:"customer_consented"`
	CourierConsented    bool                    `json:"courier_consented"`
	Recording           *RideAudioRecordingMeta `json:"recording,omitempty"`
}

// RideAudioPlaybackResult adalah audio yang sudah lolos otorisasi dan dibuka.
type RideAudioPlaybackResult struct {
	Audio       []byte
	ContentType string
}

// RideAudioService adalah kontrak F8. Terpisah dari OrderService dan
// OrderCourierService supaya test double yang sudah ada tidak perlu tahu fitur
// ini ada.
type RideAudioService interface {
	// SubmitRideAudioConsent mencatat persetujuan satu pihak pada satu order.
	SubmitRideAudioConsent(ctx context.Context, userID, orderID string, req RideAudioConsentRequest) error
	// StartRideAudioRecording membuka sesi rekaman untuk kurir yang ditugaskan.
	StartRideAudioRecording(ctx context.Context, courierUserID, orderID string) (RideAudioSession, error)
	// UploadRideAudioRecording menyimpan audio terenkripsi.
	UploadRideAudioRecording(ctx context.Context, courierUserID, orderID string, req RideAudioUploadRequest) error
	// GetRideAudioStatus melaporkan status rekaman ke pihak yang terlibat.
	GetRideAudioStatus(ctx context.Context, userID, orderID string) (RideAudioStatusView, error)
	// AttachRideAudioIncident menautkan rekaman ke laporan insiden.
	AttachRideAudioIncident(ctx context.Context, actorID, orderID, incidentID string) error
	// PlayRideAudio mengembalikan audio hanya untuk peninjauan insiden.
	PlayRideAudio(ctx context.Context, requesterID, orderID string, purpose RideAudioPurpose) (RideAudioPlaybackResult, error)
}

// RideAudioRepository adalah port sempit F8. Sengaja bukan tambahan pada
// OrderRepository: interface itu dipakai puluhan test double, dan method yang
// hanya dibutuhkan satu fitur tidak boleh memaksa semua double ikut berubah.
type RideAudioRepository interface {
	// OpenRideAudioSession membuat baris RECORDING. Baris yang sudah ada untuk
	// order yang sama menghasilkan ErrConflict.
	OpenRideAudioSession(ctx context.Context, orderID, courierID string, retentionUntil time.Time) error
	// SaveRideAudioConsent menyimpan persetujuan satu pihak; duplikat pihak
	// pada order yang sama tidak menimpa timestamp pertama.
	SaveRideAudioConsent(ctx context.Context, consent RideAudioConsent) error
	// ListRideAudioConsents membaca persetujuan yang ada untuk satu order.
	ListRideAudioConsents(ctx context.Context, orderID string) ([]RideAudioConsent, error)
	// StoreRideAudioUpload mengisi ciphertext dan menandai baris UPLOADED.
	StoreRideAudioUpload(ctx context.Context, upload RideAudioUpload) error
	// GetRideAudioRecording membaca metadata satu order.
	GetRideAudioRecording(ctx context.Context, orderID string) (RideAudioRecordingMeta, error)
	// LoadRideAudioCiphertext membaca isi terenkripsi untuk playback.
	LoadRideAudioCiphertext(ctx context.Context, orderID string) (RideAudioPlayback, error)
	// AttachRideAudioIncident menautkan rekaman ke laporan insiden. Rekaman
	// yang sudah tertaut ke insiden lain tidak ditimpa.
	AttachRideAudioIncident(ctx context.Context, orderID, incidentID string) error
	// PurgeExpiredRideAudio mengosongkan ciphertext rekaman yang lewat retensi
	// dan belum tertaut insiden, lalu menandainya PURGED.
	PurgeExpiredRideAudio(ctx context.Context, now time.Time, batchSize int) (int64, error)
	// WriteRideAudioAudit mencatat satu akses ke audit_logs.
	WriteRideAudioAudit(ctx context.Context, actorID, action, orderID string, payload []byte) error
}
