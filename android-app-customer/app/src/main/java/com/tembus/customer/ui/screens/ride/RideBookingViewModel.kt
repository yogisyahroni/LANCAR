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
    ) {
        val inRideGeofence: Boolean get() = quote != null || classes.isNotEmpty()
    }

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    /** Injeksi waktu untuk test (default: system clock). */
    internal var nowMillis: () -> Long = { System.currentTimeMillis() }

    /** Injeksi pabrik idempotency key untuk test deterministik. */
    internal var keyFactory: () -> String = { UUID.randomUUID().toString() }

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
                    RideFunnelTelemetry.attributes(created.orderId, selected.serviceClass),
                )
                _uiState.update(_uiState.value) {
                    // Percobaan selesai: key direset agar percobaan berikutnya
                    // (order baru) selalu punya key baru.
                    it.copy(
                        state = RideBookingPolicy.BookingState.SUBMITTING,
                        idempotencyKey = null,
                        errorMessage = null,
                    )
                }
                _orderCreated = created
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

    private var _orderCreated: com.tembus.customer.data.model.RideOrderCreated? = null
    val orderCreated: com.tembus.customer.data.model.RideOrderCreated? get() = _orderCreated

    fun consumeCreatedOrder(): com.tembus.customer.data.model.RideOrderCreated? {
        val created = _orderCreated
        _orderCreated = null
        return created
    }

    private inline fun MutableStateFlow<UiState>.update(
        current: UiState,
        block: (UiState) -> UiState,
    ) {
        value = block(current)
    }
}
