package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// PARITY-2026-009 - aturan reservasi meja dine-in dibuktikan di sini:
// grid slot, jendela booking, kapasitas, pembatalan, no-show, dan pemilik
// reservasi/meja. Double booking sendiri dijaga unique index Postgres dan
// dibuktikan di reservation_repository_integration_test.go.

type fakeReservationRepo struct {
	domain.ReservationRepository
	tables       map[string]*domain.DiningTable
	reservations map[string]*domain.TableReservation
	booked       map[string]bool
	created      *domain.TableReservation
	statusSet    []string
	attachedWith string
	attachErr    error
	createErr    error
}

func newFakeReservationRepo() *fakeReservationRepo {
	return &fakeReservationRepo{
		tables:       map[string]*domain.DiningTable{},
		reservations: map[string]*domain.TableReservation{},
		booked:       map[string]bool{},
	}
}

func (f *fakeReservationRepo) ListDiningTables(_ context.Context, merchantID, branchID string) ([]domain.DiningTable, error) {
	out := make([]domain.DiningTable, 0, len(f.tables))
	for _, table := range f.tables {
		if table.MerchantID == merchantID && table.BranchID == branchID {
			out = append(out, *table)
		}
	}
	return out, nil
}

func (f *fakeReservationRepo) GetDiningTable(_ context.Context, tableID string) (*domain.DiningTable, error) {
	if table, ok := f.tables[tableID]; ok {
		return table, nil
	}
	return nil, domain.ErrDiningTableUnavailable
}

func (f *fakeReservationRepo) CreateDiningTable(_ context.Context, table domain.DiningTable) (*domain.DiningTable, error) {
	f.tables[table.ID] = &table
	return &table, nil
}

func (f *fakeReservationRepo) UpdateDiningTable(_ context.Context, table domain.DiningTable) (*domain.DiningTable, error) {
	f.tables[table.ID] = &table
	return &table, nil
}

func (f *fakeReservationRepo) BookedSlotKeys(_ context.Context, _ string, _, _ time.Time) (map[string]bool, error) {
	return f.booked, nil
}

func (f *fakeReservationRepo) CreateReservation(_ context.Context, reservation domain.TableReservation) (*domain.TableReservation, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	reservation.ID = "res-created"
	f.created = &reservation
	f.reservations[reservation.ID] = &reservation
	return &reservation, nil
}

func (f *fakeReservationRepo) ListReservations(_ context.Context, branchID string, from, to time.Time) ([]domain.TableReservation, error) {
	out := make([]domain.TableReservation, 0)
	for _, reservation := range f.reservations {
		if reservation.BranchID == branchID && !reservation.SlotStart.Before(from) && reservation.SlotStart.Before(to) {
			out = append(out, *reservation)
		}
	}
	return out, nil
}

func (f *fakeReservationRepo) ListCustomerReservations(_ context.Context, customerID string) ([]domain.TableReservation, error) {
	out := make([]domain.TableReservation, 0)
	for _, reservation := range f.reservations {
		if reservation.CustomerID == customerID {
			out = append(out, *reservation)
		}
	}
	return out, nil
}

func (f *fakeReservationRepo) GetReservation(_ context.Context, reservationID string) (*domain.TableReservation, error) {
	if reservation, ok := f.reservations[reservationID]; ok {
		return reservation, nil
	}
	return nil, domain.ErrReservationNotFound
}

func (f *fakeReservationRepo) SetReservationStatus(_ context.Context, reservationID, status string, at time.Time, reason string) (*domain.TableReservation, error) {
	reservation, ok := f.reservations[reservationID]
	if !ok {
		return nil, domain.ErrReservationNotFound
	}
	if !domain.ReservationIsActive(reservation.Status) {
		return nil, domain.ErrReservationInvalidState
	}
	reservation.Status = status
	f.statusSet = append(f.statusSet, status)
	if status == domain.ReservationStatusCancelled {
		reservation.CancelledAt = &at
		reservation.CancelReason = &reason
	}
	if status == domain.ReservationStatusNoShow {
		reservation.NoShowAt = &at
		reservation.NoShowReason = &reason
	}
	return reservation, nil
}

func (f *fakeReservationRepo) AttachReservationOrder(_ context.Context, reservationID, orderID string) error {
	if f.attachErr != nil {
		return f.attachErr
	}
	f.attachedWith = reservationID + "|" + orderID
	if reservation, ok := f.reservations[reservationID]; ok {
		linked := orderID
		reservation.OrderID = &linked
	}
	return nil
}

func jakarta(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}
	return loc
}

func newReservationTestService(t *testing.T, repo *fakeReservationRepo, configs map[string]interface{}) (domain.ReservationService, *clOrderRepo) {
	t.Helper()
	orderRepo := &clOrderRepo{}
	foodRepo := &clFoodRepo{merchant: &domain.FoodMerchantInfo{
		ID: "m-1", Name: "Dine Test", Address: "Jl Dine", Lat: -6.2, Lng: 106.8,
		OperatingTimezone: "Asia/Jakarta",
	}}
	svc := service.NewOrderService(
		orderRepo, &stubEventRepo{}, &clRedisRepo{MockRedisRepo: &MockRedisRepo{}},
		&MockPricingRepo{Config: &domain.PricingConfig{}}, &stubRelay{}, &stubEventBus{},
		&stubQueue{}, &stubFlags{}, &stubNotification{}, &MockConfigRepo{Configs: configs},
		&stubLedger{}, &stubTax{},
	)
	svc.SetFoodRepository(foodRepo)
	configurable, ok := svc.(interface {
		SetReservationRepository(domain.ReservationRepository)
	})
	if !ok {
		t.Fatal("order service does not expose SetReservationRepository")
	}
	configurable.SetReservationRepository(repo)
	reservationSvc, ok := svc.(domain.ReservationService)
	if !ok {
		t.Fatal("order service does not implement domain.ReservationService")
	}
	return reservationSvc, orderRepo
}

func diningTable(id, merchantID, branchID string, capacity int, active bool) *domain.DiningTable {
	return &domain.DiningTable{
		ID: id, MerchantID: merchantID, BranchID: branchID,
		TableCode: "T-" + id, Capacity: capacity, IsActive: active,
	}
}

func activeReservation(id, customerID, merchantID, tableID string, slotStart time.Time) *domain.TableReservation {
	return &domain.TableReservation{
		ID: id, MerchantID: merchantID, BranchID: "b-1", TableID: tableID,
		CustomerID: customerID, SlotStart: slotStart,
		SlotEnd: slotStart.Add(30 * time.Minute), PartySize: 2,
		Status: domain.ReservationStatusConfirmed,
	}
}

func TestReservationRulesSlotsForDay(t *testing.T) {
	rules := domain.NewReservationRules(30, 8, 14, 120, 15, 10, 22)
	loc := jakarta(t)
	day := time.Date(2026, 12, 3, 0, 0, 0, 0, loc)
	now := time.Date(2026, 12, 3, 11, 10, 0, 0, loc)

	slots := rules.SlotsForDay(day, loc, now)
	if len(slots) != 24 {
		t.Fatalf("open 10:00 close 22:00 slot 30m harus 24 slot, dapat %d", len(slots))
	}
	if !slots[0].Start.Equal(time.Date(2026, 12, 3, 10, 0, 0, 0, loc)) {
		t.Errorf("slot pertama harus 10:00, dapat %s", slots[0].Start)
	}
	last := slots[len(slots)-1]
	if !last.Start.Equal(time.Date(2026, 12, 3, 21, 30, 0, 0, loc)) {
		t.Errorf("slot terakhir harus 21:30, dapat %s", last.Start)
	}
	if !last.End.Equal(time.Date(2026, 12, 3, 22, 0, 0, 0, loc)) {
		t.Errorf("slot terakhir harus berakhir di jam tutup, dapat %s", last.End)
	}
	for i, slot := range slots {
		if slot.End.After(time.Date(2026, 12, 3, 22, 0, 0, 0, loc)) {
			t.Fatalf("slot %d melewati jam tutup: %s", i, slot.End)
		}
	}
	// now 11:10: 10:00, 10:30, 11:00 sudah lewat, 11:30 masih bisa dipesan.
	if slots[2].Available {
		t.Error("slot 11:00 harus tidak tersedia karena sudah lewat")
	}
	if !slots[3].Available {
		t.Error("slot 11:30 harus tersedia")
	}
}

func TestReservationRulesIsSlotStart(t *testing.T) {
	rules := domain.NewReservationRules(30, 8, 14, 120, 15, 10, 22)
	loc := jakarta(t)
	at := func(hour, minute, second, nano int) time.Time {
		return time.Date(2026, 12, 3, hour, minute, second, nano, loc)
	}

	cases := []struct {
		name  string
		start time.Time
		want  bool
	}{
		{"grid open", at(10, 0, 0, 0), true},
		{"grid tengah", at(12, 0, 0, 0), true},
		{"grid slot terakhir", at(21, 30, 0, 0), true},
		{"sebelum buka", at(9, 30, 0, 0), false},
		{"jam tutup", at(22, 0, 0, 0), false},
		{"tidak sejajar grid", at(12, 7, 0, 0), false},
		{"ada detik", at(12, 0, 30, 0), false},
		{"ada nanodetik", at(12, 0, 0, 500), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules.IsSlotStart(tc.start, loc); got != tc.want {
				t.Fatalf("IsSlotStart(%s) = %v, mau %v", tc.start.Format(time.RFC3339), got, tc.want)
			}
		})
	}
}

func TestNewReservationRulesFallsBackPerField(t *testing.T) {
	rules := domain.NewReservationRules(0, 0, -1, -5, -1, 25, 1)
	if rules.SlotMinutes != 30 || rules.MaxPartySize != 8 || rules.MaxAdvanceDays != 14 ||
		rules.CancelWindowMinutes != 120 || rules.NoShowGraceMinutes != 15 ||
		rules.OpenHour != 10 || rules.CloseHour != 22 {
		t.Fatalf("config rusak harus kembali ke default, dapat %+v", rules)
	}

	kept := domain.NewReservationRules(45, 6, 7, 60, 10, 9, 21)
	if kept != (domain.ReservationRules{SlotMinutes: 45, MaxPartySize: 6, MaxAdvanceDays: 7,
		CancelWindowMinutes: 60, NoShowGraceMinutes: 10, OpenHour: 9, CloseHour: 21}) {
		t.Fatalf("config valid tidak boleh diubah, dapat %+v", kept)
	}

	badHours := domain.NewReservationRules(30, 8, 14, 120, 15, 20, 20)
	if badHours.OpenHour != 10 || badHours.CloseHour != 22 {
		t.Fatalf("close <= open harus kembali ke 10-22, dapat %d-%d", badHours.OpenHour, badHours.CloseHour)
	}
}

func TestReservationRulesValidateBooking(t *testing.T) {
	rules := domain.NewReservationRules(30, 8, 14, 120, 15, 10, 22)
	loc := jakarta(t)
	now := time.Date(2026, 12, 3, 11, 0, 0, 0, loc)
	slot := time.Date(2026, 12, 3, 18, 0, 0, 0, loc)

	if err := rules.ValidateBooking(now, slot, 2, 4); err != nil {
		t.Fatalf("booking wajar harus lolos, dapat %v", err)
	}
	if err := rules.ValidateBooking(now, slot, 0, 4); !errors.Is(err, domain.ErrPartySizeExceeded) {
		t.Fatalf("party 0 harus ErrPartySizeExceeded, dapat %v", err)
	}
	if err := rules.ValidateBooking(now, slot, 9, 12); !errors.Is(err, domain.ErrPartySizeExceeded) {
		t.Fatalf("party di atas MaxPartySize harus ErrPartySizeExceeded, dapat %v", err)
	}
	if err := rules.ValidateBooking(now, slot, 5, 4); !errors.Is(err, domain.ErrPartySizeExceeded) {
		t.Fatalf("party di atas kapasitas meja harus ErrPartySizeExceeded, dapat %v", err)
	}
	if err := rules.ValidateBooking(now, now.Add(-time.Minute), 2, 4); !errors.Is(err, domain.ErrOutsideBookingWindow) {
		t.Fatalf("slot lewat harus ErrOutsideBookingWindow, dapat %v", err)
	}
	if err := rules.ValidateBooking(now, now.AddDate(0, 0, 15), 2, 4); !errors.Is(err, domain.ErrOutsideBookingWindow) {
		t.Fatalf("slot di luar jendela booking harus ErrOutsideBookingWindow, dapat %v", err)
	}
}

func TestReservationRulesValidateCancelAndNoShow(t *testing.T) {
	rules := domain.NewReservationRules(30, 8, 14, 120, 15, 10, 22)
	loc := jakarta(t)
	slot := time.Date(2026, 12, 3, 18, 0, 0, 0, loc)

	if err := rules.ValidateCancel(slot.Add(-130*time.Minute), slot); err != nil {
		t.Fatalf("batal di luar batas harus lolos, dapat %v", err)
	}
	if err := rules.ValidateCancel(slot.Add(-119*time.Minute), slot); !errors.Is(err, domain.ErrCancelWindowClosed) {
		t.Fatalf("batal di dalam batas harus ErrCancelWindowClosed, dapat %v", err)
	}

	if err := rules.ValidateNoShow(slot.Add(14*time.Minute), slot); !errors.Is(err, domain.ErrNoShowTooEarly) {
		t.Fatalf("no-show sebelum tenggang harus ErrNoShowTooEarly, dapat %v", err)
	}
	if err := rules.ValidateNoShow(slot.Add(15*time.Minute), slot); err != nil {
		t.Fatalf("no-show setelah tenggang harus lolos, dapat %v", err)
	}
}

func TestCreateReservationGuardsAndPersists(t *testing.T) {
	loc := jakarta(t)
	now := time.Now().In(loc)
	slot := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, 1)

	repo := newFakeReservationRepo()
	repo.tables["table-1"] = diningTable("table-1", "m-1", "b-1", 4, true)
	repo.tables["table-off"] = diningTable("table-off", "m-1", "b-1", 4, false)
	repo.tables["table-foreign"] = diningTable("table-foreign", "m-2", "b-2", 4, true)
	svc, _ := newReservationTestService(t, repo, map[string]interface{}{
		domain.DiningConfigKeySlotMinutes:    30,
		domain.DiningConfigKeyMaxPartySize:   8,
		domain.DiningConfigKeyMaxAdvanceDays: 14,
	})

	base := domain.CreateReservationRequest{MerchantID: "m-1", BranchID: "b-1", TableID: "table-1", SlotStart: slot, PartySize: 2}

	foreign := base
	foreign.TableID = "table-foreign"
	if _, err := svc.CreateReservation(context.Background(), "cust-1", foreign); !errors.Is(err, domain.ErrDiningTableUnavailable) {
		t.Fatalf("meja merchant lain harus ErrDiningTableUnavailable, dapat %v", err)
	}
	inactive := base
	inactive.TableID = "table-off"
	if _, err := svc.CreateReservation(context.Background(), "cust-1", inactive); !errors.Is(err, domain.ErrDiningTableUnavailable) {
		t.Fatalf("meja nonaktif harus ErrDiningTableUnavailable, dapat %v", err)
	}
	offGrid := base
	offGrid.SlotStart = slot.Add(7 * time.Minute)
	if _, err := svc.CreateReservation(context.Background(), "cust-1", offGrid); !errors.Is(err, domain.ErrOutsideBookingWindow) {
		t.Fatalf("slot di luar grid harus ErrOutsideBookingWindow, dapat %v", err)
	}
	tooMany := base
	tooMany.PartySize = 5
	if _, err := svc.CreateReservation(context.Background(), "cust-1", tooMany); !errors.Is(err, domain.ErrPartySizeExceeded) {
		t.Fatalf("party di atas kapasitas harus ErrPartySizeExceeded, dapat %v", err)
	}

	created, err := svc.CreateReservation(context.Background(), "  cust-1  ", base)
	if err != nil {
		t.Fatalf("booking valid harus lolos, dapat %v", err)
	}
	if created == nil || repo.created == nil {
		t.Fatal("reservasi harus tersimpan")
	}
	if repo.created.CustomerID != "cust-1" {
		t.Errorf("customer id harus di-trim, dapat %q", repo.created.CustomerID)
	}
	if repo.created.Status != domain.ReservationStatusConfirmed {
		t.Errorf("status awal harus confirmed, dapat %q", repo.created.Status)
	}
	if !repo.created.SlotEnd.Equal(slot.Add(30 * time.Minute)) {
		t.Errorf("slot_end harus slot_start + slot minutes, dapat %s", repo.created.SlotEnd)
	}
}

func TestAvailabilityMarksBookedSlotsAndSkipsInactiveTables(t *testing.T) {
	loc := jakarta(t)
	repo := newFakeReservationRepo()
	repo.tables["table-1"] = diningTable("table-1", "m-1", "b-1", 4, true)
	repo.tables["table-off"] = diningTable("table-off", "m-1", "b-1", 4, false)
	day := time.Now().In(loc).AddDate(0, 0, 1)
	repo.booked[domain.BookedSlotKey("table-1", time.Date(day.Year(), day.Month(), day.Day(), 18, 0, 0, 0, loc))] = true
	svc, _ := newReservationTestService(t, repo, map[string]interface{}{
		domain.DiningConfigKeyOpenHour:  10,
		domain.DiningConfigKeyCloseHour: 22,
	})

	availability, err := svc.Availability(context.Background(), "m-1", "b-1", day.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("availability harus berhasil, dapat %v", err)
	}
	if len(availability.Tables) != 1 {
		t.Fatalf("meja nonaktif harus dilewati, dapat %d meja", len(availability.Tables))
	}
	if availability.Tables[0].Table.ID != "table-1" {
		t.Fatalf("meja yang tersisa harus table-1, dapat %s", availability.Tables[0].Table.ID)
	}
	seenBooked := false
	for _, slot := range availability.Tables[0].Slots {
		if slot.Start.Equal(time.Date(day.Year(), day.Month(), day.Day(), 18, 0, 0, 0, loc)) {
			seenBooked = true
			if slot.Available {
				t.Error("slot yang sudah dibooking harus Available=false")
			}
		}
	}
	if !seenBooked {
		t.Fatal("slot 18:00 harus ada di availability")
	}
}

func TestCancelAndNoShowEnforceOwnershipAndWindows(t *testing.T) {
	loc := jakarta(t)
	repo := newFakeReservationRepo()
	repo.tables["table-1"] = diningTable("table-1", "m-1", "b-1", 4, true)
	slot := time.Now().In(loc).Add(3 * time.Hour).Truncate(30 * time.Minute)
	repo.reservations["res-1"] = activeReservation("res-1", "cust-1", "m-1", "table-1", slot)
	svc, _ := newReservationTestService(t, repo, map[string]interface{}{
		domain.DiningConfigKeyCancelWindowMinute: 120,
		domain.DiningConfigKeyNoShowGraceMinutes: 15,
	})

	if _, err := svc.CancelReservation(context.Background(), "cust-2", "res-1", ""); !errors.Is(err, domain.ErrReservationNotFound) {
		t.Fatalf("customer lain harus ErrReservationNotFound, dapat %v", err)
	}
	cancelled, err := svc.CancelReservation(context.Background(), "cust-1", "res-1", "")
	if err != nil {
		t.Fatalf("batal di luar batas waktu harus lolos, dapat %v", err)
	}
	if cancelled.Status != domain.ReservationStatusCancelled || cancelled.CancelReason == nil || *cancelled.CancelReason == "" {
		t.Fatalf("pembatalan harus menyimpan status dan alasan, dapat %+v", cancelled)
	}

	repo.reservations["res-2"] = activeReservation("res-2", "cust-1", "m-1", "table-1", time.Now().In(loc).Add(30*time.Minute))
	if _, err := svc.CancelReservation(context.Background(), "cust-1", "res-2", "berubah pikiran"); !errors.Is(err, domain.ErrCancelWindowClosed) {
		t.Fatalf("batal di dalam batas waktu harus ErrCancelWindowClosed, dapat %v", err)
	}

	if _, err := svc.MarkNoShow(context.Background(), "m-2", "res-2", ""); !errors.Is(err, domain.ErrReservationNotFound) {
		t.Fatalf("merchant lain harus ErrReservationNotFound, dapat %v", err)
	}
	if _, err := svc.MarkNoShow(context.Background(), "m-1", "res-2", ""); !errors.Is(err, domain.ErrNoShowTooEarly) {
		t.Fatalf("no-show sebelum tenggang harus ErrNoShowTooEarly, dapat %v", err)
	}

	repo.reservations["res-3"] = activeReservation("res-3", "cust-1", "m-1", "table-1", time.Now().In(loc).Add(-time.Hour))
	noShow, err := svc.MarkNoShow(context.Background(), "m-1", "res-3", "")
	if err != nil {
		t.Fatalf("no-show setelah tenggang harus lolos, dapat %v", err)
	}
	if noShow.Status != domain.ReservationStatusNoShow || noShow.NoShowReason == nil {
		t.Fatalf("no-show harus menyimpan status dan alasan, dapat %+v", noShow)
	}
}

func TestCreateDineInOrderGuards(t *testing.T) {
	loc := jakarta(t)
	repo := newFakeReservationRepo()
	repo.tables["table-1"] = diningTable("table-1", "m-1", "b-1", 4, true)
	slot := time.Now().In(loc).Add(2 * time.Hour).Truncate(30 * time.Minute)
	repo.reservations["res-1"] = activeReservation("res-1", "cust-1", "m-1", "table-1", slot)
	repo.reservations["res-done"] = activeReservation("res-done", "cust-1", "m-1", "table-1", slot)
	repo.reservations["res-done"].Status = domain.ReservationStatusCancelled
	repo.reservations["res-linked"] = activeReservation("res-linked", "cust-1", "m-1", "table-1", slot)
	linked := "order-old"
	repo.reservations["res-linked"].OrderID = &linked
	svc, _ := newReservationTestService(t, repo, nil)
	ctx := context.Background()

	if _, err := svc.CreateDineInOrder(ctx, "cust-2", "res-1"); !errors.Is(err, domain.ErrReservationNotFound) {
		t.Fatalf("reservasi customer lain harus ErrReservationNotFound, dapat %v", err)
	}
	if _, err := svc.CreateDineInOrder(ctx, "cust-1", "res-done"); !errors.Is(err, domain.ErrReservationInvalidState) {
		t.Fatalf("reservasi tidak aktif harus ErrReservationInvalidState, dapat %v", err)
	}
	if _, err := svc.CreateDineInOrder(ctx, "cust-1", "res-linked"); !errors.Is(err, domain.ErrReservationInvalidState) {
		t.Fatalf("reservasi yang sudah punya order harus ErrReservationInvalidState, dapat %v", err)
	}
}

func TestCreateDineInOrderPersistsCanonicalOrder(t *testing.T) {
	loc := jakarta(t)
	repo := newFakeReservationRepo()
	repo.tables["table-1"] = diningTable("table-1", "m-1", "b-1", 4, true)
	slot := time.Now().In(loc).Add(2 * time.Hour).Truncate(30 * time.Minute)
	repo.reservations["res-1"] = activeReservation("res-1", "cust-1", "m-1", "table-1", slot)
	svc, orderRepo := newReservationTestService(t, repo, nil)

	order, err := svc.CreateDineInOrder(context.Background(), "cust-1", "res-1")
	if err != nil {
		t.Fatalf("order dine-in harus dibuat, dapat %v", err)
	}
	if orderRepo.captured == nil || orderRepo.captured.ID != order.ID {
		t.Fatal("order harus tersimpan lewat order repository")
	}
	if order.ServiceCategory != domain.CanonicalDineIn || order.ServiceSubType != "dine_in" {
		t.Errorf("kategori/subtipe harus dine_in, dapat %q/%q", order.ServiceCategory, order.ServiceSubType)
	}
	if order.Status != domain.StatusPending {
		t.Errorf("order dine-in harus berstatus pending, dapat %q", order.Status)
	}
	if order.MerchantID == nil || *order.MerchantID != "m-1" {
		t.Errorf("merchant id harus terisi, dapat %v", order.MerchantID)
	}
	if order.ServiceMetadata.DineIn == nil {
		t.Fatal("service metadata dine-in harus terisi")
	}
	if order.ServiceMetadata.DineIn.ReservationID != "res-1" || order.ServiceMetadata.DineIn.TableCode != "T-table-1" {
		t.Errorf("metadata dine-in salah: %+v", order.ServiceMetadata.DineIn)
	}
	if repo.attachedWith != "res-1|"+order.ID {
		t.Errorf("reservasi harus di-link ke order, dapat %q", repo.attachedWith)
	}
}

// recNotif merekam pesan yang dikirim ke pelanggan. stubNotification bawaan
// mengembalikan nil tanpa menyimpan apa pun, sehingga selama ini kebenaran jam
// di notifikasi reservasi tidak pernah diperiksa satu test pun.
type recNotif struct {
	stubNotification
	messages []string
}

func (r *recNotif) Send(_ context.Context, req domain.NotificationRequest) error {
	r.messages = append(r.messages, req.Message)
	return nil
}

// TestCreateDineInOrderNotificationUsesMerchantTimezone mengunci kebijakan
// "business logic memakai IANA timezone entitas, bukan Jakarta global".
//
// Slot 2027-04-01 23:30 WITA adalah 2027-04-01 22:30 WIB dan 15:30 UTC. Kalau
// notifikasi diformat dengan zona global Jakarta, pelanggan Makassar menerima
// jam yang meleset satu jam untuk jam kedatangan yang ia pilih sendiri.
func TestCreateDineInOrderNotificationUsesMerchantTimezone(t *testing.T) {
	wita, err := time.LoadLocation("Asia/Makassar")
	if err != nil {
		t.Fatalf("load Asia/Makassar: %v", err)
	}
	repo := newFakeReservationRepo()
	repo.tables["table-1"] = diningTable("table-1", "m-1", "b-1", 4, true)
	slot := time.Date(2027, 4, 1, 23, 30, 0, 0, wita)
	repo.reservations["res-1"] = activeReservation("res-1", "cust-1", "m-1", "table-1", slot)

	foodRepo := &clFoodRepo{merchant: &domain.FoodMerchantInfo{
		ID: "m-1", Name: "Dine Test", Address: "Jl Dine", Lat: -6.2, Lng: 106.8,
		OperatingTimezone: "Asia/Makassar",
	}}
	notifier := &recNotif{}
	svc := service.NewOrderService(
		&clOrderRepo{}, &stubEventRepo{}, &clRedisRepo{MockRedisRepo: &MockRedisRepo{}},
		&MockPricingRepo{Config: &domain.PricingConfig{}}, &stubRelay{}, &stubEventBus{},
		&stubQueue{}, &stubFlags{}, notifier, &MockConfigRepo{Configs: nil},
		&stubLedger{}, &stubTax{},
	)
	svc.SetFoodRepository(foodRepo)
	configurable, ok := svc.(interface {
		SetReservationRepository(domain.ReservationRepository)
	})
	if !ok {
		t.Fatal("order service does not expose SetReservationRepository")
	}
	configurable.SetReservationRepository(repo)
	reservationSvc, ok := svc.(domain.ReservationService)
	if !ok {
		t.Fatal("order service does not implement domain.ReservationService")
	}

	if _, err := reservationSvc.CreateDineInOrder(context.Background(), "cust-1", "res-1"); err != nil {
		t.Fatalf("order dine-in harus dibuat, dapat %v", err)
	}
	if len(notifier.messages) != 1 {
		t.Fatalf("harus ada satu notifikasi, dapat %d: %v", len(notifier.messages), notifier.messages)
	}
	got := notifier.messages[0]
	if !strings.Contains(got, "01 Apr 23:30") {
		t.Fatalf("notifikasi harus memakai jam zona merchant (WITA = 23:30), dapat %q", got)
	}
}
