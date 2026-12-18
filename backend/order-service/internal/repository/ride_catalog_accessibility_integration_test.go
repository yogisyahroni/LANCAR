package repository_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/repository"
)

// L14 butir 1. Sebelum ini `RideVehicleAttributes.Accessibility` ada di Go,
// divalidasi terhadap katalog tertutup, dan punya fungsi pencocokan — tetapi
// tidak pernah disimpan: `ride_vehicle_catalog` tidak punya kolomnya dan
// `AddCatalogModel` menulis sembilan kolom tanpa atribut itu. Kemampuan
// kendaraan hidup hanya selama satu permintaan, sehingga kebutuhan penumpang
// tidak bisa dipakai memilih kendaraan.
//
// Test ini membuktikan bolak-balik lewat database nyata, bukan lewat struct:
// yang diperiksa adalah apa yang benar-benar tersimpan.
func TestRideCatalogModelPersistsAccessibility(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	defer func() { _ = db.Close() }()

	repo := repository.NewPostgresRideVehicleRepo(db, db)
	ctx := context.Background()

	// Nama model dibedakan per run supaya test bisa diulang tanpa bentrok
	// dengan indeks unik (brand, model, vehicle_type, powertrain, engine_cc).
	suffix := uuid.New().String()[:8]
	model := domain.RideCatalogModel{
		Brand:         "Uji L14 " + suffix,
		Model:         "Kursi Roda " + suffix,
		VehicleType:   domain.RideVehicleCar,
		Powertrain:    domain.RidePowertrainICE,
		Accessibility: []string{domain.RideAccessibilityWheelchairRamp, domain.RideAccessibilityChildSeat},
		Active:        true,
	}

	// audit_logs mensyaratkan actor_id, dan repositori kini menolak actor nil
	// di awal. Tidak ada FK ke users, jadi UUID biasa cukup.
	actor := uuid.New()
	saved, err := repo.AddCatalogModel(ctx, model, &actor)
	if err != nil {
		t.Fatalf("simpan model katalog: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM ride_vehicle_catalog WHERE id = $1`, saved.ID)
	}()

	// Dibaca lewat CatalogModels — jalur produksi yang dipakai admin — bukan
	// query mentah. Ini yang membuat test menangkap cacat pemindaian:
	// pembacaan langsung ke []string gagal pada text[], dan cacat yang sama
	// akan dialami setiap pemanggil katalog.
	models, err := repo.CatalogModels(ctx, domain.RideVehicleCar, false)
	if err != nil {
		t.Fatalf("baca katalog: %v", err)
	}
	var stored []string
	found := false
	for _, m := range models {
		if m.ID == saved.ID {
			stored = m.Accessibility
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("model yang baru disimpan tidak muncul di CatalogModels")
	}

	if len(stored) != 2 {
		t.Fatalf("accessibility tersimpan = %v, want 2 entri", stored)
	}
	// Diurutkan oleh NormalizeRideAccessibilityFeatures sebelum ditulis.
	if stored[0] != domain.RideAccessibilityChildSeat || stored[1] != domain.RideAccessibilityWheelchairRamp {
		t.Fatalf("accessibility tersimpan = %v, want [child_seat wheelchair_ramp] terurut", stored)
	}

	// Yang paling penting: kendaraan dengan kemampuan ini harus lolos
	// pencocokan untuk kebutuhan penumpang, dan gagal untuk yang tidak dimiliki.
	if !domain.RideVehicleSatisfiesAccessibility(stored, []string{domain.RideAccessibilityWheelchairRamp}) {
		t.Fatalf("kendaraan dengan kursi roda tidak cocok untuk kebutuhan kursi roda")
	}
	if domain.RideVehicleSatisfiesAccessibility(stored, []string{domain.RideAccessibilityServiceAnimal}) {
		t.Fatalf("kendaraan tanpa hewan pendamping tidak boleh cocok untuk kebutuhan itu")
	}
}

// Model tanpa kemampuan harus tersimpan sebagai array kosong, bukan NULL, dan
// tidak boleh cocok untuk kebutuhan apa pun. Ini menjaga kasus "tidak
// menyatakan apa pun" tetap aman alih-alih dianggap memenuhi semua.
func TestRideCatalogModelWithoutAccessibilityMatchesNothing(t *testing.T) {
	dsn := os.Getenv("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL tidak diset")
	}
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatalf("koneksi database: %v", err)
	}
	defer func() { _ = db.Close() }()

	repo := repository.NewPostgresRideVehicleRepo(db, db)
	ctx := context.Background()

	suffix := uuid.New().String()[:8]
	actor := uuid.New()
	saved, err := repo.AddCatalogModel(ctx, domain.RideCatalogModel{
		Brand:       "Uji L14 Kosong " + suffix,
		Model:       "Tanpa Kemampuan " + suffix,
		VehicleType: domain.RideVehicleCar,
		Powertrain:  domain.RidePowertrainICE,
		Active:      true,
	}, &actor)
	if err != nil {
		t.Fatalf("simpan model katalog: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM ride_vehicle_catalog WHERE id = $1`, saved.ID)
	}()

	models, err := repo.CatalogModels(ctx, domain.RideVehicleCar, false)
	if err != nil {
		t.Fatalf("baca katalog: %v", err)
	}
	var stored []string
	found := false
	for _, m := range models {
		if m.ID == saved.ID {
			stored = m.Accessibility
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("model yang baru disimpan tidak muncul di CatalogModels")
	}
	if stored == nil {
		t.Fatalf("accessibility tersimpan NULL; kolom ini harus default array kosong")
	}
	if len(stored) != 0 {
		t.Fatalf("accessibility tersimpan = %v, want kosong", stored)
	}
	if domain.RideVehicleSatisfiesAccessibility(stored, []string{domain.RideAccessibilityChildSeat}) {
		t.Fatalf("kendaraan tanpa kemampuan tidak boleh memenuhi kebutuhan kursi anak")
	}
	// Permintaan kosong tetap terpenuhi: sebagian besar penumpang tidak
	// membutuhkan apa pun, dan menolak semuanya akan menyembunyikan kendaraan.
	if !domain.RideVehicleSatisfiesAccessibility(stored, nil) {
		t.Fatalf("permintaan kosong harus selalu terpenuhi")
	}
}
