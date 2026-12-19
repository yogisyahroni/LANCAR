package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/telemetry"
)

// readAppealQueueGauge reads one gauge from the live exposition endpoint.
//
// The package-level metrics are shared by every test in this binary, so each
// test sets the state it cares about through the handler rather than assuming a
// starting value.
func readAppealQueueGauge(t *testing.T, series string) int64 {
	t.Helper()
	recorder := httptest.NewRecorder()
	telemetry.Default().Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		if strings.HasPrefix(line, series+" ") {
			var value int64
			if _, err := fmt.Sscan(strings.TrimPrefix(line, series+" "), &value); err != nil {
				t.Fatalf("nilai metrik %q tidak terbaca: %v", series, err)
			}
			return value
		}
	}
	t.Fatalf("metrik %q tidak ada di /metrics", series)
	return 0
}

// RH-017 butir 3.
//
// Sebelum ini antrean banding tidak punya sinyal apa pun: banding yang tidak
// dijawab hanya diam sampai lewat tenggat L7, dan tidak ada angka di mana pun
// yang membuat seseorang menyadarinya. Test ini mengunci tiga hal yang membuat
// sinyal itu berguna:
//
//  1. jumlah terbuka = jumlah yang benar-benar dikembalikan antrean;
//  2. umur tertua diambil dari baris TERTUA, bukan dari baris mana pun;
//  3. mendekati SLA memakai definisi domain (`sla.Alert`, 80% dari tenggat
//     keras), bukan ambang kedua yang dikarang di handler.
func TestPendingAppealsPublishesQueueMetrics(t *testing.T) {
	now := time.Now().UTC()
	queue := &fakeAbuseQueue{appeals: []domain.RideAbuseAppeal{
		// 140 jam: melewati target 72 jam dan sudah masuk jendela peringatan
		// (80% dari 168 jam = 134,4 jam), jadi Alert harus true.
		{ID: "a1", Status: domain.RideAbuseAppealSubmitted, SubmittedAt: now.Add(-140 * time.Hour)},
		// 80 jam: lewat target tetapi BELUM masuk jendela peringatan.
		{ID: "a2", Status: domain.RideAbuseAppealSubmitted, SubmittedAt: now.Add(-80 * time.Hour)},
	}}
	h := newAbuseQueueHandler(queue)

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "super_admin", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	if got := readAppealQueueGauge(t, "tembus_order_ride_appeal_queue_open"); got != 2 {
		t.Fatalf("queue_open = %d, want 2", got)
	}
	// Umur tertua harus datang dari baris 140 jam, bukan 80 jam.
	oldest := readAppealQueueGauge(t, "tembus_order_ride_appeal_queue_oldest_hours")
	if oldest < 139 || oldest > 141 {
		t.Fatalf("queue_oldest_hours = %d, want ~140 (the oldest row)", oldest)
	}
	// Hanya satu baris yang melewati 80% tenggat keras.
	if got := readAppealQueueGauge(t, "tembus_order_ride_appeal_queue_near_sla"); got != 1 {
		t.Fatalf("queue_near_sla = %d, want 1 (only the 140h appeal is inside the warning window)", got)
	}
}

// Gauge adalah KEADAAN, bukan akumulasi. Antrean yang kosong harus membuat
// angkanya kembali nol; kalau tidak, dashboard akan selamanya menampilkan beban
// kerja yang sudah selesai dan operator berhenti mempercayainya.
func TestPendingAppealsResetsQueueMetricsWhenEmpty(t *testing.T) {
	// Pertama isi antrean supaya gauge pasti tidak nol.
	h := newAbuseQueueHandler(&fakeAbuseQueue{appeals: []domain.RideAbuseAppeal{
		{ID: "a1", Status: domain.RideAbuseAppealSubmitted, SubmittedAt: time.Now().UTC().Add(-50 * time.Hour)},
	}})
	h.Pending(httptest.NewRecorder(), abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "super_admin", ""))
	if got := readAppealQueueGauge(t, "tembus_order_ride_appeal_queue_open"); got != 1 {
		t.Fatalf("persiapan gagal: queue_open = %d, want 1", got)
	}

	// Sekarang antrean dikosongkan dan handler dipanggil lagi.
	h = newAbuseQueueHandler(&fakeAbuseQueue{})
	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "super_admin", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	for _, series := range []string{
		"tembus_order_ride_appeal_queue_open",
		"tembus_order_ride_appeal_queue_oldest_hours",
		"tembus_order_ride_appeal_queue_near_sla",
	} {
		if got := readAppealQueueGauge(t, series); got != 0 {
			t.Fatalf("%s = %d setelah antrean kosong, want 0 (gauge harus kembali ke nol)", series, got)
		}
	}
}

// Permintaan yang ditolak tidak boleh mengubah angka: penolakan bukan informasi
// tentang panjang antrean, dan memperlakukannya demikian akan membuat gauge
// melompat ke nol setiap kali ada operator tanpa peran memuat halaman.
func TestPendingAppealsRefusalDoesNotChangeQueueMetrics(t *testing.T) {
	h := newAbuseQueueHandler(&fakeAbuseQueue{appeals: []domain.RideAbuseAppeal{
		{ID: "a1", Status: domain.RideAbuseAppealSubmitted, SubmittedAt: time.Now().UTC().Add(-20 * time.Hour)},
	}})
	h.Pending(httptest.NewRecorder(), abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "super_admin", ""))
	before := readAppealQueueGauge(t, "tembus_order_ride_appeal_queue_open")

	rec := httptest.NewRecorder()
	h.Pending(rec, abuseReviewRequest(http.MethodGet, "/api/v1/ride/abuse/appeals/pending",
		"99999999-9999-9999-9999-999999999999", "courier", ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}

	if after := readAppealQueueGauge(t, "tembus_order_ride_appeal_queue_open"); after != before {
		t.Fatalf("queue_open berubah dari %d ke %d karena permintaan yang ditolak", before, after)
	}
}

var _ = context.Background
