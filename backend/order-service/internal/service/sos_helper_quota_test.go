package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Kuota penolong SOS dulu berupa literal `5` di AcceptSOS. AGENTS.md §6.1
// menuntut parameter bisnis seperti ini bisa diubah tanpa deploy, jadi nilainya
// harus datang dari system_configs — bukan dari kode.
//
// Nilai apa pun yang tampil dari sini adalah nilai config yang di-set test;
// kalau test ini hijau padahal config tidak dibaca, berarti kuotanya masih
// hardcode.

const sosQuotaKey = "sos_helper_quota_per_incident"

// sosQuotaConfig hanya melayani satu kunci sehingga test membuktikan kunci mana
// yang benar-benar dibaca.
type sosQuotaConfig struct {
	domain.ConfigRepository
	quota int
}

func (c *sosQuotaConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if key == sosQuotaKey {
		return c.quota
	}
	return fallback
}

type sosQuotaRepo struct {
	domain.SosRepository
	helperCount int
	added       int
	incident    *domain.SosIncident
}

func (r *sosQuotaRepo) GetIncidentByID(context.Context, uuid.UUID) (*domain.SosIncident, error) {
	return r.incident, nil
}

func (r *sosQuotaRepo) GetHelperCountByIncident(context.Context, uuid.UUID) (int, error) {
	return r.helperCount, nil
}

func (r *sosQuotaRepo) AddHelperToIncident(context.Context, uuid.UUID, uuid.UUID) error {
	r.added++
	return nil
}

func (r *sosQuotaRepo) UpdateIncident(context.Context, *domain.SosIncident) error { return nil }

func (r *sosQuotaRepo) GetUserNameByID(context.Context, uuid.UUID) (string, error) {
	return "Kurir", nil
}

// AcceptSOS menyalakan goroutine notifikasi yang memanggil method ini. Tanpa
// implementasi di sini, fake jatuh ke interface yang di-embed nil dan test
// memanic di goroutine — bukan karena kode produksinya salah.
func (r *sosQuotaRepo) GetUserIDByCourierProfileID(context.Context, uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

// Peta kosong berarti tidak ada token untuk dikirimi push, sehingga rantai
// notifikasi berhenti di sini dan tidak memanggil method lain pada fake.
func (r *sosQuotaRepo) GetFCMTokensByUserIDs(context.Context, []uuid.UUID) (map[uuid.UUID][]string, error) {
	return map[uuid.UUID][]string{}, nil
}

func newSosQuotaService(quota int) (*DefaultSosService, *sosQuotaRepo) {
	repo := &sosQuotaRepo{
		incident: &domain.SosIncident{ID: uuid.New(), Status: domain.SosStatusBroadcasted},
	}
	return NewSosService(repo, nil, &sosQuotaConfig{quota: quota}), repo
}

func acceptSOS(t *testing.T, svc *DefaultSosService) error {
	t.Helper()
	_, err := svc.AcceptSOS(context.Background(), domain.SosAcceptRequest{
		IncidentID: uuid.New(),
		HelperID:   uuid.New(),
	})
	return err
}

func TestAcceptSOSReadsHelperQuotaFromConfig(t *testing.T) {
	// Dua percobaan: batas bawah (2) menolak saat sudah ada 2 penolong, dan
	// batas atas (9) menerima saat baru ada 5. Kuota literal 5 akan membuat
	// keduanya salah arah, jadi test ini tidak bisa lulus secara kebetulan.
	t.Run("menolak ketika jumlah penolong mencapai kuota config", func(t *testing.T) {
		svc, repo := newSosQuotaService(2)
		repo.helperCount = 2

		if err := acceptSOS(t, svc); err != domain.ErrSosHelperQuotaFull {
			t.Fatalf("kuota config 2 dengan 2 penolong harus menolak, dapat %v", err)
		}
		if repo.added != 0 {
			t.Fatalf("penolong tetap ditambahkan (%d) padahal kuota penuh", repo.added)
		}
	})

	t.Run("menerima ketika jumlah penolong masih di bawah kuota config", func(t *testing.T) {
		svc, repo := newSosQuotaService(9)
		repo.helperCount = 5

		if err := acceptSOS(t, svc); err != nil {
			t.Fatalf("kuota config 9 dengan 5 penolong harus diterima, dapat %v", err)
		}
		if repo.added != 1 {
			t.Fatalf("penolong harus ditambahkan sekali, dapat %d", repo.added)
		}
	})
}

// Tanpa config (mis. service dirakit tanpa repository), kuota jatuh ke fallback
// yang dinyatakan di kode. Nilai itu UNVERIFIED terhadap kebijakan operasional,
// jadi yang diuji di sini hanya bahwa jalur fallback tidak panik dan tetap
// menolak di ambang lamanya.
func TestAcceptSOSFallsBackWhenConfigRepositoryMissing(t *testing.T) {
	repo := &sosQuotaRepo{
		incident:    &domain.SosIncident{ID: uuid.New(), Status: domain.SosStatusBroadcasted},
		helperCount: 5,
	}
	svc := NewSosService(repo, nil, nil)

	if err := acceptSOS(t, svc); err != domain.ErrSosHelperQuotaFull {
		t.Fatalf("tanpa config, kuota fallback harus tetap menolak di ambangnya, dapat %v", err)
	}
}
