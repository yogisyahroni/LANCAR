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

// L14 butir 1: dispatch menyaring kendaraan menurut kebutuhan aksesibilitas
// penumpang. Fungsi penyaringnya sudah diuji, tetapi ia bergantung pada
// `DeclaredAccessibilityForCouriers` — dan pembacaan yang salah bentuk akan
// membuat filter selalu melihat "tidak menyatakan apa pun", sehingga semua
// kendaraan tersaring atau tidak tersaring tanpa ada yang terlihat salah.
//
// Test ini memakai database nyata karena yang diuji adalah join dan tipe array,
// bukan logika Go.
func TestDeclaredAccessibilityForCouriersMergesAndDeduplicates(t *testing.T) {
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

	// Dua kendaraan untuk satu courier: satu menyatakan kursi roda, satu
	// menyatakan kursi roda juga ditambah hewan pendamping. Hasilnya harus
	// gabungan tanpa duplikat.
	//
	// Rantainya harus lengkap: courier_vehicles menunjuk courier_profiles, dan
	// courier_profiles menunjuk users. Membuat id acak akan ditolak foreign key,
	// dan test yang gagal karena fixture tidak membuktikan apa pun tentang kode.
	courierUserID := uuid.New()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO users (id, phone_number, full_name, role)
		VALUES ($1, $2, 'Kurir Uji L14', 'courier')`,
		courierUserID, "+62811"+uuid.New().String()[:8]); err != nil {
		t.Fatalf("simpan pengguna uji: %v", err)
	}
	courierID := uuid.New()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO courier_profiles (id, user_id) VALUES ($1, $2)`,
		courierID, courierUserID); err != nil {
		t.Fatalf("simpan profil kurir uji: %v", err)
	}
	suffix := uuid.New().String()[:8]

	withRamp := addTestCatalog(t, db, repo, "Uji L14 Ramp "+suffix,
		[]string{domain.RideAccessibilityWheelchairRamp})
	withRampAndAnimal := addTestCatalog(t, db, repo, "Uji L14 RampHewan "+suffix,
		[]string{domain.RideAccessibilityWheelchairRamp, domain.RideAccessibilityServiceAnimal})

	var vehicleIDs []uuid.UUID
	for i, catalogID := range []uuid.UUID{withRamp, withRampAndAnimal} {
		var vehicleID uuid.UUID
		// `is_primary` default true dan idx_courier_vehicles_primary unik per
		// courier untuk baris primer, jadi hanya kendaraan pertama yang primer.
		if err := db.GetContext(ctx, &vehicleID, `
			INSERT INTO courier_vehicles (courier_profile_id, catalog_id, plate_number, vehicle_type, verification_status, is_primary)
			VALUES ($1, $2, $3, 'CAR', 'approved', $4) RETURNING id`,
			courierID, catalogID, "L14-"+uuid.New().String()[:6], i == 0); err != nil {
			t.Fatalf("simpan kendaraan uji: %v", err)
		}
		vehicleIDs = append(vehicleIDs, vehicleID)
	}
	defer func() {
		for _, id := range vehicleIDs {
			_, _ = db.ExecContext(ctx, `DELETE FROM courier_vehicles WHERE id = $1`, id)
		}
		_, _ = db.ExecContext(ctx, `DELETE FROM courier_profiles WHERE id = $1`, courierID)
		_, _ = db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, courierUserID)
		_, _ = db.ExecContext(ctx, `DELETE FROM ride_vehicle_catalog WHERE id IN ($1, $2)`, withRamp, withRampAndAnimal)
	}()

	got, err := repo.DeclaredAccessibilityForCouriers(ctx, []string{courierID.String()})
	if err != nil {
		t.Fatalf("baca kemampuan: %v", err)
	}

	codes, ok := got[courierID.String()]
	if !ok {
		t.Fatalf("courier tidak muncul di hasil: %v", got)
	}
	// Gabungan dua kendaraan, terurut, tanpa duplikat: wheelchair_ramp muncul di
	// keduanya dan hanya boleh sekali.
	if len(codes) != 2 ||
		codes[0] != domain.RideAccessibilityServiceAnimal ||
		codes[1] != domain.RideAccessibilityWheelchairRamp {
		t.Fatalf("kemampuan tergabung = %v, want [service_animal wheelchair_ramp]", codes)
	}

	// Pembaca tidak boleh mengarang isi untuk courier yang tidak diminta.
	unknown, err := repo.DeclaredAccessibilityForCouriers(ctx, []string{uuid.New().String()})
	if err != nil {
		t.Fatalf("baca kemampuan courier tak dikenal: %v", err)
	}
	if _, exists := unknown[courierID.String()]; exists {
		t.Fatalf("hasil memuat courier yang tidak diminta")
	}
}

// Permintaan kosong harus menjadi peta kosong, bukan error: dispatch memanggil
// ini untuk setiap penawaran ride, termasuk yang tanpa kebutuhan.
func TestDeclaredAccessibilityForCouriersEmptyRequest(t *testing.T) {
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
	got, err := repo.DeclaredAccessibilityForCouriers(context.Background(), nil)
	if err != nil {
		t.Fatalf("permintaan kosong mengembalikan error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("permintaan kosong mengembalikan %v", got)
	}
}

func addTestCatalog(t *testing.T, db *sqlx.DB, repo *repository.PostgresRideVehicleRepo, model string, accessibility []string) uuid.UUID {
	t.Helper()
	actor := uuid.New()
	saved, err := repo.AddCatalogModel(context.Background(), domain.RideCatalogModel{
		Brand:         "Uji L14 " + uuid.New().String()[:6],
		Model:         model,
		VehicleType:   domain.RideVehicleCar,
		Powertrain:    domain.RidePowertrainICE,
		Accessibility: accessibility,
		Active:        true,
	}, &actor)
	if err != nil {
		t.Fatalf("simpan katalog uji: %v", err)
	}
	return saved.ID
}
