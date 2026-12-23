package service

import (
	"context"
	"fmt"
	"strings"
	"tembus/order-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

// PARITY-2026-009 - reservasi meja dine-in.
//
// Service ini hanya membaca aturan dari system_configs dan menyerahkan seluruh
// tulis ke ReservationRepository. Double booking ditolak oleh unique index
// Postgres, jadi tidak ada pengecekan "read then write" yang bisa balapan.

const diningDateLayout = "2006-01-02"

func (s *orderServiceImpl) SetReservationRepository(rr domain.ReservationRepository) {
	s.reservationRepo = rr
}

func (s *orderServiceImpl) diningConfigInt(ctx context.Context, key string, fallback int) int {
	if s.configRepo == nil {
		return fallback
	}
	return s.configRepo.GetIntConfig(ctx, key, fallback)
}

func (s *orderServiceImpl) reservationRules(ctx context.Context) domain.ReservationRules {
	return domain.NewReservationRules(
		s.diningConfigInt(ctx, domain.DiningConfigKeySlotMinutes, 30),
		s.diningConfigInt(ctx, domain.DiningConfigKeyMaxPartySize, 8),
		s.diningConfigInt(ctx, domain.DiningConfigKeyMaxAdvanceDays, 14),
		s.diningConfigInt(ctx, domain.DiningConfigKeyCancelWindowMinute, 120),
		s.diningConfigInt(ctx, domain.DiningConfigKeyNoShowGraceMinutes, 15),
		s.diningConfigInt(ctx, domain.DiningConfigKeyOpenHour, 10),
		s.diningConfigInt(ctx, domain.DiningConfigKeyCloseHour, 22),
	)
}

// merchantLocation memakai zona waktu operasional merchant supaya slot yang
// dilihat customer sama dengan jam dinding restoran, bukan jam server (UTC).
func (s *orderServiceImpl) merchantLocation(ctx context.Context, merchantID string) (*time.Location, error) {
	if s.foodRepo == nil {
		return nil, fmt.Errorf("food repository not wired")
	}
	merchant, err := s.foodRepo.GetFoodMerchant(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	return foodMerchantTimezone(merchant.OperatingTimezone), nil
}

func (s *orderServiceImpl) diningDay(day time.Time, loc *time.Location) time.Time {
	local := day.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

func (s *orderServiceImpl) Availability(ctx context.Context, merchantID, branchID, date string) (*domain.DiningAvailability, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	merchantID = strings.TrimSpace(merchantID)
	branchID = strings.TrimSpace(branchID)
	if merchantID == "" || branchID == "" {
		return nil, fmt.Errorf("%w: merchant dan branch wajib diisi", domain.ErrReservationInvalidInput)
	}
	loc, err := s.merchantLocation(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	day := s.diningDay(now, loc)
	if strings.TrimSpace(date) != "" {
		parsed, parseErr := time.ParseInLocation(diningDateLayout, strings.TrimSpace(date), loc)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: format tanggal harus YYYY-MM-DD", domain.ErrReservationInvalidInput)
		}
		day = parsed
	}
	rules := s.reservationRules(ctx)
	today := s.diningDay(now, loc)
	if day.Before(today) || day.After(today.AddDate(0, 0, rules.MaxAdvanceDays)) {
		return nil, fmt.Errorf("%w: tanggal reservasi maksimum %d hari ke depan", domain.ErrOutsideBookingWindow, rules.MaxAdvanceDays)
	}

	tables, err := s.reservationRepo.ListDiningTables(ctx, merchantID, branchID)
	if err != nil {
		return nil, err
	}
	booked, err := s.reservationRepo.BookedSlotKeys(ctx, branchID, day, day.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}

	availability := &domain.DiningAvailability{
		MerchantID: merchantID,
		BranchID:   branchID,
		Date:       day.Format(diningDateLayout),
		Tables:     make([]domain.DiningTableAvailability, 0, len(tables)),
	}
	for _, table := range tables {
		if !table.IsActive {
			continue
		}
		slots := rules.SlotsForDay(day, loc, now)
		for i := range slots {
			if booked[domain.BookedSlotKey(table.ID, slots[i].Start)] {
				slots[i].Available = false
			}
		}
		availability.Tables = append(availability.Tables, domain.DiningTableAvailability{
			Table: table,
			Slots: slots,
		})
	}
	return availability, nil
}

func (s *orderServiceImpl) CreateReservation(ctx context.Context, customerID string, req domain.CreateReservationRequest) (*domain.TableReservation, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	customerID = strings.TrimSpace(customerID)
	req.MerchantID = strings.TrimSpace(req.MerchantID)
	req.BranchID = strings.TrimSpace(req.BranchID)
	req.TableID = strings.TrimSpace(req.TableID)
	if customerID == "" || req.MerchantID == "" || req.BranchID == "" || req.TableID == "" {
		return nil, fmt.Errorf("%w: merchant, branch, meja, dan customer wajib diisi", domain.ErrReservationInvalidInput)
	}

	table, err := s.reservationRepo.GetDiningTable(ctx, req.TableID)
	if err != nil {
		return nil, err
	}
	// Meja harus milik merchant/branch yang disebut, supaya customer tidak
	// bisa memesan meja restoran lain lewat body request.
	if table.MerchantID != req.MerchantID || table.BranchID != req.BranchID {
		return nil, domain.ErrDiningTableUnavailable
	}
	if !table.IsActive {
		return nil, fmt.Errorf("%w: meja sedang tidak dipakai", domain.ErrDiningTableUnavailable)
	}

	loc, err := s.merchantLocation(ctx, req.MerchantID)
	if err != nil {
		return nil, err
	}
	rules := s.reservationRules(ctx)
	slotStart := req.SlotStart
	now := time.Now()
	if !rules.IsSlotStart(slotStart, loc) {
		return nil, fmt.Errorf("%w: slot harus mengikuti grid %d menit di jam operasional", domain.ErrOutsideBookingWindow, rules.SlotMinutes)
	}
	if err := rules.ValidateBooking(now, slotStart, req.PartySize, table.Capacity); err != nil {
		return nil, err
	}

	created, err := s.reservationRepo.CreateReservation(ctx, domain.TableReservation{
		MerchantID: req.MerchantID,
		BranchID:   req.BranchID,
		TableID:    table.ID,
		CustomerID: customerID,
		SlotStart:  slotStart,
		SlotEnd:    slotStart.Add(time.Duration(rules.SlotMinutes) * time.Minute),
		PartySize:  req.PartySize,
		Status:     domain.ReservationStatusConfirmed,
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *orderServiceImpl) CancelReservation(ctx context.Context, customerID, reservationID, reason string) (*domain.TableReservation, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	reservation, err := s.reservationRepo.GetReservation(ctx, reservationID)
	if err != nil {
		return nil, err
	}
	if reservation.CustomerID != strings.TrimSpace(customerID) {
		// Jangan bocorkan keberadaan reservasi milik customer lain.
		return nil, domain.ErrReservationNotFound
	}
	now := time.Now()
	if err := s.reservationRules(ctx).ValidateCancel(now, reservation.SlotStart); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "dibatalkan customer"
	}
	return s.reservationRepo.SetReservationStatus(ctx, reservation.ID, domain.ReservationStatusCancelled, now, reason)
}

func (s *orderServiceImpl) MarkNoShow(ctx context.Context, merchantID, reservationID, reason string) (*domain.TableReservation, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	reservation, err := s.reservationRepo.GetReservation(ctx, reservationID)
	if err != nil {
		return nil, err
	}
	if reservation.MerchantID != strings.TrimSpace(merchantID) {
		return nil, domain.ErrReservationNotFound
	}
	now := time.Now()
	if err := s.reservationRules(ctx).ValidateNoShow(now, reservation.SlotStart); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "customer tidak hadir"
	}
	return s.reservationRepo.SetReservationStatus(ctx, reservation.ID, domain.ReservationStatusNoShow, now, reason)
}

func (s *orderServiceImpl) ListCustomerReservations(ctx context.Context, customerID string) ([]domain.TableReservation, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	return s.reservationRepo.ListCustomerReservations(ctx, strings.TrimSpace(customerID))
}

func (s *orderServiceImpl) ListBranchReservations(ctx context.Context, merchantID, branchID, date string) ([]domain.TableReservation, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	branchID = strings.TrimSpace(branchID)
	if branchID == "" {
		return nil, fmt.Errorf("%w: branch wajib diisi", domain.ErrReservationInvalidInput)
	}
	loc, err := s.merchantLocation(ctx, strings.TrimSpace(merchantID))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	day := s.diningDay(now, loc)
	if strings.TrimSpace(date) != "" {
		parsed, parseErr := time.ParseInLocation(diningDateLayout, strings.TrimSpace(date), loc)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: format tanggal harus YYYY-MM-DD", domain.ErrReservationInvalidInput)
		}
		day = parsed
	}
	return s.reservationRepo.ListReservations(ctx, branchID, day, day.AddDate(0, 0, 1))
}

func (s *orderServiceImpl) ListDiningTables(ctx context.Context, merchantID, branchID string) ([]domain.DiningTable, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	merchantID = strings.TrimSpace(merchantID)
	branchID = strings.TrimSpace(branchID)
	if merchantID == "" || branchID == "" {
		return nil, fmt.Errorf("%w: merchant dan branch wajib diisi", domain.ErrReservationInvalidInput)
	}
	return s.reservationRepo.ListDiningTables(ctx, merchantID, branchID)
}

func (s *orderServiceImpl) CreateDiningTable(ctx context.Context, req domain.CreateDiningTableRequest) (*domain.DiningTable, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	req.MerchantID = strings.TrimSpace(req.MerchantID)
	req.BranchID = strings.TrimSpace(req.BranchID)
	req.TableCode = strings.TrimSpace(req.TableCode)
	if req.MerchantID == "" || req.BranchID == "" || req.TableCode == "" || req.Capacity <= 0 {
		return nil, fmt.Errorf("%w: kode meja dan kapasitas (>0) wajib diisi", domain.ErrReservationInvalidInput)
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	return s.reservationRepo.CreateDiningTable(ctx, domain.DiningTable{
		MerchantID: req.MerchantID,
		BranchID:   req.BranchID,
		TableCode:  req.TableCode,
		Capacity:   req.Capacity,
		IsActive:   isActive,
	})
}

func (s *orderServiceImpl) UpdateDiningTable(ctx context.Context, merchantID, tableID string, req domain.UpdateDiningTableRequest) (*domain.DiningTable, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	existing, err := s.reservationRepo.GetDiningTable(ctx, tableID)
	if err != nil {
		return nil, err
	}
	if existing.MerchantID != strings.TrimSpace(merchantID) {
		return nil, domain.ErrDiningTableUnavailable
	}
	table := *existing
	if code := strings.TrimSpace(req.TableCode); code != "" {
		table.TableCode = code
	}
	if req.Capacity > 0 {
		table.Capacity = req.Capacity
	}
	if req.IsActive != nil {
		table.IsActive = *req.IsActive
	}
	if table.Capacity <= 0 || strings.TrimSpace(table.TableCode) == "" {
		return nil, fmt.Errorf("%w: kode meja dan kapasitas (>0) wajib diisi", domain.ErrReservationInvalidInput)
	}
	return s.reservationRepo.UpdateDiningTable(ctx, table)
}

// CreateDineInOrder membuat order dine-in dari reservasi yang masih confirmed.
// Order memakai status pending (bukan pending_payment) karena pembayaran
// dilakukan di restoran, sehingga tidak ada worker pembayaran/kurir yang
// menyentuhnya. Link balik disimpan di table_reservations.order_id.
func (s *orderServiceImpl) CreateDineInOrder(ctx context.Context, customerID, reservationID string) (*domain.Order, error) {
	if s.reservationRepo == nil {
		return nil, fmt.Errorf("reservation repository not wired")
	}
	if s.foodRepo == nil {
		return nil, fmt.Errorf("food repository not wired")
	}
	reservation, err := s.reservationRepo.GetReservation(ctx, reservationID)
	if err != nil {
		return nil, err
	}
	if reservation.CustomerID != strings.TrimSpace(customerID) {
		return nil, domain.ErrReservationNotFound
	}
	if !domain.ReservationIsActive(reservation.Status) {
		return nil, fmt.Errorf("%w: reservasi sudah tidak aktif", domain.ErrReservationInvalidState)
	}
	if reservation.OrderID != nil && *reservation.OrderID != "" {
		return nil, fmt.Errorf("%w: reservasi sudah punya order", domain.ErrReservationInvalidState)
	}
	table, err := s.reservationRepo.GetDiningTable(ctx, reservation.TableID)
	if err != nil {
		return nil, err
	}
	merchant, err := s.foodRepo.GetFoodMerchant(ctx, reservation.MerchantID)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	orderID := uuid.New().String()
	orderNum := fmt.Sprintf("TMBS%s", strings.ToUpper(uuid.New().String()[:6]))
	merchantID := merchant.ID
	branchID := reservation.BranchID
	order := &domain.Order{
		ID:              orderID,
		OrderNumber:     orderNum,
		CustomerID:      customerID,
		Model:           "p2p",
		Status:          domain.StatusPending,
		PickupAddress:   merchant.Address,
		PickupLat:       merchant.Lat,
		PickupLng:       merchant.Lng,
		DropoffAddress:  merchant.Address,
		DropoffLat:      merchant.Lat,
		DropoffLng:      merchant.Lng,
		ItemDescription: fmt.Sprintf("Dine-in meja %s untuk %d tamu", table.TableCode, reservation.PartySize),
		Currency:        "IDR",
		HandoverToken:   uuid.New().String(),
		ServiceSubType:  "dine_in",
		ServiceCategory: domain.CanonicalDineIn,
		MerchantID:      &merchantID,
		BranchID:        &branchID,
		ServiceMetadata: domain.OrderServiceMetadata{
			DineIn: &domain.DineInFacts{
				ReservationID: reservation.ID,
				TableID:       table.ID,
				TableCode:     table.TableCode,
				PartySize:     reservation.PartySize,
				SlotStart:     reservation.SlotStart.Format(time.RFC3339),
				SlotEnd:       reservation.SlotEnd.Format(time.RFC3339),
			},
		},
		CorrelationID: uuid.New().String(),
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	riskDecision, riskErr := s.evaluateRiskCheckpointForMarket(ctx, domain.RiskOperationFoodOrderCreate, order, "", customerID, "dine-in-order-create:"+order.ID, nil)
	if err := riskCheckpointError(riskDecision, riskErr); err != nil {
		return nil, err
	}

	if err := s.orderRepo.Create(ctx, order); err != nil {
		return nil, err
	}
	if err := s.reservationRepo.AttachReservationOrder(ctx, reservation.ID, order.ID); err != nil {
		return nil, fmt.Errorf("link dine-in order %s ke reservasi: %w", order.ID, err)
	}

	event := domain.OrderEvent{
		OrderID:   order.ID,
		UserID:    order.CustomerID,
		Status:    order.Status,
		Message:   "Dine-in order created",
		CreatedAt: now,
	}
	saveOrderEvent(ctx, s.eventRepo, event)
	publishOrderEventBus(ctx, s.eventBus, "order.updates", event)

	if s.notificationSvc != nil {
		// Jam kedatangan diformat di zona merchant, bukan zona global Jakarta.
		// Slot 23:30 di Makassar adalah 22:30 WIB; memakai Jakarta membuat
		// pelanggan WITA/WIT menerima jam yang bukan jam yang ia pilih.
		notificationLocation := platformDefaultLocation()
		if merchant != nil {
			notificationLocation = foodMerchantTimezone(merchant.OperatingTimezone)
		}
		_ = s.notificationSvc.Send(ctx, domain.NotificationRequest{
			UserID:  customerID,
			Title:   "Reservasi dikonfirmasi",
			Message: fmt.Sprintf("Meja %s untuk %d tamu pada %s", table.TableCode, reservation.PartySize, reservation.SlotStart.In(notificationLocation).Format("02 Jan 15:04")),
		})
	}
	return order, nil
}
