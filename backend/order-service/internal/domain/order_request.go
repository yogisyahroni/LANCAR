package domain

type CreateOrderRequest struct {
	EstimateID            string `json:"estimate_id" validate:"required"` // For on-demand, or tariff ID for 3PL
	QuoteInputFingerprint string `json:"quote_input_fingerprint,omitempty"`
	QuoteSnapshotHash     string `json:"quote_snapshot_hash,omitempty"`
	ItemDescription       string `json:"item_description" validate:"required,min=5"`
	// Category barang: document, electronic, food, fragile, dll.
	// Nilai terlarang (gas, chemical, weapon, flammable, explosive) dicegah (TC-LOG-005).
	Category     string `json:"category,omitempty"`
	ItemImageURL string `json:"item_image_url,omitempty"`
	IsScheduled  bool   `json:"is_scheduled"`
	// Logistics fields (optional if using on-demand)
	LogisticsProvider    string  `json:"logistics_provider,omitempty"`
	LogisticsServiceType string  `json:"logistics_service_type,omitempty"`
	LogisticsTariffIDR   int64   `json:"logistics_tariff_idr,omitempty"`
	LogisticsNetCostIDR  int64   `json:"logistics_net_cost_idr,omitempty"`
	PickupAddress        string  `json:"pickup_address,omitempty"`
	PickupCity           string  `json:"pickup_city,omitempty"`
	PickupZipCode        string  `json:"pickup_zip_code,omitempty"`
	PickupLat            float64 `json:"pickup_lat,omitempty"`
	PickupLng            float64 `json:"pickup_lng,omitempty"`
	DropoffAddress       string  `json:"dropoff_address,omitempty"`
	DropoffCity          string  `json:"dropoff_city,omitempty"`
	DropoffZipCode       string  `json:"dropoff_zip_code,omitempty"`
	MarketCode           string  `json:"market_code,omitempty"`
	DropoffLat           float64 `json:"dropoff_lat,omitempty"`
	DropoffLng           float64 `json:"dropoff_lng,omitempty"`
	Length               float64 `json:"length,omitempty"`
	Width                float64 `json:"width,omitempty"`
	Height               float64 `json:"height,omitempty"`
	Weight               float64 `json:"weight,omitempty"`
	ReceiverName         string  `json:"receiver_name,omitempty"`
	ReceiverPhone        string  `json:"receiver_phone,omitempty"`
	// FB-078: kode voucher diskon (opsional) — divalidasi server-side.
	VoucherCode string `json:"voucher_code,omitempty"`

	// F6: memesan ride untuk orang lain.
	//
	// Ketiga field ini hanya dibaca untuk ride; vertikal lain mengabaikannya.
	// Relationship kosong berarti klien lama yang belum mengenal fitur ini, dan
	// diperlakukan sebagai "self" supaya perilaku lama tidak berubah sama sekali.
	PassengerRelationship string `json:"passenger_relationship,omitempty"`
	PassengerName         string `json:"passenger_name,omitempty"`
	PassengerPhone        string `json:"passenger_phone,omitempty"`
	// PassengerConsent adalah pernyataan pemesan bahwa penumpang sudah tahu
	// namanya akan dibagikan ke driver. Tanpa ini, pemesanan untuk orang lain
	// ditolak: penumpang tidak membuka aplikasi, jadi pemesan satu-satunya yang
	// bisa memastikan.
	PassengerConsent bool `json:"passenger_consent,omitempty"`
	// PassengerID opsional: penumpang boleh punya akun, tetapi tidak wajib —
	// justru orang tanpa akun yang paling sering dipesankan.
	PassengerID string `json:"passenger_id,omitempty"`

	// F5: blok tunggu yang dibeli penumpang, dalam menit (10/20/30).
	//
	// Nol berarti tidak membeli kontrak, dan itu default yang benar: menunggu
	// bukan sesuatu yang otomatis dibayar, melainkan jasa yang dipilih penumpang.
	// Nilainya divalidasi dan dihargai ulang di server dari konfigurasi yang
	// berlaku, bukan dari angka yang dikirim klien.
	WaitingBlockMinutes int `json:"waiting_block_minutes,omitempty"`

	// L14 / Pasal 6 huruf g: kebutuhan khusus penumpang saat memesan ride.
	//
	// Divalidasi saat order dibuat dan ditolak bila kodenya tidak dikenal. Menerima
	// kode bebas akan membuat penumpang meminta sesuatu yang tidak bisa dicocokkan
	// oleh kendaraan mana pun, lalu menunggu tanpa batas.
	//
	// Kosong berarti tidak ada kebutuhan khusus. Vertikal lain mengabaikannya.
	RideAccessibilityNeeds []string `json:"ride_accessibility_needs,omitempty"`
}

// ─────────────────────────────────────────────────────────────
// FOOD DELIVERY — Pemesanan Multi-Item (FOOD-BIKE-072)
// Terpisah dari CreateOrderRequest yang 100% parcel-single.
// Harga item TIDAK dikirim client — dihitung ulang server-side
// dari merchant_menu_items (zero-trust, anti price manipulation).
// ─────────────────────────────────────────────────────────────

// FoodOrderItemVariantRequest — satu pilihan varian yang dipilih customer.

// FoodOrderItem — snapshot item saat order (nama & harga beku di waktu order,
// jangan ambil live dari menu supaya tidak berubah kalau merchant update).

// FoodOrderItemVariant — snapshot satu pilihan varian di item order.

// FoodMerchantInfo — data merchant yang dibutuhkan order-service untuk
// validasi & pickup location (diambil dari tabel merchants).

// MenuItemVariant — grup varian sebuah menu item (dengan opsi-opsinya).

// MenuItemVariantOption — satu opsi dalam grup varian (harga delta IDR).

// ── FB-084 REORDER — validasi ulang item order lama sebelum "Pesan Lagi" ──
// ReorderCheckItem: perbandingan snapshot harga saat order vs harga menu
// sekarang + availability. Client pakai ini untuk (a) prefill cart dan
// (b) menampilkan perbedaan harga kalau berubah.

// ReorderCheckResult — hasil validasi ulang satu order food utk reorder.
// TotalOld = total snapshot saat order; TotalNew = total harga saat ini.

// FoodRepository — akses merchant/menu/items untuk order-service.
// (merchant-service terpisah; order-service cuma butuh baca + tulis order items)

// ScheduledFoodOrder — FB-123: order terjadwal yang sudah due untuk aktivasi.
// Ringan (bukan full Order) — hanya field yang dibutuhkan worker.

// FoodBatch — FB-088: dua order food dari merchant sama yang digabung
// jadi satu trip courier (pickup sekali, antar dua titik).

// SubmitRatingRequest adalah request body dari customer untuk memberi rating ke kurir.
// Rating bersifat opsional (1-5 bintang), kurir tidak bisa rating dirinya sendiri.
// Backend wajib memvalidasi: OrderStatus == 'delivered' && CourierRating == nil.
type SubmitRatingRequest struct {
	Rating  float64 `json:"rating" validate:"required,min=1,max=5"`
	Comment string  `json:"comment,omitempty"`
}

// SubmitPassengerRatingRequest adalah request body dari driver untuk menilai
// penumpang pada ride yang sudah selesai (F1).
type SubmitPassengerRatingRequest struct {
	Score   int      `json:"score"`
	Comment string   `json:"comment,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

type BulkOrderDestination struct {
	EstimateID      string `json:"estimate_id" validate:"required"`
	ItemDescription string `json:"item_description" validate:"required,min=5"`
	ItemImageURL    string `json:"item_image_url,omitempty"`
}

type CreateBulkOrderRequest struct {
	Destinations []BulkOrderDestination `json:"destinations" validate:"required,min=2,max=5"`
	IsScheduled  bool                   `json:"is_scheduled"`
}

// OrderService and its focused sub-interfaces live in order_service_contracts.go.
