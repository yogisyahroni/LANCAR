package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"tembus/order-service/internal/domain"
)

// Smoke repository ride bagian kedua: pricing dan vehicle.
//
// Keduanya jalur uang - pricing menentukan tarif, vehicle menentukan kendaraan
// mana yang boleh menerima order - dan sebelum ini keduanya hanya diuji dengan
// sqlmock (ride_pricing_repository_test.go, ride_vehicle_repository_test.go),
// yang tidak pernah mengirim SQL ke Postgres. Lihat docs/bug-sweep/RIDE-REPO-SMOKE.md.

func newRidePricingSmokeRepo(db *sqlx.DB) *PostgresRidePricingRepo {
	return NewPostgresRidePricingRepo(db, db)
}

func TestRidePricingRepositorySmoke(t *testing.T) {
	db := openRideSmokeDB(t)
	ctx := context.Background()
	sqlxDB := sqlx.NewDb(db, "postgres")
	repo := newRidePricingSmokeRepo(sqlxDB)

	// CurrentPolicy: boleh kosong pada database baru, yang penting SQL-nya jalan.
	// Kalau kosong, PublishPolicy membuat versi pertama.
	before, err := repo.CurrentPolicy(ctx)
	if err != nil {
		t.Fatalf("CurrentPolicy: %v", err)
	}

	policy := domain.RidePricingPolicy{
		TariffIncludesAppFee:       true,
		CommissionFloorRateBPS:     250,
		CommissionFloorAmountIDR:   1000,
		MaxSubsidyPerOrderIDR:      5000,
		PickupThresholdM:           500,
		ChainMaxDropoffToPickupM:   2000,
		ChainMaxRemainingMinutes:   15,
		ChainReservationTTLSeconds: 120,
	}
	if before != nil {
		// Sudah ada versi: warisi nilai yang tidak diubah agar publish tetap sah.
		policy = *before
	}
	actor := uuid.New()
	published, err := repo.PublishPolicy(ctx, policy, &actor, "smoke test publish")
	if err != nil {
		t.Fatalf("PublishPolicy: %v", err)
	}
	if published == nil || published.Version == 0 {
		t.Fatalf("PublishPolicy mengembalikan versi kosong: %+v", published)
	}

	// TariffBand: upsert lalu baca kembali.
	band := domain.RideTariffBand{
		// Konstanta domain bernilai huruf besar ("MOTOR"/"CAR"); literal
		// "motor" ditolak Validate() sebelum menyentuh database.
		VehicleType:           domain.RideVehicleMotor,
		ZoneCode:              "SMK01",
		MinPerKMIDR:           2000,
		MaxPerKMIDR:           4000,
		MinFareFirst4KMIDRMin: 8000,
		MinFareFirst4KMIDRMax: 12000,
		EffectiveFrom:         time.Now().UTC().Add(-time.Hour),
		// IsFixture adalah jalur yang memang disediakan domain untuk data uji:
		// tanpa itu band wajib punya source_ref + verified_by/verified_at, dan
		// memalsukan verifikasi hanya untuk membuat test lulus akan menulis
		// klaim palsu ke data.
		IsFixture: true,
	}
	upserted, err := repo.UpsertTariffBand(ctx, band, &actor, "smoke test band")
	if err != nil {
		t.Fatalf("UpsertTariffBand: %v", err)
	}
	if upserted == nil {
		t.Fatal("UpsertTariffBand mengembalikan nil")
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM ride_tariff_bands WHERE zone_code = 'SMK01'`); err != nil {
			t.Errorf("cleanup ride_tariff_bands: %v", err)
		}
	})

	if _, err := repo.TariffBand(ctx, domain.RideVehicleMotor, "SMK01", time.Now().UTC()); err != nil {
		t.Fatalf("TariffBand: %v", err)
	}
	if _, err := repo.ListTariffBands(ctx, time.Now().UTC()); err != nil {
		t.Fatalf("ListTariffBands: %v", err)
	}
	if _, err := repo.RecentConfigAudit(ctx, 10); err != nil {
		t.Fatalf("RecentConfigAudit: %v", err)
	}

	// PromoBudget: set lalu baca kembali untuk bulan berjalan.
	month := time.Date(time.Now().Year(), time.Now().Month(), 1, 0, 0, 0, 0, time.UTC)
	if _, err := repo.SetPromoBudget(ctx, month, 1_000_000, &actor, "smoke test budget"); err != nil {
		t.Fatalf("SetPromoBudget: %v", err)
	}
	if _, err := repo.PromoBudget(ctx, month); err != nil {
		t.Fatalf("PromoBudget: %v", err)
	}
}

func TestRideVehicleRepositorySmoke(t *testing.T) {
	db := openRideSmokeDB(t)
	ctx := context.Background()
	sqlxDB := sqlx.NewDb(db, "postgres")
	repo := NewPostgresRideVehicleRepo(sqlxDB, sqlxDB)
	actor := uuid.New()

	// CatalogModels / CurrentServiceClassRules: pembacaan yang harus jalan pada
	// skema nyata (kolom dan join-nya mudah salah tanpa database).
	if _, err := repo.CatalogModels(ctx, domain.RideVehicleMotor, false); err != nil {
		t.Fatalf("CatalogModels: %v", err)
	}
	if _, err := repo.CurrentServiceClassRules(ctx); err != nil {
		t.Fatalf("CurrentServiceClassRules: %v", err)
	}
	if _, err := repo.RideEligibleVehicles(ctx, "ride_bike", 10); err != nil {
		t.Fatalf("RideEligibleVehicles: %v", err)
	}

	// AddCatalogModel: menulis ke katalog kendaraan.
	model := domain.RideCatalogModel{
		Brand:       "SmokeBrand",
		Model:       "SmokeModel-" + uuid.NewString()[:8],
		VehicleType: domain.RideVehicleMotor,
		Powertrain:  domain.RidePowertrainICE,
		// Rule RH_MOTOR_NYAMAN menuntut engine_cc >= 150 dan RH_MOTOR_HEMAT
		// engine_cc <= 149; tanpa engine_cc tidak ada rule yang cocok dan
		// ClassifyAndStore menolak dengan 'matches no service class rule'.
		EngineCC: func() *int { v := 150; return &v }(),
	}
	added, err := repo.AddCatalogModel(ctx, model, &actor)
	if err != nil {
		t.Fatalf("AddCatalogModel: %v", err)
	}
	if added == nil || added.ID == uuid.Nil {
		t.Fatalf("AddCatalogModel mengembalikan model tanpa id: %+v", added)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM ride_vehicle_catalog WHERE id = $1`, added.ID.String()); err != nil {
			t.Errorf("cleanup ride_vehicle_catalog: %v", err)
		}
	})

	// DeclaredAccessibilityForCouriers: daftar kosong pun harus menjalankan SQL.
	if _, err := repo.DeclaredAccessibilityForCouriers(ctx, []string{}); err != nil {
		t.Fatalf("DeclaredAccessibilityForCouriers: %v", err)
	}

	// ClassifyAndStore dan OverrideServiceClass butuh courier_vehicles yang
	// menunjuk catalog_id - keduanya JOIN ke ride_vehicle_catalog.
	merchantless := seedRideSmoke(t, ctx, db)
	vehicleID := uuid.NewString()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO courier_vehicles (
			id, courier_profile_id, catalog_id, plate_number, max_weight_kg, is_primary
		) VALUES ($1, $2, $3, $4, 20, TRUE)`,
		vehicleID, merchantless.CourierID, added.ID.String(), "SMK"+uuid.NewString()[:7]); err != nil {
		t.Fatalf("seed courier vehicle: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(),
			`DELETE FROM courier_vehicles WHERE id = $1`, vehicleID); err != nil {
			t.Errorf("cleanup courier_vehicles: %v", err)
		}
	})

	classified, err := repo.ClassifyAndStore(ctx, uuid.MustParse(vehicleID), actor)
	if err != nil {
		t.Fatalf("ClassifyAndStore: %v", err)
	}
	if classified == nil {
		t.Fatal("ClassifyAndStore mengembalikan nil untuk kendaraan yang ada")
	}
	if classified.ServiceClass == "" {
		t.Fatal("ClassifyAndStore tidak menetapkan service_class")
	}

	// Override ke kelas yang memang terdaftar di rule set aktif.
	overridden, err := repo.OverrideServiceClass(ctx, uuid.MustParse(vehicleID), actor,
		"RH_MOTOR_NYAMAN", "smoke test override")
	if err != nil {
		t.Fatalf("OverrideServiceClass: %v", err)
	}
	if overridden == nil || overridden.ServiceClass != "RH_MOTOR_NYAMAN" {
		t.Fatalf("OverrideServiceClass = %+v, want RH_MOTOR_NYAMAN", overridden)
	}
}
