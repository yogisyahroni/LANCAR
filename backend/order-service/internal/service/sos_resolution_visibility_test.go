package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// L13 / RH-009: pembatasan akun yang gagal diterapkan tidak boleh hilang diam-diam.
//
// `executeResolution` menangguhkan pengemudi pada SOS palsu kedua dan
// menghentikannya pada yang ketiga. Keduanya sebelumnya memakai `_ =`, sehingga
// kegagalan penyimpanan tidak meninggalkan jejak apa pun: pengemudi yang
// dilaporkan menyalahgunakan SOS **tetap aktif** dan tetap bisa mengambil order,
// sementara sistem menganggap tindakan pencegahan sudah diambil.
//
// Test ini tidak menguji "fungsi dipanggil" — ia menguji bahwa kegagalan
// penyimpanan TERLIHAT. Caranya dengan memasang slog handler yang menangkap log
// ke buffer, lalu memaksa SuspendCourier mengembalikan error.

type recordingHandler struct {
	buf *bytes.Buffer
}

func (h recordingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingHandler) Handle(_ context.Context, rec slog.Record) error {
	h.buf.WriteString(rec.Level.String())
	h.buf.WriteString(" ")
	h.buf.WriteString(rec.Message)
	rec.Attrs(func(a slog.Attr) bool {
		h.buf.WriteString(" ")
		h.buf.WriteString(a.Key)
		h.buf.WriteString("=")
		h.buf.WriteString(a.Value.String())
		return true
	})
	h.buf.WriteString("\n")
	return nil
}
func (h recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingHandler) WithGroup(string) slog.Handler      { return h }

// stubSosRepo hanya mengisi method yang dipakai jalur resolusi; sisanya nil dan
// tidak pernah dipanggil.
type stubSosRepo struct {
	domain.SosRepository
	fakeCount      int
	suspendErr     error
	terminateErr   error
	priorityErr    error
	suspended      int
	terminated     int
	priorityCalls  int
	updateIncident error
}

func (s *stubSosRepo) UpdateIncident(context.Context, *domain.SosIncident) error {
	return s.updateIncident
}
func (s *stubSosRepo) CountFakeSOSByVictim(context.Context, uuid.UUID) (int, error) {
	return s.fakeCount, nil
}
func (s *stubSosRepo) SuspendCourier(context.Context, uuid.UUID, time.Duration) error {
	s.suspended++
	return s.suspendErr
}
func (s *stubSosRepo) TerminateCourier(context.Context, uuid.UUID) error {
	s.terminated++
	return s.terminateErr
}
func (s *stubSosRepo) SetPriorityMultiplier(context.Context, uuid.UUID, time.Duration) error {
	s.priorityCalls++
	return s.priorityErr
}

// Dipakai goroutine notifikasi di akhir executeResolution. Stub harus
// menyediakannya, kalau tidak goroutine itu menabrak pointer nil — kegagalan
// yang berasal dari fixture, bukan dari kode yang diuji.
func (s *stubSosRepo) GetUserIDByCourierProfileID(context.Context, uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (s *stubSosRepo) GetHelpersByIncident(context.Context, uuid.UUID) ([]domain.SosHelper, error) {
	return nil, nil
}

func (s *stubSosRepo) GetFCMTokensByUserIDs(context.Context, []uuid.UUID) (map[uuid.UUID][]string, error) {
	return map[uuid.UUID][]string{}, nil
}

func (s *stubSosRepo) GetUserNameByID(context.Context, uuid.UUID) (string, error) {
	return "Kurir Uji", nil
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(recordingHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func fakeSosIncident() *domain.SosIncident {
	return &domain.SosIncident{
		ID:              uuid.New(),
		VictimCourierID: uuid.New(),
		Status:          domain.SosStatusBroadcasted,
	}
}

// SOS palsu kedua: penangguhan gagal disimpan -> harus tercatat.
func TestFakeSOSSecondOffenceLogsFailedSuspension(t *testing.T) {
	logs := captureLogs(t)
	repo := &stubSosRepo{fakeCount: 2, suspendErr: errors.New("db down")}
	svc := NewSosService(repo, nil, nil)

	if err := svc.executeResolution(context.Background(), fakeSosIncident(), domain.SosStatusResolvedFake, nil); err != nil {
		t.Fatalf("resolve insiden tidak boleh gagal karena penangguhan gagal: %v", err)
	}
	if repo.suspended != 1 {
		t.Fatalf("SuspendCourier dipanggil %d kali, want 1", repo.suspended)
	}
	out := logs.String()
	if !strings.Contains(out, "suspend NOT persisted") {
		t.Fatalf("kegagalan penangguhan tidak tercatat; pengemudi tetap aktif tanpa ada yang tahu. log: %q", out)
	}
	if !strings.Contains(out, "db down") {
		t.Fatalf("log tidak memuat penyebabnya sehingga tidak dapat ditindaklanjuti: %q", out)
	}
}

// SOS palsu ketiga: penghentian gagal disimpan -> harus tercatat.
func TestFakeSOSThirdOffenceLogsFailedTermination(t *testing.T) {
	logs := captureLogs(t)
	repo := &stubSosRepo{fakeCount: 3, terminateErr: errors.New("constraint violation")}
	svc := NewSosService(repo, nil, nil)

	if err := svc.executeResolution(context.Background(), fakeSosIncident(), domain.SosStatusResolvedFake, nil); err != nil {
		t.Fatalf("resolve insiden tidak boleh gagal karena penghentian gagal: %v", err)
	}
	if repo.terminated != 1 {
		t.Fatalf("TerminateCourier dipanggil %d kali, want 1", repo.terminated)
	}
	if !strings.Contains(logs.String(), "termination NOT persisted") {
		t.Fatalf("kegagalan penghentian tidak tercatat: %q", logs.String())
	}
}

// Jalur normal tetap tidak menghasilkan error log untuk penangguhan yang berhasil.
func TestFakeSOSSuccessfulSuspensionDoesNotLogFailure(t *testing.T) {
	logs := captureLogs(t)
	repo := &stubSosRepo{fakeCount: 2}
	svc := NewSosService(repo, nil, nil)

	if err := svc.executeResolution(context.Background(), fakeSosIncident(), domain.SosStatusResolvedFake, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(logs.String(), "NOT persisted") {
		t.Fatalf("penangguhan berhasil tetapi dilaporkan gagal: %q", logs.String())
	}
}
