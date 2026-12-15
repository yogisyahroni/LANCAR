package com.tembus.courier.ui.screens.service

import android.graphics.Bitmap
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.tembus.courier.data.repository.OrderRepository
import com.tembus.courier.data.repository.ServiceReportProofDraftStore
import com.tembus.courier.data.repository.ServiceReportProofUploader
import com.tembus.courier.data.repository.RoadsideRepository
import com.tembus.courier.data.model.distanceKmValue
import com.tembus.courier.data.model.cleanPayoutIdr
import com.tembus.courier.data.model.estimatedNetEarningsIdr
import com.tembus.courier.data.model.RoadsideVehicleDetails
import com.tembus.courier.data.model.RoadsideVehicleVerificationDraft
import com.tembus.courier.domain.TowingFlowResolver
import com.tembus.courier.domain.TowingStage
import com.tembus.courier.domain.TowingNextActionType
import com.tembus.courier.ui.components.service.EarningsData
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import javax.inject.Inject

data class TowingFlowUiState(
    val isLoading: Boolean = false,
    val currentStepIndex: Int = 0,
    val title: String = "",
    val instruction: String = "",
    val isCompleted: Boolean = false,
    val nextActionLabel: String = "",
    val nextActionType: TowingNextActionType = TowingNextActionType.NONE,
    val stage: TowingStage = TowingStage.NAVIGATING_TO_PICKUP,
    val earnings: EarningsData? = null,
    val error: String? = null,
    // Info pelanggan untuk halaman arrived: nama dan alamat saja.
    //
    // Nomor telepon pelanggan SENGAJA tidak ada di sini. Kontak antara kurir dan
    // pelanggan hanya lewat chat dan telepon di aplikasi; nomor pribadi tidak
    // pernah dikirim ke device kurir. Nomor tetap disimpan server untuk
    // verifikasi identitas.
    val customerName: String = "",
        val activeAddress: String = "",
        val pickupAddress: String = "",
        val dropoffAddress: String = "",
        // Resi publik (TMBSxxxxxx) — tampil utk kurir/customer, bukan UUID panjang
                val orderNumber: String = "",
                // Titik lokasi layanan (soft-gate arrival 100m)
                val pickupLatitude: Double? = null,
                val pickupLongitude: Double? = null,
                val inspectionBeforePhotoUrl: String? = null,
                val loadingPhotoUrl: String? = null,
                val unloadingPhotoUrl: String? = null,
                val customerVehicle: RoadsideVehicleDetails? = null,
                val verificationSubmitting: Boolean = false,
                val vehicleVerified: Boolean = false
            )

@HiltViewModel
class TowingFlowViewModel @Inject constructor(
    private val orderRepository: OrderRepository,
    private val proofUploader: ServiceReportProofUploader,
    private val proofDraftStore: ServiceReportProofDraftStore,
    private val roadsideRepository: RoadsideRepository
) : ViewModel() {

    private var orderId: String = ""

    private val _uiState = MutableStateFlow(TowingFlowUiState())
    val uiState: StateFlow<TowingFlowUiState> = _uiState.asStateFlow()

    fun loadOrder(orderId: String) {
        this.orderId = orderId
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true) }

            try {
                val order = orderRepository.getOrderById(orderId)
                if (order != null) {
                    val flowState = TowingFlowResolver.resolve(order)
                    val distKm = order.distanceKmValue()
                    val payout = order.estimatedNetEarningsIdr().toLong()
                    val pb = order.pricingBreakdown
                                                        val serviceFee = (pb?.serviceFeeIdr ?: 0).toLong()
                                                        val travelFee = (pb?.travelFeeIdr ?: 0).toLong()
                                                        // Komisi platform: pct dinamis dari admin (platform_commission_percent).
                                                                                            // Order lama tanpa field -> fallback 20 (default bisnis).
                                                                                            val platformPct = pb?.platformCommissionPct?.takeIf { it > 0 } ?: 20.0
                                                        val platformCommissionAmt = Math.ceil(travelFee * platformPct / 100)
                                                            .toLong()
                                                        // Biaya layanan platform (fixed, dibayar customer — bukan pendapatan kurir)
                                                        val platformServiceFee = (pb?.platformFeeIdr ?: 0).toLong()
                                                        val baseFare = (pb?.baseFareIdr ?: 0).toLong()
                                                        val perKmRate = (pb?.perKmIdr ?: 0).toLong()
                    val activeAddress = when (flowState.stage) {
                        TowingStage.IN_TRANSIT,
                        TowingStage.ARRIVED_AT_DROPOFF,
                        TowingStage.UNLOADING,
                        TowingStage.COMPLETED -> flowState.dropoffAddress
                        else -> flowState.pickupAddress
                    }

                    _uiState.update {
                                            it.copy(
                                                isLoading = false,
                                                currentStepIndex = flowState.currentStepIndex,
                                                title = flowState.title,
                                                instruction = flowState.instruction,
                                                isCompleted = flowState.stage == TowingStage.COMPLETED,
                                                nextActionLabel = flowState.nextAction.label,
                                                nextActionType = flowState.nextAction.type,
                                                stage = flowState.stage,
                                                 customerName = order.customerName,
                                                                             activeAddress = activeAddress,
                                                                             pickupAddress = flowState.pickupAddress,
                                                                             dropoffAddress = flowState.dropoffAddress,
                                                 customerVehicle = order.vehicleDetails,
                                                vehicleVerified = flowState.stage != TowingStage.VERIFY_IDENTITY && flowState.stage != TowingStage.INSPECT_VEHICLE,
                                                                                                                                                        orderNumber = order.orderNumber.orEmpty(),
                                                                                                                                                        pickupLatitude = order.pickupLatitude,
                                                                                                                                                        pickupLongitude = order.pickupLongitude,
                                                inspectionBeforePhotoUrl = proofDraftStore.getBeforePhotoUrl(orderId, "towing"),
                                                loadingPhotoUrl = proofDraftStore.getProofUrl(orderId, "towing", "loading_photo"),
                                                unloadingPhotoUrl = proofDraftStore.getProofUrl(orderId, "towing", "unloading_photo"),
                                                earnings = EarningsData(
                                                            serviceFee = serviceFee,
                                                            baseFee = baseFare,
                                                            perKmRate = perKmRate,
                                                            distanceKm = distKm,
                                                            travelFee = travelFee,
                                                            tollCost = 0,
                                                            platformCommissionPct = platformPct,
                                                            platformCommissionAmt = platformCommissionAmt,
                                                            platformServiceFee = platformServiceFee,
                                                            estimatedNetEarnings = serviceFee + travelFee - platformCommissionAmt,
                                                            settlementModel = "per_km"
                                                        )
                        )
                    }
                } else {
                    _uiState.update {
                        it.copy(isLoading = false, error = "Order tidak ditemukan")
                    }
                }
            } catch (e: Exception) {
                _uiState.update {
                    it.copy(isLoading = false, error = e.message ?: "Gagal memuat data")
                }
            }
        }
    }

    fun handleNextAction(actionType: TowingNextActionType) {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true) }

            try {
                val order = orderRepository.getOrderById(orderId) ?: run {
                    _uiState.update { it.copy(isLoading = false, error = "Order tidak ditemukan") }
                    return@launch
                }

                when (actionType) {
                    TowingNextActionType.ACCEPT_OFFER -> {
                        orderRepository.acceptOnDemandOffer(order)
                            .onSuccess {
                                orderRepository.updateOrderStatus(orderId, "arriving")
                            }
                    }
                    TowingNextActionType.NAVIGATE_TO_PICKUP -> {
                        orderRepository.updateOrderStatus(orderId, "arrived_pickup")
                    }
                    TowingNextActionType.ARRIVED_AT_PICKUP -> {
                        // Skip face check — advance directly to verifying
                        orderRepository.updateOrderStatus(orderId, "verifying")
                    }
                    TowingNextActionType.VERIFY_FACE -> {
                        _uiState.update {
                            it.copy(
                                isLoading = false,
                                error = "Verifikasi wajah wajib dilakukan dari layar kamera."
                            )
                        }
                    }
                    TowingNextActionType.CAPTURE_INSPECTION -> {
                        _uiState.update {
                            it.copy(
                                isLoading = false,
                                error = "Foto inspeksi awal kendaraan wajib diambil sebelum loading."
                            )
                        }
                    }
                    TowingNextActionType.START_LOADING -> {
                        orderRepository.updateOrderStatus(orderId, "loading")
                    }
                    TowingNextActionType.START_TRANSIT -> {
                        orderRepository.updateOrderStatus(orderId, "in_transit")
                    }
                    TowingNextActionType.ARRIVED_AT_DROPOFF -> {
                        orderRepository.updateOrderStatus(orderId, "arrived_dropoff")
                    }
                    TowingNextActionType.START_UNLOADING -> {
                        orderRepository.updateOrderStatus(orderId, "unloading")
                    }
                    TowingNextActionType.CAPTURE_COMPLETION -> {
                        val reportRequest = mapOf(
                            "order_id" to orderId,
                            "service_type" to "towing",
                            "completed_at" to utcNowRfc3339()
                        )
                        orderRepository.createTowingReport(orderId, reportRequest)
                            .onSuccess {
                                orderRepository.updateOrderStatus(orderId, "completed")
                            }
                    }
                    TowingNextActionType.CONTACT_SUPPORT -> { /* handled by UI */ }
                    TowingNextActionType.NONE -> {}
                }

                loadOrder(orderId)
            } catch (e: Exception) {
                _uiState.update {
                    it.copy(isLoading = false, error = e.message ?: "Gagal menjalankan aksi")
                }
            }
        }
    }

    private fun utcNowRfc3339(): String {
        return SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply {
            timeZone = TimeZone.getTimeZone("UTC")
        }.format(Date())
    }

    fun captureInspection(beforePhoto: Bitmap, verification: RoadsideVehicleVerificationDraft? = null) {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, error = null) }
            if (verification != null && !_uiState.value.vehicleVerified) {
                _uiState.update { it.copy(verificationSubmitting = true) }
                val verificationResult = roadsideRepository.submitVehicleVerification(
                    orderId = orderId,
                    serviceType = "towing",
                    matched = verification.matched,
                    observedType = verification.observedType,
                    observedMake = verification.observedMake,
                    observedModel = verification.observedModel,
                    observedPlate = verification.observedPlate,
                    notes = verification.notes,
                    photo = beforePhoto
                )
                if (verificationResult.isFailure) {
                    _uiState.update { it.copy(isLoading = false, verificationSubmitting = false, error = verificationResult.exceptionOrNull()?.message ?: "Verifikasi kendaraan gagal disimpan.") }
                    return@launch
                }
                _uiState.update { it.copy(verificationSubmitting = false, vehicleVerified = true) }
            }
            val uploadResult = proofUploader.upload(
                orderId = orderId,
                serviceType = "towing",
                proofType = "vehicle_photo_before",
                bitmap = beforePhoto
            )
            if (uploadResult.isFailure) {
                _uiState.update {
                    it.copy(
                        isLoading = false,
                        error = uploadResult.exceptionOrNull()?.message ?: "Foto inspeksi awal kendaraan belum berhasil diunggah."
                    )
                }
                return@launch
            }

            val photoUrl = uploadResult.getOrNull().orEmpty()
            proofDraftStore.saveBeforePhotoUrl(orderId, "towing", photoUrl)
            orderRepository.updateOrderStatus(orderId, "loading")
            loadOrder(orderId)
        }
    }

    fun captureLoading(loadingPhoto: Bitmap) {
        captureProofAndAdvance(loadingPhoto, "loading_photo", "in_transit")
    }

    fun captureUnloading(unloadingPhoto: Bitmap) {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, error = null) }
            val uploadResult = proofUploader.upload(orderId, "towing", "unloading_photo", unloadingPhoto)
            if (uploadResult.isFailure) {
                _uiState.update { it.copy(isLoading = false, error = uploadResult.exceptionOrNull()?.message ?: "Foto unloading belum berhasil diunggah.") }
                return@launch
            }
            proofDraftStore.saveProofUrl(orderId, "towing", "unloading_photo", uploadResult.getOrNull().orEmpty())
            _uiState.update { it.copy(isLoading = false, unloadingPhotoUrl = uploadResult.getOrNull()) }
            loadOrder(orderId)
        }
    }

    private fun captureProofAndAdvance(photo: Bitmap, proofType: String, nextStatus: String) {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, error = null) }
            val uploadResult = proofUploader.upload(orderId, "towing", proofType, photo)
            if (uploadResult.isFailure) {
                _uiState.update { it.copy(isLoading = false, error = uploadResult.exceptionOrNull()?.message ?: "Bukti loading belum berhasil diunggah.") }
                return@launch
            }
            proofDraftStore.saveProofUrl(orderId, "towing", proofType, uploadResult.getOrNull().orEmpty())
            orderRepository.updateOrderStatus(orderId, nextStatus)
            loadOrder(orderId)
        }
    }
}
