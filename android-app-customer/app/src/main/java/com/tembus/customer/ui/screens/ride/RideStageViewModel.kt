package com.tembus.customer.ui.screens.ride

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.customer.data.model.RIDE_AUDIO_POLICY_VERSION
import com.tembus.customer.data.repository.RideStageRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/**
 * RH-024 (paket 06): ViewModel stage order ride untuk layar pencarian,
 * driver-found, dan complete. Realtime lewat socket tetap jalur utama
 * (SocketManager + RealtimeEventVersionStore); polling di sini adalah
 * cadangan sesuai pola TrackingPollingPolicy.
 */
@HiltViewModel
class RideStageViewModel @Inject constructor(
    private val repository: RideStageRepository,
    // UX-RIDE-1: funnel sink — event DRIVER_FOUND/COMPLETED/CANCELLED kini
    // direkam di satu sumber (VM) alih-alih hanya didefinisikan di telemetri.
    private val funnel: RideFunnelSink,
) : ViewModel() {

    data class UiState(
        val orderId: String? = null,
        val stage: RideFlowResolver.RideStage = RideFlowResolver.RideStage.UNKNOWN,
        val driverName: String? = null,
        val driverRating: Double? = null,
        val vehiclePlate: String? = null,
        val vehicleModel: String? = null,
        // RH-011: PIN naik hanya diisi server saat driver_arrived.
        val boardingPin: String? = null,
        // Tarif final dari settlement server (C9), bukan hitungan klien.
        val finalTotalIdr: Long? = null,
        // L6: struk terperinci dari server. Null berarti belum tersedia —
        // layar menampilkan total saja, bukan mengarang perincian.
        val receipt: com.tembus.customer.data.model.RideReceipt? = null,
        // ETA dari server (C6). Null berarti server belum punya estimasi.
        val etaMinutes: Int? = null,
        // F8: status rekaman audio dua pihak. Null selama belum pernah
        // berhasil dibaca; `enabled == false` berarti fitur mati di server.
        val audio: com.tembus.customer.data.model.RideAudioStatusView? = null,
        val audioConsentSubmitting: Boolean = false,
        val audioConsentError: String? = null,
        val errorMessage: String? = null,
    )

    private val _uiState = MutableStateFlow(UiState())
    val uiState: StateFlow<UiState> = _uiState.asStateFlow()

    /** RH-025 C12: status pembatalan yang ditampilkan dialog. */
    data class CancelUiState(
        val submitting: Boolean = false,
        val errorMessage: String? = null,
        val cancelled: Boolean = false,
    )

    private val _cancelState = MutableStateFlow(CancelUiState())
    val cancelState: StateFlow<CancelUiState> = _cancelState.asStateFlow()

    /**
     * Key stabil per percobaan batal (RH-021 AC2): dibuat sekali saat percobaan
     * pertama dan dipakai ulang pada retry, sehingga tap ganda tidak membuat
     * dua permintaan batal.
     */
    private var cancelIdempotencyKey: String? = null

    /** Interval polling cadangan. Mengikuti pola TrackingPollingPolicy. */
    internal var pollIntervalMillis: Long = 5_000L

    private var pollJob: Job? = null
    private var lastEventVersion: Long? = null
    private var driverFoundEvent = false
    private var tripCompletedEvent = false

    fun start(orderId: String) {
        if (_uiState.value.orderId == orderId && pollJob?.isActive == true) return
        _uiState.value = _uiState.value.copy(orderId = orderId)
        pollJob?.cancel()
        pollJob = viewModelScope.launch {
            while (true) {
                fetchTracking(orderId)
                fetchAudioStatus(orderId)
                delay(pollIntervalMillis)
            }
        }
    }

    fun stop() {
        pollJob?.cancel()
        pollJob = null
    }

    /**
     * Event realtime dari SocketManager; versi dinilai lewat
     * RideFlowResolver.acceptEventVersion agar event tak berurutan tidak
     * mengembalikan UI ke stage lama.
     */
    fun onRealtimeStatus(orderId: String, status: String, eventVersion: Long?) {
        if (orderId != _uiState.value.orderId) return
        val acceptance = RideFlowResolver.acceptEventVersion(orderId, eventVersion ?: -1L, lastEventVersion)
        if (!acceptance.accepted) return
        lastEventVersion = eventVersion
        applyStage(status)
    }

    fun refresh(orderId: String) {
        viewModelScope.launch { fetchTracking(orderId) }
    }

    private suspend fun fetchTracking(orderId: String) {
        repository.trackingDetail(orderId)
            .onSuccess { detail ->
                val order = detail.order
                applyStage(order.status)
                _uiState.value = _uiState.value.copy(
                    driverName = order.courierName?.takeIf { it.isNotBlank() },
                    driverRating = order.courierRating,
                    vehiclePlate = order.courierPlate?.takeIf { it.isNotBlank() },
                    vehicleModel = order.courierVehicle?.takeIf { it.isNotBlank() },
                    // RH-011: PIN hanya dikirim server saat driver_arrived;
                    // selain status itu nilainya null dan kartu PIN hilang.
                    boardingPin = order.boardingPin?.takeIf { it.isNotBlank() },
                    finalTotalIdr = order.totalPriceIdr,
                    etaMinutes = order.etaMinutes ?: detail.tracking?.etaMinutes,
                )
                // L6: struk hanya bermakna setelah perjalanan selesai. Diambil
                // terpisah dan kegagalannya TIDAK dianggap error layar: struk yang
                // belum terbit bukan alasan menyembunyikan total yang sudah ada.
                if (RideFlowResolver.resolveStage(order.status) == RideFlowResolver.RideStage.COMPLETE) {
                    repository.rideReceipt(orderId).onSuccess { receipt ->
                        _uiState.value = _uiState.value.copy(receipt = receipt)
                    }
                }
            }
            .onFailure { error ->
                _uiState.value = _uiState.value.copy(
                    errorMessage = error.message ?: "tracking_unavailable",
                )
            }
    }

    /**
     * F8: status rekaman hanya pelengkap layar. Kegagalan baca tidak boleh
     * menampilkan error tracking, dan tidak boleh memunculkan kontrol apa pun:
     * tanpa status dari server, klien tidak punya dasar menampilkan indikator.
     */
    private suspend fun fetchAudioStatus(orderId: String) {
        repository.audioRecordingStatus(orderId).onSuccess { status ->
            _uiState.value = _uiState.value.copy(audio = status)
        }
    }

    /**
     * F8: persetujuan customer. Versi kebijakan dikirim dari klien karena
     * server menyimpan teks yang disetujui pada versi itu. Server tetap
     * memutuskan boleh merekam atau tidak; hasil di sini hanya "tercatat".
     */
    fun consentToRecording(orderId: String) {
        if (_uiState.value.audioConsentSubmitting) return
        _uiState.value = _uiState.value.copy(
            audioConsentSubmitting = true,
            audioConsentError = null,
        )
        viewModelScope.launch {
            repository.consentToAudioRecording(
                orderId = orderId,
                policyVersion = RIDE_AUDIO_POLICY_VERSION,
            ).fold(
                onSuccess = {
                    _uiState.value = _uiState.value.copy(audioConsentSubmitting = false)
                    fetchAudioStatus(orderId)
                },
                onFailure = { error ->
                    _uiState.value = _uiState.value.copy(
                        audioConsentSubmitting = false,
                        audioConsentError = error.message ?: "audio_consent_failed",
                    )
                },
            )
        }
    }

    private fun applyStage(status: String?) {
        val stage = RideFlowResolver.resolveStage(status)
        if (stage == RideFlowResolver.RideStage.UNKNOWN) return
        _uiState.value = _uiState.value.copy(stage = stage, errorMessage = null)
        if (stage == RideFlowResolver.RideStage.WAITING_ARRIVAL && !driverFoundEvent) {
            // Funnel: driver ditemukan (RH-022) — diumumkan sekali.
            driverFoundEvent = true
            funnel.record(RideFunnelTelemetry.DRIVER_FOUND, RideFunnelTelemetry.attributes())
        }
        if (stage == RideFlowResolver.RideStage.COMPLETE && !tripCompletedEvent) {
            // UX-RIDE-1: event COMPLETED sebelumnya tidak pernah terekam.
            tripCompletedEvent = true
            funnel.record(RideFunnelTelemetry.COMPLETED, RideFunnelTelemetry.attributes())
        }
    }

    /** Konsumsi sekali oleh layar untuk event telemetri driver found. */
    fun consumeDriverFoundEvent(): Boolean {
        val value = driverFoundEvent
        driverFoundEvent = false
        return value
    }

    /**
     * RH-025 C12: batalkan perjalanan dengan alasan dari
     * [RideCancellationPolicy]. Alasan diteruskan apa adanya ke server; klien
     * tidak menghitung biaya apa pun.
     */
    fun cancelRide(orderId: String, reasonId: String) {
        if (_cancelState.value.submitting) return
        val reason = reasonId.trim().ifEmpty { RideCancellationPolicy.defaultReasonId() }
        cancelIdempotencyKey = RideCancellationPolicy.idempotencyKeyForAttempt(cancelIdempotencyKey) {
            "customer-ride-cancel-$orderId-" + java.util.UUID.randomUUID()
        }
        _cancelState.value = CancelUiState(submitting = true)
        viewModelScope.launch {
            val key = cancelIdempotencyKey.orEmpty()
            repository.cancelRide(orderId, reason, key).fold(
                onSuccess = {
                    _cancelState.value = CancelUiState(cancelled = true)
                    pollJob?.cancel()
                    pollJob = null
                    // UX-RIDE-1: pembatalan customer wajib terlihat di funnel.
                    funnel.record(RideFunnelTelemetry.CANCELLED, RideFunnelTelemetry.attributes())
                },
                onFailure = { error ->
                    _cancelState.value = CancelUiState(
                        errorMessage = error.message ?: "cancel_failed",
                    )
                    // Key dipertahankan hanya untuk kegagalan yang memang layak
                    // dicoba ulang; kegagalan final memutar key baru.
                    if (!RideCancellationPolicy.isRetryableFailure(error.message)) {
                        cancelIdempotencyKey = null
                    }
                },
            )
        }
    }
}
