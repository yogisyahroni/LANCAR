package domain

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PARITY-2026-003: cross-vertical multi-order batching.
//
// FB-088 hanya memasangkan 2 order food dari merchant yang sama. File ini
// berisi planner murni (tanpa I/O) untuk satu trip courier generik yang boleh
// membawa >2 order lintas vertical. Semua batas kapasitas, geometri arah,
// jarak tempuh dan SLA dihitung server-side; worker hanya menyuplai kandidat
// dari database dan menyimpan hasilnya.

// Status delivery_batches, sejajar dengan CHECK constraint di migration
// 20261201000004_delivery_batch_generic.sql.
const (
	DeliveryBatchStatusForming    = "forming"
	DeliveryBatchStatusAssigned   = "assigned"
	DeliveryBatchStatusInProgress = "in_progress"
	DeliveryBatchStatusCompleted  = "completed"
	DeliveryBatchStatusCancelled  = "cancelled"
)

// DeliveryBatchConfig adalah batas satu trip courier. Nilai default dipakai
// ketika system_configs tidak menyediakan override per vertical/market.
type DeliveryBatchConfig struct {
	Enabled               bool
	MaxOrders             int
	MaxWeightKG           float64
	MaxVolumeM3           float64
	MaxStops              int
	MaxBearingSpreadDeg   float64
	AverageSpeedKMH       float64
	ServiceMinutesPerStop float64
}

// DefaultDeliveryBatchConfig: motor courier membawa maksimal 4 paket ringan,
// total 25 kg / 150 liter, 4 titik antar, dan semua dropoff harus berada dalam
// sebaran arah 40 derajat dari titik pickup supaya rute tidak memutar balik.
// Kecepatan rata-rata 20 km/jam dengan 5 menit bongkar per titik dipakai untuk
// proyeksi ETA dan pemeriksaan SLA.
func DefaultDeliveryBatchConfig() DeliveryBatchConfig {
	return DeliveryBatchConfig{
		Enabled:               true,
		MaxOrders:             4,
		MaxWeightKG:           25,
		MaxVolumeM3:           0.15,
		MaxStops:              4,
		MaxBearingSpreadDeg:   40,
		AverageSpeedKMH:       20,
		ServiceMinutesPerStop: 5,
	}
}

// Normalize menolak batas yang tidak masuk akal sehingga planner tidak pernah
// membentuk batch dengan kapasitas nol atau kecepatan nol (pembagian).
func (c DeliveryBatchConfig) Normalize() (DeliveryBatchConfig, bool) {
	if c.MaxOrders < 2 || c.MaxStops < 2 {
		return DeliveryBatchConfig{}, false
	}
	if c.MaxWeightKG <= 0 || c.MaxVolumeM3 <= 0 {
		return DeliveryBatchConfig{}, false
	}
	if c.MaxBearingSpreadDeg <= 0 || c.MaxBearingSpreadDeg > 180 {
		return DeliveryBatchConfig{}, false
	}
	if c.AverageSpeedKMH <= 0 || c.ServiceMinutesPerStop < 0 {
		return DeliveryBatchConfig{}, false
	}
	return c, true
}

// DeliveryBatchCandidate adalah satu order yang siap dimasukkan ke trip.
// CourierCostMinor diisi dari fare kurir order itu (base + distance fee) dalam
// minor unit mata uangnya, sehingga alokasi biaya per order selalu dapat
// direkonsiliasi: total batch = jumlah alokasi anggota aktif.
type DeliveryBatchCandidate struct {
	OrderID          string
	Vertical         string
	MarketKey        string
	Currency         string
	PickupLat        float64
	PickupLng        float64
	DropoffLat       float64
	DropoffLng       float64
	WeightKG         float64
	VolumeM3         float64
	LegDistanceKM    float64
	SLADeadline      time.Time
	CourierCostMinor int64
}

// DeliveryBatchMember adalah anggota yang lolos pemeriksaan planner.
type DeliveryBatchMember struct {
	OrderID          string
	Vertical         string
	SequenceNo       int
	WeightKG         float64
	VolumeM3         float64
	LegDistanceKM    float64
	SLADeadline      time.Time
	CourierCostMinor int64
}

// DeliveryBatchPlan adalah hasil planner yang siap dipersist.
type DeliveryBatchPlan struct {
	MarketKey             string
	Currency              string
	Members               []DeliveryBatchMember
	StopCount             int
	TotalWeightKG         float64
	TotalVolumeM3         float64
	TotalCourierCostMinor int64
	RouteDistanceKM       float64
	MaxETAMinutes         int
	BearingDeg            float64
}

// DeliveryBatchVertical memetakan model/service_sub_type order ke vertical
// logis. Order food memakai service_sub_type sedangkan vertical lain memakai
// model, sehingga satu trip bisa berisi lebih dari satu nilai.
func DeliveryBatchVertical(model, serviceSubType string) string {
	if sub := strings.ToLower(strings.TrimSpace(serviceSubType)); sub != "" {
		switch {
		case sub == "food_delivery" || strings.HasPrefix(sub, "food"):
			return "food_delivery"
		case sub == "tambal_ban_motor" || strings.HasPrefix(sub, "tambal_ban"):
			return "tambal_ban"
		case sub == "towing_motor" || strings.HasPrefix(sub, "towing"):
			return "towing"
		}
	}
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "food_delivery":
		return "food_delivery"
	case "tambal_ban_motor":
		return "tambal_ban"
	case "towing_motor":
		return "towing"
	case "tembus_mobil":
		return "tembus_mobil"
	case "hub_and_spoke":
		return "hub_and_spoke"
	case "":
		return "unknown"
	default:
		return "instant"
	}
}

// OrderMarketKey menurunkan kunci market dari data order yang tersedia.
// orders tidak punya kolom market_code, jadi pickup_city dipakai lebih dulu
// (dinormalisasi huruf kecil) dan currency_code menjadi fallback.
func OrderMarketKey(pickupCity, currency string) string {
	if city := strings.ToLower(strings.TrimSpace(pickupCity)); city != "" {
		return city
	}
	if cur := strings.ToUpper(strings.TrimSpace(currency)); cur != "" {
		return "currency:" + cur
	}
	return "unknown"
}

// BearingDeg menghitung arah awal dari titik 1 ke titik 2 dalam derajat
// (0..360, 0 = utara).
func BearingDeg(lat1, lng1, lat2, lng2 float64) float64 {
	const degreeToRadians = math.Pi / 180
	dLng := (lng2 - lng1) * degreeToRadians
	lat1 *= degreeToRadians
	lat2 *= degreeToRadians
	y := math.Sin(dLng) * math.Cos(lat2)
	x := math.Cos(lat1)*math.Sin(lat2) - math.Sin(lat1)*math.Cos(lat2)*math.Cos(dLng)
	deg := math.Atan2(y, x)/degreeToRadians + 360
	return math.Mod(deg, 360)
}

// bearingSpreadDeg mengembalikan sebaran arah terkecil antar dropoff terhadap
// pickup. Sebaran > 180 derajat berarti rute memutar arah penuh dan dianggap
// 360 - sebaran, karena courier tetap bisa memilih arah putar yang lain.
func bearingSpreadDeg(bearings []float64) float64 {
	if len(bearings) < 2 {
		return 0
	}
	sorted := append([]float64(nil), bearings...)
	sort.Float64s(sorted)
	largestGap := sorted[0] + 360 - sorted[len(sorted)-1]
	for i := 1; i < len(sorted); i++ {
		if gap := sorted[i] - sorted[i-1]; gap > largestGap {
			largestGap = gap
		}
	}
	return 360 - largestGap
}

// routeOrder menyusun urutan antar dengan greedy nearest-neighbour dari titik
// pickup seed, sehingga jarak tempuh yang dipakai untuk ETA tidak melebih-lebihkan.
func routeOrder(members []DeliveryBatchCandidate) []int {
	remaining := make([]int, len(members))
	for i := range members {
		remaining[i] = i
	}
	order := make([]int, 0, len(members))
	curLat, curLng := members[0].PickupLat, members[0].PickupLng
	for len(remaining) > 0 {
		bestPos, bestDist := 0, math.Inf(1)
		for pos, idx := range remaining {
			d := haversineKM(curLat, curLng, members[idx].DropoffLat, members[idx].DropoffLng)
			if d < bestDist {
				bestPos, bestDist = pos, d
			}
		}
		idx := remaining[bestPos]
		remaining = append(remaining[:bestPos], remaining[bestPos+1:]...)
		order = append(order, idx)
		curLat, curLng = members[idx].DropoffLat, members[idx].DropoffLng
	}
	return order
}

// TryFormDeliveryBatch membentuk trip dari seed + kandidat yang masih layak.
// Kandidat diuji satu per satu secara inkremental; kandidat yang melanggar
// kapasitas, arah, atau SLA dilewati tanpa membatalkan anggota yang sudah
// diterima. Batch dengan kurang dari 2 anggota tidak dibentuk karena tidak
// menghemat perjalanan.
func TryFormDeliveryBatch(seed DeliveryBatchCandidate, candidates []DeliveryBatchCandidate, cfg DeliveryBatchConfig, now time.Time) (*DeliveryBatchPlan, bool) {
	cfg, ok := cfg.Normalize()
	if !ok || !cfg.Enabled {
		return nil, false
	}
	if !batchCandidateUsable(seed) {
		return nil, false
	}

	accepted := []DeliveryBatchCandidate{seed}
	for _, cand := range candidates {
		if cand.OrderID == seed.OrderID || !batchCandidateUsable(cand) {
			continue
		}
		if cand.MarketKey != seed.MarketKey || cand.Currency != seed.Currency {
			continue
		}
		next := append(append([]DeliveryBatchCandidate(nil), accepted...), cand)
		if batchFeasible(next, cfg, now) {
			accepted = next
		}
	}

	if len(accepted) < 2 {
		return nil, false
	}
	return buildDeliveryBatchPlan(accepted, cfg), true
}

func batchCandidateUsable(c DeliveryBatchCandidate) bool {
	if strings.TrimSpace(c.OrderID) == "" {
		return false
	}
	if !finiteCoordinate(c.PickupLat, c.PickupLng) || !finiteCoordinate(c.DropoffLat, c.DropoffLng) {
		return false
	}
	if math.IsNaN(c.WeightKG) || math.IsInf(c.WeightKG, 0) || c.WeightKG < 0 {
		return false
	}
	if math.IsNaN(c.VolumeM3) || math.IsInf(c.VolumeM3, 0) || c.VolumeM3 < 0 {
		return false
	}
	return c.CourierCostMinor >= 0
}

func batchFeasible(members []DeliveryBatchCandidate, cfg DeliveryBatchConfig, now time.Time) bool {
	if len(members) > cfg.MaxOrders {
		return false
	}

	weight, volume := 0.0, 0.0
	stops := make(map[string]bool, len(members))
	bearings := make([]float64, 0, len(members))
	for _, m := range members {
		weight += m.WeightKG
		volume += m.VolumeM3
		stops[dropoffKey(m)] = true
		bearings = append(bearings, BearingDeg(members[0].PickupLat, members[0].PickupLng, m.DropoffLat, m.DropoffLng))
	}
	if weight > cfg.MaxWeightKG || volume > cfg.MaxVolumeM3 {
		return false
	}
	if len(stops) > cfg.MaxStops {
		return false
	}
	if bearingSpreadDeg(bearings) > cfg.MaxBearingSpreadDeg {
		return false
	}

	order := routeOrder(members)
	curLat, curLng := members[0].PickupLat, members[0].PickupLng
	var routeKM float64
	for position, idx := range order {
		leg := haversineKM(curLat, curLng, members[idx].DropoffLat, members[idx].DropoffLng)
		routeKM += leg
		curLat, curLng = members[idx].DropoffLat, members[idx].DropoffLng

		minutes := routeMinutes(routeKM, position+1, cfg)
		if !members[idx].SLADeadline.IsZero() {
			if now.Add(time.Duration(minutes) * time.Minute).After(members[idx].SLADeadline) {
				return false
			}
		}
	}
	return true
}

// routeMinutes memproyeksikan waktu tempuh + bongkar muat sampai titik ke-(stop).
func routeMinutes(routeKM float64, stop int, cfg DeliveryBatchConfig) int {
	drive := routeKM / cfg.AverageSpeedKMH * 60
	service := float64(stop-1) * cfg.ServiceMinutesPerStop
	return int(math.Ceil(drive + service))
}

func dropoffKey(c DeliveryBatchCandidate) string {
	return strconv.FormatFloat(c.DropoffLat, 'f', 5, 64) + "," +
		strconv.FormatFloat(c.DropoffLng, 'f', 5, 64)
}

// buildDeliveryBatchPlan menyusun urutan final, alokasi biaya per order dan
// total yang harus konsisten dengan jumlah alokasi.
func buildDeliveryBatchPlan(members []DeliveryBatchCandidate, cfg DeliveryBatchConfig) *DeliveryBatchPlan {
	order := routeOrder(members)
	plan := &DeliveryBatchPlan{
		MarketKey: members[0].MarketKey,
		Currency:  members[0].Currency,
	}
	curLat, curLng := members[0].PickupLat, members[0].PickupLng
	stops := make(map[string]bool, len(members))
	for i, idx := range order {
		m := members[idx]
		leg := haversineKM(curLat, curLng, m.DropoffLat, m.DropoffLng)
		plan.RouteDistanceKM += leg
		curLat, curLng = m.DropoffLat, m.DropoffLng
		stops[dropoffKey(m)] = true

		plan.Members = append(plan.Members, DeliveryBatchMember{
			OrderID:          m.OrderID,
			Vertical:         m.Vertical,
			SequenceNo:       i + 1,
			WeightKG:         m.WeightKG,
			VolumeM3:         m.VolumeM3,
			LegDistanceKM:    leg,
			SLADeadline:      m.SLADeadline,
			CourierCostMinor: m.CourierCostMinor,
		})
		plan.TotalWeightKG += m.WeightKG
		plan.TotalVolumeM3 += m.VolumeM3
		plan.TotalCourierCostMinor += m.CourierCostMinor
		plan.MaxETAMinutes = routeMinutes(plan.RouteDistanceKM, i+1, cfg)
	}
	plan.StopCount = len(stops)
	plan.BearingDeg = BearingDeg(members[0].PickupLat, members[0].PickupLng,
		members[order[0]].DropoffLat, members[order[0]].DropoffLng)
	return plan
}

// DeliveryBatchReleasesCourier: order yang berhenti di tengah trip harus
// dilepas dari batch supaya sisa anggota tidak menunggu courier yang sama
// untuk order yang sudah tidak ada. Food yang dikembalikan ke merchant tidak
// memblokir perjalanan anggota lain.
func DeliveryBatchReleasesCourier(status OrderStatus) bool {
	switch status {
	case StatusCancelled, StatusFailedDelivery, StatusNoCourierFound, StatusReturnToSender:
		return true
	}
	return false
}

// Kunci system_configs untuk kill switch batching. Batching aktif secara
// default; operator bisa mematikannya global, per vertical, atau per market
// tanpa deploy ulang.
const (
	DeliveryBatchConfigKeyEnabled           = "delivery_batch_enabled"
	DeliveryBatchConfigKeyDisabledVerticals = "delivery_batch_disabled_verticals"
	DeliveryBatchConfigKeyDisabledMarkets   = "delivery_batch_disabled_markets"
)

// DeliveryBatchPolicy adalah hasil pembacaan kill switch. Nilai mentah berasal
// dari GetStringConfig (JSON string), daftar dipisah koma atau titik koma.
type DeliveryBatchPolicy struct {
	Enabled           bool
	DisabledVerticals map[string]bool
	DisabledMarkets   map[string]bool
}

// ParseDeliveryBatchPolicy menormalkan nilai konfigurasi. enabledRaw kosong
// berarti aktif; "false", "0", "off", "no", "disabled" mematikan batching.
func ParseDeliveryBatchPolicy(enabledRaw, verticalsRaw, marketsRaw string) DeliveryBatchPolicy {
	policy := DeliveryBatchPolicy{
		Enabled:           true,
		DisabledVerticals: parseConfigSet(verticalsRaw),
		DisabledMarkets:   parseConfigSet(marketsRaw),
	}
	switch strings.ToLower(strings.TrimSpace(enabledRaw)) {
	case "false", "0", "off", "no", "disabled":
		policy.Enabled = false
	}
	return policy
}

// Allows: vertical dan market yang tidak disebut daftar disable tetap boleh
// dibatch. Perbandingan case-insensitive karena market_key diturunkan dari
// pickup_city.
func (p DeliveryBatchPolicy) Allows(vertical, marketKey string) bool {
	if !p.Enabled {
		return false
	}
	if p.DisabledVerticals[strings.ToLower(strings.TrimSpace(vertical))] {
		return false
	}
	return !p.DisabledMarkets[strings.ToLower(strings.TrimSpace(marketKey))]
}

func parseConfigSet(raw string) map[string]bool {
	set := make(map[string]bool)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	}) {
		if token := strings.ToLower(strings.TrimSpace(part)); token != "" {
			set[token] = true
		}
	}
	return set
}

// DeliveryBatchMemberCost adalah baris membership yang masih aktif, dipakai
// saat rekonsiliasi setelah pelepasan anggota.
type DeliveryBatchMemberCost struct {
	OrderID          string
	WeightKG         float64
	VolumeM3         float64
	CourierCostMinor int64
}

// RecomputeDeliveryBatchTotals menghitung ulang header batch dari anggota aktif
// sehingga total biaya selalu sama dengan jumlah alokasi yang masih berlaku.
func RecomputeDeliveryBatchTotals(members []DeliveryBatchMemberCost) (count int, weightKG, volumeM3 float64, costMinor int64) {
	for _, m := range members {
		if m.CourierCostMinor < 0 {
			continue
		}
		count++
		weightKG += m.WeightKG
		volumeM3 += m.VolumeM3
		costMinor += m.CourierCostMinor
	}
	return count, weightKG, volumeM3, costMinor
}
