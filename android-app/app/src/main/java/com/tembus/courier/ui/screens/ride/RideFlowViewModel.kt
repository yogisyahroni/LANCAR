package com.tembus.courier.ui.screens.ride

import android.content.Context
import android.media.MediaRecorder
import android.os.Build
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.courier.data.model.Order
import com.tembus.courier.data.model.RideAudioStatusView
import com.tembus.courier.data.model.estimatedNetEarningsIdr
import com.tembus.courier.data.repository.OrderRepository
import com.tembus.courier.data.repository.ServerStatusRejection
import com.tembus.courier.domain.CourierFlowResolver
import com.tembus.courier.domain.CourierFlowState
import com.tembus.courier.domain.CourierNextActionType
import com.tembus.courier.domain.CourierStage
import com.tembus.courier.domain.RideAudioPolicy
import com.tembus.courier.domain.RideBoardingPinFailure
import com.tembus.courier.domain.RideBoardingPinPolicy
import com.tembus.courier.domain.RideOfferPolicy
import com.tembus.courier.domain.RidePassengerRatingPolicy
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.io.File
import java.time.Instant
import javax.inject.Inject

private const val MAX_RATING_COMMENT_STORED = RidePassengerRatingPolicy.MAX_COMMENT_CHARS + 2

/** Persetujuan penumpang datang dari perangkat lain, jadi status dibaca ulang. */
private const val AUDIO_POLL_INTERVAL_MS = 5_000L

data class RideFlowUiState(
    val isLoading: Boolean = true,
    val orderNumber: String = "",
    val stage: CourierStage = CourierStage.PENDING_OFFER,
    val title: String = "",
    val instruction: String = "",
    val nextActionType: CourierNextActionType = CourierNextActionType.NONE,
    val nextActionLabel: String = "",
    val nextActionHelper: String = "",
    val activeAddress: String = "",
    val activeAddressLabel: String = "",
    val targetIsPickup: Boolean = true,
    val pickupAddress: String = "",
    val destinationArea: String = "",
    val customerName: String = "",
    val fareIdr: Long = 0L,
    val pinEntry: String = "",
    val pinFailure: RideBoardingPinFailure = RideBoardingPinFailure.NONE,
    val pinSubmitting: Boolean = false,
    val pinLocked: Boolean = false,
    val pinAttemptsUsed: Int = 0,
    val ratingScore: Int = 0,
    val ratingTags: Set<String> = emptySet(),
    val ratingComment: String = "",
    val ratingSubmitting: Boolean = false,
    val ratingHandled: Boolean = false,
    val completed: Boolean = false,
    val audio: RideAudioStatusView? = null,
    val audioConsentSubmitting: Boolean = false,
    val audioBusy: Boolean = false,
    val audioRecordingStartedAtMs: Long? = null,
    val audioPendingUpload: Boolean = false,
    val audioError: String? = null,
    val error: String? = null
) {
    val pinMessage: String
        get() = RideBoardingPinPolicy.message(pinFailure, pinAttemptsUsed)

    val canSubmitPin: Boolean
        get() = RideBoardingPinPolicy.canSubmit(pinEntry, pinSubmitting, pinLocked)

    val ratingCommentError: String?
        get() = RidePassengerRatingPolicy.commentError(ratingComment)

    val canSubmitRating: Boolean
        get() = RidePassengerRatingPolicy.canSubmit(
            score = ratingScore,
            comment = ratingComment,
            submitting = ratingSubmitting,
            handled = ratingHandled
        )

    /** Kartu audio hanya muncul saat server menyatakan fitur aktif. */
    val audioVisible: Boolean
        get() = audio?.enabled == true

    val audioConsentGiven: Boolean
        get() = audio?.courierConsented == true

    val audioRecordingActive: Boolean
        get() = audioRecordingStartedAtMs != null

    val canStartAudioRecording: Boolean
        get() = RideAudioPolicy.canStart(
            status = audio,
            stage = stage,
            busy = audioBusy || audioConsentSubmitting
        )
}

/**
 * RH-028: the driver-side ride screen backed by the single canonical state machine
 * in [CourierFlow]. No lifecycle rules live here — the ViewModel only feeds server
 * truth in and carries user intent out, so the state machine stays the one place
 * that decides what happens next.
 */
@HiltViewModel
class RideFlowViewModel @Inject constructor(
    private val orderRepository: OrderRepository,
    @ApplicationContext private val appContext: Context
) : ViewModel() {

    private var orderId: String = ""

    private var audioPollJob: Job? = null
    private var recorder: MediaRecorder? = null
    private var recordingFile: File? = null
    private var recordingStartedAtMs: Long = 0L

    private val _uiState = MutableStateFlow(RideFlowUiState())
    val uiState: StateFlow<RideFlowUiState> = _uiState.asStateFlow()

    fun loadOrder(orderId: String) {
        this.orderId = orderId
        refresh()
        audioPollJob?.cancel()
        audioPollJob = viewModelScope.launch {
            while (isActive) {
                loadAudioStatus()
                delay(AUDIO_POLL_INTERVAL_MS)
            }
        }
    }

    private fun refresh() {
        viewModelScope.launch {
            val order = orderRepository.getOrderById(orderId)
            if (order == null) {
                _uiState.update {
                    it.copy(isLoading = false, error = "Perjalanan tidak ditemukan di perangkat ini.")
                }
                return@launch
            }
            _uiState.update { it.merge(order) }
        }
    }

    fun onPinInput(raw: String) {
        val normalized = RideBoardingPinPolicy.normalizeInput(raw)
        _uiState.update {
            it.copy(
                pinEntry = normalized,
                // Typing again clears the previous verdict, so a stale "tidak cocok"
                // does not sit under a PIN the driver already corrected.
                pinFailure = if (it.pinFailure == RideBoardingPinFailure.INVALID) {
                    RideBoardingPinFailure.NONE
                } else {
                    it.pinFailure
                }
            )
        }
    }

    /**
     * Verifies the boarding PIN and starts the trip in one server call, because the
     * backend treats PIN verification *as* the driver_arrived -> on_trip edge.
     */
    fun submitPin() {
        val state = _uiState.value
        if (!state.canSubmitPin) return
        val pin = state.pinEntry
        _uiState.update { it.copy(pinSubmitting = true, error = null) }
        viewModelScope.launch {
            try {
                orderRepository.updateOrderStatus(orderId, "on_trip", boardingPin = pin)
                _uiState.update {
                    it.copy(
                        pinSubmitting = false,
                        pinEntry = "",
                        pinFailure = RideBoardingPinFailure.NONE,
                        pinAttemptsUsed = 0
                    )
                }
                refresh()
            } catch (e: ServerStatusRejection) {
                val failure = RideBoardingPinPolicy.fromHttpStatus(e.httpStatus)
                _uiState.update {
                    it.copy(
                        pinSubmitting = false,
                        pinFailure = failure,
                        pinLocked = failure == RideBoardingPinFailure.LOCKED,
                        pinAttemptsUsed = if (failure == RideBoardingPinFailure.INVALID) {
                            it.pinAttemptsUsed + 1
                        } else {
                            it.pinAttemptsUsed
                        },
                        // A wrong PIN is not an error banner; the field itself carries
                        // the message so the driver keeps looking at the keypad.
                        error = if (failure == RideBoardingPinFailure.SERVER_ERROR) e.message else null
                    )
                }
            } catch (e: Exception) {
                _uiState.update {
                    it.copy(
                        pinSubmitting = false,
                        pinFailure = RideBoardingPinFailure.SERVER_ERROR,
                        error = e.message ?: "Perjalanan belum bisa dimulai. Periksa koneksi."
                    )
                }
            }
        }
    }

    fun markArrived() = advance("driver_arrived")

    fun completeRide() = advance("completed")

    fun onRatingScore(score: Int) {
        _uiState.update { it.copy(ratingScore = score.coerceIn(1, 5)) }
    }

    fun onRatingTagToggle(code: String) {
        _uiState.update {
            it.copy(
                ratingTags = if (code in it.ratingTags) {
                    it.ratingTags - code
                } else {
                    it.ratingTags + code
                }
            )
        }
    }

    fun onRatingComment(text: String) {
        _uiState.update { it.copy(ratingComment = text.takeCodePoints(MAX_RATING_COMMENT_STORED)) }
    }

    fun submitRating() {
        val state = _uiState.value
        if (!state.canSubmitRating) return
        _uiState.update { it.copy(ratingSubmitting = true, error = null) }
        viewModelScope.launch {
            try {
                orderRepository.submitPassengerRating(
                    orderId = orderId,
                    score = state.ratingScore,
                    comment = state.ratingComment,
                    tags = state.ratingTags.toList()
                )
                closeAfterRating()
            } catch (e: ServerStatusRejection) {
                // 409 means the ride was already rated: on a retry the first
                // attempt did land, so the screen closes instead of asking again.
                if (e.httpStatus == 409) {
                    closeAfterRating()
                } else {
                    _uiState.update {
                        it.copy(
                            ratingSubmitting = false,
                            error = e.message ?: "Penilaian belum tersimpan. Coba lagi."
                        )
                    }
                }
            } catch (e: Exception) {
                _uiState.update {
                    it.copy(
                        ratingSubmitting = false,
                        error = e.message ?: "Penilaian belum tersimpan. Periksa koneksi."
                    )
                }
            }
        }
    }

    fun skipRating() {
        closeAfterRating()
    }

    private fun closeAfterRating() {
        _uiState.update { it.copy(ratingSubmitting = false, ratingHandled = true, completed = true) }
    }

    fun refreshAudio() {
        viewModelScope.launch { loadAudioStatus() }
    }

    /**
     * Status audio dibaca ulang berkala karena persetujuan penumpang dan tautan
     * insiden datang dari perangkat atau panel lain, bukan dari layar ini.
     */
    private suspend fun loadAudioStatus() {
        if (orderId.isBlank()) return
        val status = orderRepository.rideAudioStatus(orderId) ?: return
        _uiState.update { it.copy(audio = status) }
    }

    fun submitAudioConsent() {
        val state = _uiState.value
        if (!state.audioVisible || state.audioConsentSubmitting) return
        _uiState.update { it.copy(audioConsentSubmitting = true, audioError = null) }
        viewModelScope.launch {
            try {
                orderRepository.submitRideAudioConsent(orderId)
                _uiState.update { it.copy(audioConsentSubmitting = false) }
                loadAudioStatus()
            } catch (e: Exception) {
                _uiState.update {
                    it.copy(
                        audioConsentSubmitting = false,
                        audioError = e.message ?: "Persetujuan belum tersimpan. Coba lagi."
                    )
                }
            }
        }
    }

    fun startAudioRecording() {
        val state = _uiState.value
        if (!state.canStartAudioRecording) return
        _uiState.update { it.copy(audioBusy = true, audioError = null) }
        viewModelScope.launch {
            try {
                orderRepository.startRideAudioRecording(orderId)
                val startedAt = System.currentTimeMillis()
                val file = File(appContext.cacheDir, RideAudioPolicy.fileName(orderId, startedAt))
                val rec = newRecorder()
                rec.setAudioSource(MediaRecorder.AudioSource.MIC)
                rec.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
                rec.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
                rec.setOutputFile(file.absolutePath)
                rec.prepare()
                rec.start()
                recorder = rec
                recordingFile = file
                recordingStartedAtMs = startedAt
                _uiState.update {
                    it.copy(audioBusy = false, audioRecordingStartedAtMs = startedAt, audioPendingUpload = false)
                }
                loadAudioStatus()
            } catch (e: Exception) {
                releaseRecorder()
                _uiState.update {
                    it.copy(
                        audioBusy = false,
                        audioError = e.message ?: "Perekaman belum bisa dimulai. Coba lagi."
                    )
                }
            }
        }
    }

    /** Rekaman berhenti saat kurir menekan selesai atau layar perjalanan ditutup. */
    fun stopAudioRecording() {
        val startedAt = _uiState.value.audioRecordingStartedAtMs ?: return
        val file = recordingFile
        val rec = recorder
        recorder = null
        _uiState.update { it.copy(audioRecordingStartedAtMs = null) }
        if (file == null || rec == null) {
            uploadAudio(file, startedAt)
            return
        }
        val stopped = runCatching { rec.stop() }.isSuccess
        rec.release()
        if (!stopped || !file.exists() || file.length() <= 0L) {
            file.delete()
            recordingFile = null
            _uiState.update {
                it.copy(audioError = "Rekaman terlalu pendek. Mulai ulang perekaman.")
            }
            return
        }
        uploadAudio(file, startedAt)
    }

    fun retryAudioUpload() {
        val file = recordingFile ?: return
        if (!file.exists()) {
            recordingFile = null
            _uiState.update {
                it.copy(audioPendingUpload = false, audioError = "Berkas rekaman sudah tidak ada. Mulai ulang.")
            }
            return
        }
        uploadAudio(file, recordingStartedAtMs)
    }

    private fun uploadAudio(file: File?, startedAtMs: Long) {
        if (file == null) {
            _uiState.update { it.copy(audioPendingUpload = false) }
            return
        }
        _uiState.update { it.copy(audioBusy = true, audioError = null) }
        viewModelScope.launch {
            try {
                val durationSeconds = RideAudioPolicy.durationSeconds(System.currentTimeMillis() - startedAtMs)
                orderRepository.uploadRideAudioRecording(
                    orderId = orderId,
                    audioFile = file,
                    recordedAtIso = Instant.ofEpochMilli(startedAtMs).toString(),
                    durationSeconds = durationSeconds
                )
                file.delete()
                recordingFile = null
                _uiState.update { it.copy(audioBusy = false, audioPendingUpload = false) }
                loadAudioStatus()
            } catch (e: Exception) {
                recordingFile = file
                _uiState.update {
                    it.copy(
                        audioBusy = false,
                        audioPendingUpload = true,
                        audioError = e.message ?: "Rekaman belum terkirim. Coba unggah ulang."
                    )
                }
            }
        }
    }

    private fun newRecorder(): MediaRecorder =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            MediaRecorder(appContext)
        } else {
            @Suppress("DEPRECATION")
            MediaRecorder()
        }

    private fun releaseRecorder() {
        val rec = recorder ?: return
        recorder = null
        runCatching { rec.stop() }
        runCatching { rec.release() }
    }

    override fun onCleared() {
        audioPollJob?.cancel()
        releaseRecorder()
        recordingFile?.delete()
        recordingFile = null
        super.onCleared()
    }

    private fun advance(status: String) {
        viewModelScope.launch {
            _uiState.update { it.copy(error = null, pinSubmitting = true) }
            try {
                orderRepository.updateOrderStatus(orderId, status)
                _uiState.update { it.copy(pinSubmitting = false) }
                refresh()
            } catch (e: Exception) {
                _uiState.update {
                    it.copy(pinSubmitting = false, error = e.message ?: "Perubahan belum tersimpan. Coba lagi.")
                }
            }
        }
    }
}

/**
 * Everything shown on screen comes from the order plus the state machine. Destination
 * is the area only until the trip is actually accepted (decision 2.22), which is
 * enforced here by never reading the full address before [CourierStage.GOING_TO_PICKUP].
 */
private fun RideFlowUiState.merge(order: Order): RideFlowUiState {
    val flow: CourierFlowState = CourierFlowResolver.resolve(order = order)
    val destinationRevealed = flow.stage != CourierStage.PENDING_OFFER &&
        flow.stage != CourierStage.ASSIGNED &&
        flow.stage != CourierStage.CANCELLED
    return copy(
        isLoading = false,
        orderNumber = order.orderNumber.orEmpty().ifBlank { order.orderId.take(8) },
        stage = flow.stage,
        title = flow.title,
        instruction = flow.instruction,
        nextActionType = flow.nextAction.type,
        nextActionLabel = flow.nextAction.label,
        nextActionHelper = flow.nextAction.helperText,
        activeAddress = flow.activeAddress,
        activeAddressLabel = flow.activeAddressLabel,
        targetIsPickup = flow.targetIsPickup,
        pickupAddress = order.pickupAddress,
        destinationArea = if (destinationRevealed) {
            order.dropAddress
        } else {
            RideOfferPolicy.areaOnly(order.dropAddress)
        },
        customerName = order.customerName,
        fareIdr = order.estimatedNetEarningsIdr().toLong(),
        // The trip is not over for the driver until the passenger is rated or
        // skipped, so DELIVERED only closes the screen once the form is handled.
        completed = flow.stage == CourierStage.DELIVERED && ratingHandled,
        pinLocked = pinLocked || flow.stage == CourierStage.PICKUP_PIN_LOCKED,
        error = null
    )
}

/**
 * Trims by code point so a pasted emoji is never cut in half, and keeps a little
 * slack above the server ceiling so the "maksimal 500" hint can appear instead of
 * the extra text vanishing without explanation.
 */
private fun String.takeCodePoints(max: Int): String {
    val total = codePointCount(0, length)
    return if (total <= max) this else substring(0, offsetByCodePoints(0, max))
}
