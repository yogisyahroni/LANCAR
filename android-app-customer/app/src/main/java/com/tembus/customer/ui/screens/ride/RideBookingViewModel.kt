package com.tembus.customer.ui.screens.ride

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.customer.data.model.CreateRideOrderRequest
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
    ) {
        val inRideGeofence: Boolean get() = quote != null || classes.isNotEmpty()
    }

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    /** Injeksi waktu untuk test (default: system clock). */
    internal var nowMillis: () -> Long = { System.currentTimeMillis() }

    /** Injeksi pabrik idempotency key untuk test deterministik. */
    internal var keyFactory: () -> String = { UUID.randomUUID().toString() }

    /** RH-023 C1/C2: ubah teks alamat tanpa memicu quote. */
    fun onPickupQueryChange(value: String) {
        _uiState.update(_uiState.value) { it.copy(pickupQuery = value, pickup = null, locationError = null) }
    }

    fun onDropoffQueryChange(value: String) {
        _uiState.update(_uiState.value) { it.copy(dropoffQuery = value, dropoff = null, locationError = null) }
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
