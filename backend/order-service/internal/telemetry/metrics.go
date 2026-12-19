package telemetry

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Metrics exposes the counters the load test needs to prove the quote cache
// works, plus the SLA on-time snapshot published by the SLA worker.
// Hand-rolled on purpose: the rest of this service has no Prometheus client
// dependency and the exposition format is a handful of lines.
type Metrics struct {
	quoteCacheHits      atomic.Int64
	quoteCacheMisses    atomic.Int64
	quoteCacheCoalesced atomic.Int64
	quoteCacheErrors    atomic.Int64
	quoteCacheWarms     atomic.Int64

	dispatchAvailabilityErrors       atomic.Int64
	dispatchAvailabilityMissingState atomic.Int64

	// RH-008 shadow mode. These exist so the rollout question ("would the new
	// settlement have paid the same?") is answerable from a dashboard instead
	// of a SQL session on the shadow table.
	shadowRecordsWritten  atomic.Int64
	shadowRecordsFailed   atomic.Int64
	shadowRecordsMismatch atomic.Int64
	shadowPayoutDeltaAbs  atomic.Int64

	// RH-034 ride operations. Read by the tembus-ride-operations alert group
	// in observability/slo.yaml; every one has a runbook section in
	// docs/runbooks/ride-hailing.md.
	rideNoCourierFound     atomic.Int64
	rideBoardingPINInvalid atomic.Int64
	rideBoardingPINLocked  atomic.Int64
	promoBudgetIDR         atomic.Int64
	promoBudgetUsedIDR     atomic.Int64

	// RH-016 butir 2. Sebelum ini satu-satunya jejak subsidi yang ditahan
	// adalah log.Printf di ride_dispatch_service.go, sehingga pertanyaan
	// "berapa subsidi yang ditahan hari ini" hanya bisa dijawab dengan grep
	// di mesin. Per sinyal dipisah karena angka agregat tidak memberi tahu
	// apakah hold berasal dari GPS, dari pengulangan trip pendek, atau dari
	// panen insentif jemput.
	rideIncentiveHolds     atomic.Int64
	rideIncentiveHeldIDR   atomic.Int64
	rideIncentiveHoldMu    sync.Mutex
	rideIncentiveHoldStats map[string]int64

	// RH-017 butir 3. Antrean banding abuse bersifat GAUGE, bukan counter:
	// nilainya naik-turun mengikuti keadaan antrean, dan yang ingin diketahui
	// operator adalah "berapa yang menunggu SEKARANG", bukan berapa yang pernah
	// masuk. Tiga sinyal dipisah karena masing-masing menuntut tindakan berbeda:
	// jumlah terbuka menyatakan beban kerja, umur tertua menyatakan apakah ada
	// yang menua tanpa keputusan, dan mendekati SLA menyatakan mendesaknya.
	//
	// Sebelum ini antrean banding tidak punya sinyal apa pun: sebuah banding
	// yang tidak dijawab hanya diam sampai lewat tenggat L7, dan tidak ada
	// angka di mana pun yang membuat seseorang menyadarinya.
	rideAppealQueueOpen      atomic.Int64
	rideAppealQueueOldestHrs atomic.Int64
	rideAppealQueueNearSLA   atomic.Int64

	slaMu          sync.RWMutex
	slaSamples     []SLASample
	slaBreaches    map[string]int64
	slaRefreshedAt atomic.Int64
}

// SLASample is one zone/courier on-time bucket published by the SLA worker.
type SLASample struct {
	ZoneID    string
	CourierID string
	Completed int64
	OnTime    int64
}

var defaultMetrics = &Metrics{
	slaBreaches:            map[string]int64{},
	rideIncentiveHoldStats: map[string]int64{},
}

func Default() *Metrics { return defaultMetrics }

// RecordShadowRecord counts one shadow row that reached the table.
func (m *Metrics) RecordShadowRecord() { m.shadowRecordsWritten.Add(1) }

// RecordShadowFailure counts a shadow run that could not be written or
// computed. It is a soft signal, never an alert on the order path: shadow is
// diagnostic and must not page anyone at 3am for a diagnostic.
func (m *Metrics) RecordShadowFailure() { m.shadowRecordsFailed.Add(1) }

// RecordShadowMismatch counts a comparison whose deltas were non-zero. The
// absolute payout delta is accumulated too, so a dashboard can tell "10 offers
// off by Rp100" from "1 offer off by Rp50.000".
func (m *Metrics) RecordShadowMismatch(payoutDeltaIDR int64) {
	m.shadowRecordsMismatch.Add(1)
	delta := payoutDeltaIDR
	if delta < 0 {
		delta = -delta
	}
	m.shadowPayoutDeltaAbs.Add(delta)
}

func (m *Metrics) RecordQuoteCacheHit()       { m.quoteCacheHits.Add(1) }
func (m *Metrics) RecordQuoteCacheMiss()      { m.quoteCacheMisses.Add(1) }
func (m *Metrics) RecordQuoteCacheCoalesced() { m.quoteCacheCoalesced.Add(1) }
func (m *Metrics) RecordQuoteCacheError()     { m.quoteCacheErrors.Add(1) }
func (m *Metrics) RecordQuoteCacheWarm()      { m.quoteCacheWarms.Add(1) }

// RecordDispatchAvailabilityError counts a courier excluded from dispatch
// because the availability state read failed. Dispatch is fail-closed.
func (m *Metrics) RecordDispatchAvailabilityError() { m.dispatchAvailabilityErrors.Add(1) }

// RecordDispatchAvailabilityMissingState counts a courier excluded from
// dispatch because it has no availability state row (never declared presence).
func (m *Metrics) RecordDispatchAvailabilityMissingState() { m.dispatchAvailabilityMissingState.Add(1) }

// RecordRideNoCourierFound counts one ride order that reached
// no_courier_found after its search timeout, whether from the monitor worker
// or the dispatch path. The counter is a proxy for unmet demand.
func (m *Metrics) RecordRideNoCourierFound() { m.rideNoCourierFound.Add(1) }

// RecordBoardingPINInvalid counts a wrong boarding PIN that did not lock the
// order yet. A steady trickle may be fat fingers; a spike is fraud or a
// broken client.
func (m *Metrics) RecordBoardingPINInvalid() { m.rideBoardingPINInvalid.Add(1) }

// RecordBoardingPINLocked counts an order locked after too many wrong PINs.
func (m *Metrics) RecordBoardingPINLocked() { m.rideBoardingPINLocked.Add(1) }

// RecordRideIncentiveHold counts one withheld pickup subsidy and the rupiah it
// withheld, labelled by the RH-016 signals that caused it.
//
// A hold with zero amount still counts as a hold: the rule fired, there was
// simply nothing to withhold. It does not add to the rupiah total, because that
// total is read as exposure. Loop over signals rather than storing the slice so
// a caller cannot mutate the label set after the fact.
func (m *Metrics) RecordRideIncentiveHold(signals []string, heldIDR int64) {
	m.rideIncentiveHolds.Add(1)
	if heldIDR > 0 {
		m.rideIncentiveHeldIDR.Add(heldIDR)
	}
	if len(signals) == 0 {
		signals = []string{"unspecified"}
	}
	m.rideIncentiveHoldMu.Lock()
	if m.rideIncentiveHoldStats == nil {
		m.rideIncentiveHoldStats = map[string]int64{}
	}
	for _, signal := range signals {
		if signal == "" {
			signal = "unspecified"
		}
		m.rideIncentiveHoldStats[signal]++
	}
	m.rideIncentiveHoldMu.Unlock()
}

// SetRideAppealQueue publishes the current state of the abuse appeal queue.
//
// Dipanggil dari handler saat antrean dibaca, karena itulah satu-satunya saat
// ukuran antrean benar-benar diketahui tanpa kueri tambahan. Nilai ini adalah
// keadaan, bukan akumulasi: bila antrean kosong, gauge harus kembali ke nol.
//
// nearSLA dihitung pemanggil berdasarkan definisi tenggat yang sama dengan yang
// menggerakkan label SLA di layar, supaya angka alarm dan angka yang dilihat
// operator tidak berasal dari dua definisi berbeda.
func (m *Metrics) SetRideAppealQueue(open int64, oldestHours int64, nearSLA int64) {
	if open < 0 {
		open = 0
	}
	if oldestHours < 0 {
		oldestHours = 0
	}
	if nearSLA < 0 {
		nearSLA = 0
	}
	m.rideAppealQueueOpen.Store(open)
	m.rideAppealQueueOldestHrs.Store(oldestHours)
	m.rideAppealQueueNearSLA.Store(nearSLA)
}

// SetPromoBudget publishes the current month promo budget and its usage. The
// utilization ratio is derived in render(); a zero budget means "not
// allocated", treated as fully used instead of a divide-by-zero.
func (m *Metrics) SetPromoBudget(budgetIDR, usedIDR int64) {
	m.promoBudgetIDR.Store(budgetIDR)
	m.promoBudgetUsedIDR.Store(usedIDR)
}

// RecordSLABreach counts a breach that was just persisted, labelled by zone.
func (m *Metrics) RecordSLABreach(zoneID string) {
	if zoneID == "" {
		zoneID = "unknown"
	}
	m.slaMu.Lock()
	if m.slaBreaches == nil {
		m.slaBreaches = map[string]int64{}
	}
	m.slaBreaches[zoneID]++
	m.slaMu.Unlock()
}

// SetSLASnapshot replaces the per zone/courier on-time buckets. Replacing
// (not accumulating) keeps a courier that stops delivering from holding a
// stale ratio forever.
func (m *Metrics) SetSLASnapshot(samples []SLASample, refreshedAt time.Time) {
	m.slaMu.Lock()
	m.slaSamples = samples
	m.slaMu.Unlock()
	m.slaRefreshedAt.Store(refreshedAt.Unix())
}

func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = io.WriteString(w, m.render())
	})
}

func (m *Metrics) render() string {
	hits := m.quoteCacheHits.Load()
	misses := m.quoteCacheMisses.Load()
	hitRatio := 0.0
	if total := hits + misses; total > 0 {
		hitRatio = float64(hits) / float64(total)
	}

	buf := make([]byte, 0, 2048)
	appendSeries := func(name, help, seriesType, value string) {
		buf = append(buf, fmt.Sprintf("# HELP %s %s\n# TYPE %s %s\n%s %s\n",
			name, help, name, seriesType, name, value)...)
	}
	appendSeries("tembus_order_quote_cache_hits_total", "Quote requests answered from the Redis quote cache.", "counter", fmt.Sprint(hits))
	appendSeries("tembus_order_quote_cache_misses_total", "Quote requests that had to be priced from scratch.", "counter", fmt.Sprint(misses))
	appendSeries("tembus_order_quote_cache_coalesced_total", "Quote requests that waited for a concurrent computation instead of duplicating it.", "counter", fmt.Sprint(m.quoteCacheCoalesced.Load()))
	appendSeries("tembus_order_quote_cache_errors_total", "Quote cache read/write failures. Requests still succeed.", "counter", fmt.Sprint(m.quoteCacheErrors.Load()))
	appendSeries("tembus_order_quote_cache_warms_total", "Quotes pre-computed by the corridor warmer.", "counter", fmt.Sprint(m.quoteCacheWarms.Load()))
	appendSeries("tembus_order_quote_cache_hit_ratio", "Hits divided by hits plus misses since process start.", "gauge", fmt.Sprintf("%.4f", hitRatio))
	appendSeries("tembus_order_dispatch_availability_errors_total", "Dispatch candidate exclusions caused by an availability state read failure (fail-closed).", "counter", fmt.Sprint(m.dispatchAvailabilityErrors.Load()))
	appendSeries("tembus_order_dispatch_availability_missing_state_total", "Dispatch candidate exclusions because the courier has no availability state row (fail-closed).", "counter", fmt.Sprint(m.dispatchAvailabilityMissingState.Load()))

	// RH-008. The mismatch ratio is derived here rather than in a PromQL rule
	// so a dashboard cannot divide by zero and draw a flat line during a period
	// when shadow mode was simply off.
	shadowWritten := m.shadowRecordsWritten.Load()
	shadowMismatch := m.shadowRecordsMismatch.Load()
	shadowMismatchRatio := 0.0
	if shadowWritten > 0 {
		shadowMismatchRatio = float64(shadowMismatch) / float64(shadowWritten)
	}
	appendSeries("tembus_order_ride_shadow_records_total", "RH-008 shadow records written since process start.", "counter", fmt.Sprint(shadowWritten))
	appendSeries("tembus_order_ride_shadow_failures_total", "RH-008 shadow runs that could not be computed or written. Never fails the live path.", "counter", fmt.Sprint(m.shadowRecordsFailed.Load()))
	appendSeries("tembus_order_ride_shadow_mismatches_total", "RH-008 shadow comparisons whose deltas were non-zero.", "counter", fmt.Sprint(shadowMismatch))
	appendSeries("tembus_order_ride_shadow_mismatch_ratio", "Mismatches divided by records written since process start.", "gauge", fmt.Sprintf("%.4f", shadowMismatchRatio))
	appendSeries("tembus_order_ride_shadow_payout_delta_abs_idr_total", "Sum of absolute payout deltas seen by shadow mode, in rupiah.", "counter", fmt.Sprint(m.shadowPayoutDeltaAbs.Load()))

	// RH-034 ride operations.
	appendSeries("tembus_order_ride_no_courier_found_total", "Ride orders that ended as no_courier_found after the search timeout.", "counter", fmt.Sprint(m.rideNoCourierFound.Load()))
	appendSeries("tembus_order_ride_boarding_pin_invalid_total", "Wrong boarding PIN attempts that did not lock the order.", "counter", fmt.Sprint(m.rideBoardingPINInvalid.Load()))
	appendSeries("tembus_order_ride_boarding_pin_locked_total", "Ride orders locked after exceeding the boarding PIN attempt limit.", "counter", fmt.Sprint(m.rideBoardingPINLocked.Load()))
	promoBudget := m.promoBudgetIDR.Load()
	promoUsed := m.promoBudgetUsedIDR.Load()
	promoRatio := 1.0
	if promoBudget > 0 {
		promoRatio = float64(promoUsed) / float64(promoBudget)
	}
	appendSeries("tembus_order_ride_promo_budget_idr", "Promo budget allocated for the current month, in rupiah.", "gauge", fmt.Sprint(promoBudget))
	appendSeries("tembus_order_ride_promo_budget_used_idr", "Promo budget consumed in the current month, in rupiah.", "gauge", fmt.Sprint(promoUsed))
	appendSeries("tembus_order_ride_promo_budget_utilization_ratio", "Promo budget used divided by allocated; 1 when no budget is allocated.", "gauge", fmt.Sprintf("%.4f", promoRatio))

	// RH-016 butir 2. The per-signal breakdown is rendered from a copy under
	// the lock so a concurrent recorder cannot mutate the map mid-render, and
	// the signal names are sorted so the exposition is stable between scrapes.
	appendSeries("tembus_order_ride_incentive_holds_total",
		"RH-016 pickup subsidies withheld since process start, one per hold decision.", "counter",
		fmt.Sprint(m.rideIncentiveHolds.Load()))
	appendSeries("tembus_order_ride_incentive_held_idr_total",
		"Sum of withheld pickup subsidy amounts in rupiah. Holds with nothing to withhold add nothing.",
		"counter", fmt.Sprint(m.rideIncentiveHeldIDR.Load()))

	// RH-017 butir 3. Tiga sinyal antrean banding, semuanya gauge karena
	// menyatakan keadaan sekarang. Dibaca oleh alert group
	// tembus-ride-appeal-queue di observability/slo.yaml; runbook-nya di
	// docs/runbooks/ride-hailing.md bagian 8.1.
	appendSeries("tembus_order_ride_appeal_queue_open",
		"RH-017 abuse appeals currently waiting for an operator decision.", "gauge",
		fmt.Sprint(m.rideAppealQueueOpen.Load()))
	appendSeries("tembus_order_ride_appeal_queue_oldest_hours",
		"Age of the oldest open appeal in hours; 0 when the queue is empty.", "gauge",
		fmt.Sprint(m.rideAppealQueueOldestHrs.Load()))
	appendSeries("tembus_order_ride_appeal_queue_near_sla",
		"Open appeals whose remaining SLA time is under a quarter of the window.", "gauge",
		fmt.Sprint(m.rideAppealQueueNearSLA.Load()))

	m.rideIncentiveHoldMu.Lock()
	holdSignals := make(map[string]int64, len(m.rideIncentiveHoldStats))
	for signal, count := range m.rideIncentiveHoldStats {
		holdSignals[signal] = count
	}
	m.rideIncentiveHoldMu.Unlock()

	if len(holdSignals) > 0 {
		buf = append(buf, "# HELP tembus_order_ride_incentive_hold_signals_total RH-016 holds since process start, by triggering signal.\n# TYPE tembus_order_ride_incentive_hold_signals_total counter\n"...)
		signalNames := make([]string, 0, len(holdSignals))
		for signal := range holdSignals {
			signalNames = append(signalNames, signal)
		}
		sort.Strings(signalNames)
		for _, signal := range signalNames {
			buf = append(buf, fmt.Sprintf("tembus_order_ride_incentive_hold_signals_total{signal=\"%s\"} %d\n",
				escapeLabelValue(signal), holdSignals[signal])...)
		}
	}

	m.slaMu.RLock()
	samples := append([]SLASample(nil), m.slaSamples...)
	breaches := make(map[string]int64, len(m.slaBreaches))
	for zone, count := range m.slaBreaches {
		breaches[zone] = count
	}
	m.slaMu.RUnlock()

	buf = append(buf, "# HELP tembus_sla_completed_legs Delivered legs with an SLA deadline completed inside the rolling window.\n# TYPE tembus_sla_completed_legs gauge\n"...)
	buf = append(buf, "# HELP tembus_sla_on_time_legs Delivered legs completed at or before their SLA deadline in the rolling window.\n# TYPE tembus_sla_on_time_legs gauge\n"...)
	buf = append(buf, "# HELP tembus_sla_compliance_ratio On-time legs divided by completed legs in the rolling window.\n# TYPE tembus_sla_compliance_ratio gauge\n"...)
	for _, s := range samples {
		labels := fmt.Sprintf(`{zone_id="%s",courier_id="%s"}`,
			escapeLabelValue(s.ZoneID), escapeLabelValue(s.CourierID))
		buf = append(buf, fmt.Sprintf("tembus_sla_completed_legs%s %d\n", labels, s.Completed)...)
		buf = append(buf, fmt.Sprintf("tembus_sla_on_time_legs%s %d\n", labels, s.OnTime)...)
		ratio := 0.0
		if s.Completed > 0 {
			ratio = float64(s.OnTime) / float64(s.Completed)
		}
		buf = append(buf, fmt.Sprintf("tembus_sla_compliance_ratio%s %.4f\n", labels, ratio)...)
	}

	buf = append(buf, "# HELP tembus_sla_breaches_total SLA breaches persisted since process start.\n# TYPE tembus_sla_breaches_total counter\n"...)
	zones := make([]string, 0, len(breaches))
	for zone := range breaches {
		zones = append(zones, zone)
	}
	sort.Strings(zones)
	for _, zone := range zones {
		buf = append(buf, fmt.Sprintf("tembus_sla_breaches_total{zone_id=\"%s\"} %d\n",
			escapeLabelValue(zone), breaches[zone])...)
	}

	appendSeries("tembus_sla_last_refresh_timestamp_seconds",
		"Unix time of the last successful SLA on-time snapshot refresh.", "gauge",
		fmt.Sprint(m.slaRefreshedAt.Load()))

	return string(buf)
}

func escapeLabelValue(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return strings.ReplaceAll(v, "\n", `\n`)
}
