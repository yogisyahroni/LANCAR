package service_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/handler"
	"tembus/order-service/internal/repository"
	"tembus/order-service/internal/service"
	"tembus/pkg/actors"
)

// Skenario level 3: serah terima merchant-kurir untuk order food, lalu dua
// webhook food-settlement identik tiba bersamaan. Kurir dan platform menulis
// transisi nyata; hanya satu settlement, satu jurnal holding, dan satu
// notifikasi merchant yang boleh lahir.

func postFoodSettlement(client *http.Client, baseURL, apiKey, orderID string) (int, error) {
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/internal/orders/food-settlement",
		strings.NewReader(`{"order_id":"`+orderID+`"}`))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("X-Internal-Api-Key", apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func TestMerchantCourierHandoffDuplicateWebhookScenario(t *testing.T) {
	s := actors.NewSchema(t, "TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL", handoffScenarioDDL()...)
	customer := actors.NewActor("customer")
	courier := actors.NewActor("courier")
	merchant := actors.NewActor("merchant")
	orderID := actors.NewUUID()

	s.Exec(`INSERT INTO orders (id, customer_id, merchant_id, status, service_category, model,
		service_sub_type, platform_fee_idr, pickup_location, dropoff_location,
		pricing_snapshot, settlement_snapshot, base_price_minor, total_price_minor,
		base_price_idr, total_price_idr)
		VALUES ($1, $2, $3, 'accepted', 'food', 'food', 'food_delivery', 20000,
		public.ST_GeogFromText('POINT(106.8 -6.2)'), public.ST_GeogFromText('POINT(106.81 -6.21)'),
		'{"merchant_promo_discount_idr":0}'::jsonb, '{}'::jsonb,
		10000, 10000, 10000, 10000)`, orderID, customer.ID, merchant.ID)
	s.Exec(`INSERT INTO order_legs (id, order_id, leg_number, courier_id, status, assigned_at)
		VALUES ($1, $2, 1, $3, 'assigned', NOW())`, actors.NewUUID(), orderID, courier.ID)
	s.Exec(`INSERT INTO food_order_items (order_id, menu_item_id, item_name, item_price, quantity, subtotal)
		VALUES ($1, $2, 'Synthetic item A', 40000, 1, 40000),
		       ($1, $3, 'Synthetic item B', 30000, 2, 60000)`,
		orderID, actors.NewUUID(), actors.NewUUID())

	baseRepo := repository.NewPostgresRepository(s.DB, s.DB, nil)
	repo := &handoffScenarioRepo{OrderRepository: baseRepo, transition: baseRepo, db: s.DB}
	notify := newHandoffScenarioNotify()
	bus := &raceScenarioBus{}
	config := &MockConfigRepo{Configs: map[string]interface{}{
		"proof_geofence_mode":     "enforce",
		"proof_geofence_radius_m": 100,
	}}
	orderSvc := service.NewOrderService(repo, nil, nil, nil, nil, bus, nil, nil, notify, config, nil, nil)

	ctx := context.Background()
	if err := orderSvc.ScanPackage(ctx, courier.ID, &domain.PackageScan{
		OrderID: orderID, ScanType: "pickup", Latitude: -6.2, Longitude: 106.8,
	}); err != nil {
		t.Fatalf("pickup scan failed: %v", err)
	}
	if err := orderSvc.UpdateStatus(ctx, orderID, domain.StatusDelivering); err != nil {
		t.Fatalf("delivering transition failed: %v", err)
	}
	photoURL := "https://example.test/wp30/pod.jpg"
	if err := orderSvc.ScanPackage(ctx, courier.ID, &domain.PackageScan{
		OrderID: orderID, ScanType: "delivered", Latitude: -6.21, Longitude: 106.81, PhotoURL: &photoURL,
	}); err != nil {
		t.Fatalf("delivered scan failed: %v", err)
	}

	if got := s.String(`SELECT status FROM orders WHERE id = $1`, orderID); got != "delivered" {
		t.Fatalf("order status = %q, want delivered", got)
	}
	if got := s.Int(`SELECT state_version FROM orders WHERE id = $1`, orderID); got != 4 {
		t.Fatalf("state_version = %d, want 4", got)
	}
	if got := s.String(`SELECT status FROM order_legs WHERE order_id = $1 AND leg_number = 1`, orderID); got != "delivered" {
		t.Fatalf("leg status = %q, want delivered", got)
	}
	for _, edge := range []struct{ from, to, role string }{
		{"accepted", "picked_up", "courier"},
		{"picked_up", "delivering", "platform"},
		{"delivering", "delivered", "courier"},
	} {
		if got := s.Int(`SELECT COUNT(*) FROM order_events WHERE order_id = $1
			AND event_type = 'order.transition' AND from_status = $2 AND to_status = $3 AND actor_role = $4`,
			orderID, edge.from, edge.to, edge.role); got != 1 {
			t.Fatalf("transition %s->%s by %s = %d, want 1", edge.from, edge.to, edge.role, got)
		}
	}
	if got := s.Int(`SELECT COUNT(*) FROM order_events WHERE order_id = $1 AND actor_id = $2
		AND to_status IN ('picked_up', 'delivered')`, orderID, courier.ID); got != 2 {
		t.Fatalf("courier-attributed events = %d, want 2", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM package_scans WHERE order_id = $1 AND scanned_by = $2`, orderID, courier.ID); got != 2 {
		t.Fatalf("package scans by courier = %d, want 2 (pickup + delivered)", got)
	}
	if got := s.String(`SELECT photo_url FROM package_scans WHERE order_id = $1 AND scan_type = 'delivered'`, orderID); got != photoURL {
		t.Fatalf("delivered photo_url = %q, want %q", got, photoURL)
	}
	if bus.published != 3 {
		t.Fatalf("order bus publishes = %d, want 3 (pickup + delivering + delivered)", bus.published)
	}

	const internalKey = "testkey"
	t.Setenv("INTERNAL_API_KEY", internalKey)
	settlementBase := repository.NewMerchantSettlementRepository(s.DB)
	settlementRepo := newHandoffScenarioSettlementRepo(settlementBase)
	ledgerRepo := repository.NewPostgresLedgerRepository(s.DB)
	settlementSvc := service.NewMerchantSettlementService(settlementRepo, config, notify, nil, ledgerRepo, nil)
	webhook := handler.NewDeliveryWebhookHandler(settlementSvc, nil)
	server := httptest.NewServer(http.HandlerFunc(webhook.HandleFoodSettlement))
	defer server.Close()

	status, err := postFoodSettlement(server.Client(), server.URL, "", orderID)
	if err != nil || status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated webhook = status %d err %v, want 401", status, err)
	}
	if got := s.Int(`SELECT COUNT(*) FROM merchant_settlements`); got != 0 {
		t.Fatalf("settlement created before duplicate race = %d, want 0", got)
	}

	start := make(chan struct{})
	type response struct {
		status int
		err    error
	}
	results := make(chan response, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			status, err := postFoodSettlement(server.Client(), server.URL, internalKey, orderID)
			results <- response{status: status, err: err}
		}()
	}
	close(start)
	for i := 0; i < 2; i++ {
		result := <-results
		if result.err != nil {
			t.Fatalf("webhook request failed: %v", result.err)
		}
		if result.status != http.StatusOK {
			t.Fatalf("webhook status = %d, want 200", result.status)
		}
	}

	merchantNotify := notify.waitMerchantSettlement(t, time.After(5*time.Second))
	if got := s.Int(`SELECT COUNT(*) FROM merchant_settlements WHERE order_id = $1`, orderID); got != 1 {
		t.Fatalf("settlement rows = %d, want 1", got)
	}
	settlementID := s.String(`SELECT id::text FROM merchant_settlements WHERE order_id = $1`, orderID)
	if got := s.String(`SELECT idempotency_key FROM merchant_settlements WHERE id = $1`, settlementID); got != "settle-order-"+orderID {
		t.Fatalf("settlement idempotency_key = %q, want settle-order-%s", got, orderID)
	}
	if got := s.String(`SELECT status FROM merchant_settlements WHERE id = $1`, settlementID); got != "HOLDING" {
		t.Fatalf("settlement status = %q, want HOLDING", got)
	}
	if got := s.String(`SELECT currency_code FROM merchant_settlements WHERE id = $1`, settlementID); got != "IDR" {
		t.Fatalf("settlement currency = %q, want IDR", got)
	}
	amounts := []struct {
		name  string
		query string
		want  int64
	}{
		{"gross_item_price_idr", `SELECT gross_item_price_idr FROM merchant_settlements WHERE id = $1`, 100000},
		{"merchant_fee_idr", `SELECT merchant_fee_idr FROM merchant_settlements WHERE id = $1`, 20000},
		{"disbursement_fee_idr", `SELECT disbursement_fee_idr FROM merchant_settlements WHERE id = $1`, 4000},
		{"merchant_promo_discount_idr", `SELECT merchant_promo_discount_idr FROM merchant_settlements WHERE id = $1`, 0},
		{"net_payout_idr", `SELECT net_payout_idr FROM merchant_settlements WHERE id = $1`, 76000},
		{"net_payout_minor", `SELECT net_payout_minor FROM merchant_settlements WHERE id = $1`, 76000},
	}
	for _, amount := range amounts {
		if got := s.Int(amount.query, settlementID); got != amount.want {
			t.Fatalf("%s = %d, want %d", amount.name, got, amount.want)
		}
	}

	if got := s.Int(`SELECT COUNT(*) FROM ledger_journals`); got != 2 {
		t.Fatalf("ledger journals = %d, want 2 (delivery + holding)", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM ledger_journals WHERE BTRIM(idempotency_key) = ''`); got != 0 {
		t.Fatalf("journals with blank idempotency key = %d, want 0", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1
		AND journal_type = 'order_delivered' AND reference_id = $2`, "LEDGER-DELIVERED-"+orderID, orderID); got != 1 {
		t.Fatalf("delivery ledger journals = %d, want 1", got)
	}
	holdingKey := "SETTLEMENT-HOLDING-" + settlementID
	if got := s.Int(`SELECT COUNT(*) FROM ledger_journals WHERE idempotency_key = $1
		AND journal_type = 'SETTLEMENT' AND reference_type = 'MERCHANT_SETTLEMENT_HOLDING'
		AND reference_id = $2`, holdingKey, settlementID); got != 1 {
		t.Fatalf("holding ledger journals for %s = %d, want 1", holdingKey, got)
	}
	if got := s.String(`SELECT SUM(debit_minor)::text || ':' || SUM(credit_minor)::text
		FROM ledger_entries le JOIN ledger_journals lj ON lj.id = le.journal_id
		WHERE lj.journal_type = 'order_delivered'`); got != "18000:18000" {
		t.Fatalf("delivery ledger totals = %q, want 18000:18000", got)
	}
	if got := s.String(`SELECT SUM(debit_idr)::text || ':' || SUM(credit_idr)::text
		FROM ledger_entries le JOIN ledger_journals lj ON lj.id = le.journal_id
		WHERE lj.idempotency_key = $1`, holdingKey); got != "100000:100000" {
		t.Fatalf("holding ledger totals = %q, want 100000:100000", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM ledger_entries le JOIN ledger_journals lj ON lj.id = le.journal_id
		WHERE lj.idempotency_key = $1 AND le.account_name = '2102 - Merchant Compensation Payable'
		AND le.credit_idr = 76000`, holdingKey); got != 1 {
		t.Fatalf("holding net payout credit entries = %d, want 1", got)
	}

	if got := notify.count(func(req domain.NotificationRequest) bool {
		return req.Data["type"] == "package_scan" && req.UserID == customer.ID
	}); got != 2 {
		t.Fatalf("customer package_scan notifications = %d, want 2", got)
	}
	if merchantNotify.UserID != merchant.ID || merchantNotify.Data["settlement_id"] != settlementID ||
		merchantNotify.Data["order_id"] != orderID {
		t.Fatalf("merchant notification = %+v, want merchant %s settlement %s order %s",
			merchantNotify, merchant.ID, settlementID, orderID)
	}
	if got := notify.count(func(req domain.NotificationRequest) bool {
		return req.Data["type"] == "merchant_settlement_pending"
	}); got != 1 {
		t.Fatalf("merchant settlement notifications = %d, want 1", got)
	}

	// Retry serial setelah settlement ada harus 200 dan tidak menambah efek samping.
	status, err = postFoodSettlement(server.Client(), server.URL, internalKey, orderID)
	if err != nil || status != http.StatusOK {
		t.Fatalf("serial duplicate webhook = status %d err %v, want 200", status, err)
	}
	if got := s.Int(`SELECT COUNT(*) FROM merchant_settlements`); got != 1 {
		t.Fatalf("settlement rows after serial retry = %d, want 1", got)
	}
	if got := s.Int(`SELECT COUNT(*) FROM ledger_journals`); got != 2 {
		t.Fatalf("ledger journals after serial retry = %d, want 2", got)
	}
	if got := notify.count(func(req domain.NotificationRequest) bool {
		return req.Data["type"] == "merchant_settlement_pending"
	}); got != 1 {
		t.Fatalf("merchant settlement notifications after serial retry = %d, want 1", got)
	}
	if bus.published != 3 {
		t.Fatalf("order bus publishes after serial retry = %d, want 3", bus.published)
	}
}
