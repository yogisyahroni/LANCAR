package com.tembus.customer.ui.screens.ride

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.customer.data.model.CreateRideOrderRequest
import com.tembus.customer.data.model.MapsProviderConfig
import com.tembus.customer.data.model.RideQuote
import com.tembus.customer.data.model.RideQuoteRequest
import com.tembus.customer.data.model.RideServiceClassItem
import com.tembus.customer.data.repository.RideRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import java.util.UUID
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * RH-023 (paket 06): ViewModel alur booking ride.
 *
 * Keputusan desain mengikuti kontrak paket:
 * - Klien tidak pernah menghitung harga: setiap perubahan input meminta quote
 *   baru dari server (RideBookingPolicy.requiresRequote).
 * - Idempotency key dibuat sekali per percobaan dan disimpan di state (draf),
 *   stabil saat retry; berputar hanya saat percobaan gagal atau quote berubah
 *   (RideBookingPolicy.idempotencyKeyForAttempt / shouldRotateIdempotencyKey).
 */
@HiltViewModel
class RideBookingViewModel @Inject constructor(
    private val repository: RideRepository,
    private val funnel: RideFunnelSink,
) : ViewModel() {

    data class RideLocation(val lat: Double, val lng: Double, val address: String)

    data class UiState(
        val state: RideBookingPolicy.BookingState = RideBookingPolicy.BookingState.PICK_LOCATIONS,
        val pickup: RideLocation? = null,
        val dropoff: RideLocation? = null,
        val classes: List<RideServiceClassItem> = emptyList(),
        val selectedClass: RideServiceClassItem? = null,
        val quote: RideQuote? = null,
        val quoteFingerprint: String? = null,
        // Draf: idempotency key bertahan lintas retry dan process death
        // selama percobaan yang sama.
        val idempotencyKey: String? = null,
        val promoCode: String? = null,
        val errorMessage: String? = null,
        val disabledReason: String? = null,
        // RH-023 C1/C2: teks alamat yang diketik + status geocode. Tombol
        // "Cari layanan" hanya hidup setelah KEDUA titik punya koordinat nyata.
        val pickupQuery: String = "",
        val dropoffQuery: String = "",
        val pickupSearching: Boolean = false,
        val dropoffSearching: Boolean = false,
        val locationError: String? = null,
        // Order yang baru dibuat server. Disimpan di state (bukan field biasa)
        // supaya layar konfirmasi benar-benar ter-recompose lalu pindah ke
        // tahap pencarian driver.
        val createdOrderId: String? = null,
        // F6: memesan ride untuk orang lain. Null/ false berarti memesan untuk
        // diri sendiri, dan itu jalur lama yang tidak boleh berubah.
        val passengerRelationship: String? = null,
        val passengerName: String = "",
        val passengerPhone: String = "",
        // Pemesan wajib menyatakan bahwa penumpang tahu namanya akan dilihat
        // driver. Penumpang tidak membuka aplikasi, jadi tidak ada cara lain
        // memastikan selain pernyataan ini.
        val passengerConsent: Boolean = false,
        // L14 / Pasal 6 huruf g: kebutuhan khusus penumpang.
        //
        // Disimpan sebagai himpunan kode katalog tertutup. Kosong berarti tidak ada
        // kebutuhan khusus, dan itu jalur lama yang harus tetap terkirim sama
        // seperti sebelumnya.
        //
        // Memilih kebutuhan TIDAK memicu quote ulang: harga tidak bergantung pada
        // kebutuhan, dan menghapus quote yang sah akan memaksa penumpang menunggu
        // perhitungan yang hasilnya sama.
        val accessibilityNeeds: Set<String> = emptySet(),
        // Preferensi kendaraan dari Home (Motor/Mobil); null berarti semua.
        val preferredVehicle: String? = null,
        // Peta layar ride: konfigurasi penyedia dimuat dari server yang sama
        // dengan layar lain; default kosong berarti peta jatuh ke fallback.
        val mapsProviderConfig: MapsProviderConfig = MapsProviderConfig(),
    ) {
        val inRideGeofence: Boolean get() = quote != null || classes.isNotEmpty()
    }

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    /** Injeksi waktu untuk test (default: system clock). */
    internal var nowMillis: () -> Long = { System.currentTimeMillis() }

    /** Injeksi pabrik idempotency key untuk test deterministik. */
    internal var keyFactory: () -> String = { UUID.randomUUID().toString() }

    init {
        // Konfigurasi peta dimuat sekali; kegagalan tidak memblokir booking,
        // peta hanya menampilkan fallback.
        viewModelScope.launch {
            repository.mapsProviderConfig().onSuccess { config ->
                _uiState.update(_uiState.value) { it.copy(mapsProviderConfig = config) }
            }
        }
    }

    // ── F6: memesan untuk orang lain ─────────────────────────────────────────

    /**
     * Pilih untuk siapa perjalanan ini. `null` berarti untuk diri sendiri, dan
     * itu mengosongkan data penumpang supaya tidak ada sisa data orang lain yang
     * ikut terkirim pada order berikutnya.
     */
    fun onPassengerRelationshipChange(value: String?) {
        _uiState.update(_uiState.value) {
            if (value == null || value == "self") {
                it.copy(
                    passengerRelationship = value,
                    passengerName = "",
                    passengerPhone = "",
                    passengerConsent = false,
                )
            } else {
                it.copy(passengerRelationship = value)
            }
        }
    }

    fun onPassengerNameChange(value: String) {
        _uiState.update(_uiState.value) { it.copy(passengerName = value) }
    }

    fun onPassengerPhoneChange(value: String) {
        _uiState.update(_uiState.value) { it.copy(passengerPhone = value) }
    }

    fun onPassengerConsentChange(value: Boolean) {
        _uiState.update(_uiState.value) { it.copy(passengerConsent = value) }
    }

    /**
     * Alasan pesanan untuk orang lain belum boleh dikirim, atau `null` bila
     * sudah lengkap.
     *
     * Ini cermin aturan server, bukan pengganti: server tetap memvalidasi ulang.
     * Tujuannya agar pengguna melihat masalahnya sebelum menekan tombol, bukan
     * setelah perjalanan ditolak.
     */
    internal fun passengerValidationError(state: UiState): String? {
        val relationship = state.passengerRelationship ?: return null
        if (relationship == "self") return null
        if (state.passengerName.isBlank()) {
            return "Nama penumpang wajib diisi: driver perlu tahu siapa yang dijemput."
        }
        if (state.passengerPhone.isBlank()) {
            return "Nomor telepon penumpang wajib diisi agar driver dapat menghubungi."
        }
        if (!state.passengerConsent) {
            return "Konfirmasi bahwa penumpang mengetahui namanya dibagikan ke driver."
        }
        return null
    }

    /** RH-023 C1/C2: ubah teks alamat tanpa memicu quote. */
    fun onPickupQueryChange(value: String) {
        _uiState.update(_uiState.value) { it.copy(pickupQuery = value, pickup = null, locationError = null) }
    }

    fun onDropoffQueryChange(value: String) {
        _uiState.update(_uiState.value) { it.copy(dropoffQuery = value, dropoff = null, locationError = null) }
    }

    /** Tukar titik jemput dan tujuan tanpa kehilangan koordinat hasil geocode. */
    fun swapLocations() {
        _uiState.update(_uiState.value) {
            it.copy(
                pickupQuery = it.dropoffQuery,
                dropoffQuery = it.pickupQuery,
                pickup = it.dropoff,
                dropoff = it.pickup,
                locationError = null,
            )
        }
    }

    fun onPreferredVehicleChange(vehicle: String?) {
        _uiState.update(_uiState.value) { it.copy(preferredVehicle = vehicle) }
    }

    /**
     * Isi titik jemput dari lokasi perangkat. Alamat hanya label tampilan;
     * koordinat tetap berasal dari perangkat, bukan karangan klien.
     */
    fun setPickupFromDevice(lat: Double, lng: Double, address: String) {
        _uiState.update(_uiState.value) {
            it.copy(
                pickupQuery = address,
                pickup = RideLocation(lat, lng, address),
                locationError = null,
            )
        }
    }

    /**
     * RH-023 C1/C2: alamat diketik → koordinat dari gateway geocoder. Klien
     * tidak pernah mengarang koordinat; bila geocode kosong, lokasi tetap
     * belum tersetel sehingga tombol lanjut tetap mati (fail closed).
     */
    fun resolveLocation(forPickup: Boolean) {
        val current = _uiState.value
        val query = if (forPickup) current.pickupQuery else current.dropoffQuery
        if (query.isBlank()) return
        _uiState.update(_uiState.value) {
            if (forPickup) it.copy(pickupSearching = true, locationError = null)
            else it.copy(dropoffSearching = true, locationError = null)
        }
        viewModelScope.launch {
            val result = repository.geocode(query)
            val best = result.getOrNull()?.firstOrNull()
            _uiState.update(_uiState.value) { state ->
                when {
                    best == null -> state.copy(
                        pickupSearching = false,
                        dropoffSearching = false,
                        locationError = "lokasi_tidak_ditemukan",
                    )
                    forPickup -> state.copy(
                        pickupSearching = false,
                        pickup = RideLocation(best.latitude, best.longitude, best.label.ifBlank { query }),
                    )
                    else -> state.copy(
                        dropoffSearching = false,
                        dropoff = RideLocation(best.latitude, best.longitude, best.label.ifBlank { query }),
                    )
                }
            }
            val updated = _uiState.value
            if (updated.pickup != null && updated.dropoff != null) {
                loadClasses()
            }
        }
    }

    fun setLocations(pickup: RideLocation, dropoff: RideLocation) {
        val current = _uiState.value
        _uiState.update(current) { it.copy(pickup = pickup, dropoff = dropoff) }
        loadClasses()
    }

    fun loadClasses() {
        val pickup = _uiState.value.pickup ?: return
        val dropoff = _uiState.value.dropoff ?: return
        _uiState.update(_uiState.value) {
            it.copy(state = RideBookingPolicy.BookingState.LOADING_CLASSES, errorMessage = null)
        }
        viewModelScope.launch {
            repository.listServiceClasses(pickup.lat, pickup.lng)
                .onSuccess { classes ->
                    val available = classes.filter { it.availableForZone }
                    _uiState.update(_uiState.value) {
                        if (available.isEmpty()) {
                            it.copy(
                                state = RideBookingPolicy.BookingState.NO_CLASSES,
                                classes = classes,
                                errorMessage = "no_service_for_route",
                            )
                        } else {
                            it.copy(
                                state = RideBookingPolicy.BookingState.CLASS_SELECT,
                                classes = available,
                            )
                        }
                    }
                }
                .onFailure { error ->
                    _uiState.update(_uiState.value) {
                        it.copy(
                            state = RideBookingPolicy.BookingState.NO_CLASSES,
                            errorMessage = error.message ?: "fare_unavailable",
                        )
                    }
                }
        }
    }

    fun selectClass(serviceClass: RideServiceClassItem) {
        val current = _uiState.value
        funnel.record(
            RideFunnelTelemetry.CLASS_SELECTED,
            RideFunnelTelemetry.attributes(serviceClass = serviceClass.serviceClass),
        )
        _uiState.update(current) {
            it.copy(
                selectedClass = serviceClass,
                state = RideBookingPolicy.BookingState.LOADING_QUOTE,
                quote = null,
            )
        }
        requestQuote()
    }

    fun applyPromo(promoCode: String?) {
        val current = _uiState.value
        _uiState.update(current) { it.copy(promoCode = promoCode?.trim()?.ifBlank { null }, quote = null) }
        if (current.selectedClass != null) requestQuote()
    }

    // toggleAccessibilityNeed menambah atau melepas satu kebutuhan khusus penumpang.
    //
    // Sengaja TIDAK memicu quote ulang: harga tidak bergantung pada kebutuhan, dan
    // menghapus quote yang sah akan memaksa penumpang menunggu perhitungan yang
    // hasilnya sama. Quote hanya diminta ulang ketika sesuatu yang mempengaruhi
    // tarif berubah.
    fun toggleAccessibilityNeed(code: String) {
        val normalized = code.trim().lowercase()
        if (normalized.isEmpty()) return
        _uiState.update(_uiState.value) { state ->
            val next = if (normalized in state.accessibilityNeeds) {
                state.accessibilityNeeds - normalized
            } else {
                state.accessibilityNeeds + normalized
            }
            state.copy(accessibilityNeeds = next)
        }
    }

    private fun requestQuote() {
        val pickup = _uiState.value.pickup ?: return
        val dropoff = _uiState.value.dropoff ?: return
        val selected = _uiState.value.selectedClass ?: return
        viewModelScope.launch {
            repository.requestQuote(
                RideQuoteRequest(
                    pickupLat = pickup.lat,
                    pickupLng = pickup.lng,
                    dropoffLat = dropoff.lat,
                    dropoffLng = dropoff.lng,
                    serviceClass = selected.serviceClass,
                    promoCode = _uiState.value.promoCode,
                ),
            ).onSuccess { quote ->
                _uiState.update(_uiState.value) {
                    it.copy(
                        state = RideBookingPolicy.BookingState.CONFIRM,
                        quote = quote,
                        quoteFingerprint = RideBookingPolicy.quoteInputFingerprint(
                            pickup.lat, pickup.lng, dropoff.lat, dropoff.lng,
                            selected.serviceClass, it.promoCode,
                        ),
                    )
                }
            }.onFailure { error ->
                _uiState.update(_uiState.value) {
                    it.copy(
                        state = RideBookingPolicy.BookingState.CLASS_SELECT,
                        errorMessage = error.message ?: "fare_unavailable",
                    )
                }
            }
        }
    }

    /**
     * Kirim order. Key idempotency dipertahankan antar retry; berputar hanya
     * bila percobaan sebelumnya gagal atau quote berubah.
     */
    fun confirmBooking() {
        val current = _uiState.value
        val gate = RideBookingPolicy.evaluateConfirmGate(
            state = current.state,
            isOnline = true,
            inRideGeofence = current.inRideGeofence,
            quote = current.quote,
            nowMillis = nowMillis(),
        )
        if (!gate.enabled) {
            _uiState.update(current) { it.copy(disabledReason = gate.disabledReason) }
            return
        }
        val quote = current.quote ?: return
        val selected = current.selectedClass ?: return
        val pickup = current.pickup ?: return
        val dropoff = current.dropoff ?: return

        // F6: pesanan untuk orang lain ditolak lebih awal di klien supaya
        // pengguna tidak menunggu sampai server menolak. Server tetap memvalidasi
        // ulang — ini kenyamanan, bukan pengganti aturan.
        passengerValidationError(current)?.let { message ->
            _uiState.update(_uiState.value) { it.copy(errorMessage = message) }
            return
        }
        val bookingForOther = current.passengerRelationship != null &&
            current.passengerRelationship != "self"

        _uiState.update(current) { it.copy(state = RideBookingPolicy.BookingState.SUBMITTING) }
        viewModelScope.launch {
            val key = RideBookingPolicy.idempotencyKeyForAttempt(current.idempotencyKey, keyFactory)
            repository.createRideOrder(
                key,
                CreateRideOrderRequest(
                    estimateId = quote.estimateId,
                    itemDescription = "ride_hailing",
                    quoteInputFingerprint = quote.inputFingerprint,
                    quoteSnapshotHash = quote.snapshotHash,
                    pickupAddress = pickup.address,
                    pickupLat = pickup.lat,
                    pickupLng = pickup.lng,
                    dropoffAddress = dropoff.address,
                    dropoffLat = dropoff.lat,
                    dropoffLng = dropoff.lng,
                    // Dikirim hanya bila memang memesan untuk orang lain; jalur
                    // untuk diri sendiri tetap mengirim request yang sama persis
                    // seperti sebelumnya.
                    passengerRelationship = if (bookingForOther) current.passengerRelationship else null,
                    passengerName = if (bookingForOther) current.passengerName.trim() else null,
                    passengerPhone = if (bookingForOther) current.passengerPhone.trim() else null,
                    passengerConsent = bookingForOther && current.passengerConsent,
                    // L14: hanya dikirim bila penumpang benar-benar menyatakan
                    // kebutuhan. Set kosong dikirim sebagai null supaya jalur tanpa
                    // kebutuhan tetap identik dengan request sebelumnya.
                    rideAccessibilityNeeds = current.accessibilityNeeds
                        .takeIf { it.isNotEmpty() }
                        ?.sorted(),
                ),
            ).onSuccess { created ->
                funnel.record(
                    RideFunnelTelemetry.CONFIRMED,
                    RideFunnelTelemetry.attributes(selected.serviceClass),
                )
                _uiState.update(_uiState.value) {
                    // Percobaan selesai: key direset agar percobaan berikutnya
                    // (order baru) selalu punya key baru.
                    it.copy(
                        state = RideBookingPolicy.BookingState.SUBMITTING,
                        idempotencyKey = null,
                        errorMessage = null,
                        createdOrderId = created.orderId,
                    )
                }
            }.onFailure { error ->
                funnel.record(
                    RideFunnelTelemetry.ERROR,
                    RideFunnelTelemetry.attributes(serviceClass = selected.serviceClass),
                )
                _uiState.update(_uiState.value) {
                    it.copy(
                        state = RideBookingPolicy.BookingState.CONFIRM,
                        // Key lama dipertahankan agar retry memakai key yang
                        // sama (idempoten) bila kegagalannya ambigu.
                        idempotencyKey = key,
                        errorMessage = error.message ?: "order_failed",
                    )
                }
            }
        }
    }

    // Order yang sudah dibuat hanya boleh memicu navigasi sekali. ViewModel
    // dipakai bersama sepanjang alur booking, jadi id-nya wajib dikonsumsi.
    fun consumeCreatedOrderId(): String? {
        val orderId = _uiState.value.createdOrderId ?: return null
        _uiState.update(_uiState.value) { it.copy(createdOrderId = null) }
        return orderId
    }

    private inline fun MutableStateFlow<UiState>.update(
        current: UiState,
        block: (UiState) -> UiState,
    ) {
        value = block(current)
    }
}
