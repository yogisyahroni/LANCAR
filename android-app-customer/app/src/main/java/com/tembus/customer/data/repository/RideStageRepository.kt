package com.tembus.customer.data.repository

import com.tembus.customer.data.model.OrderTrackingDetail
import com.tembus.customer.data.model.RideAudioConsentRequest
import com.tembus.customer.data.model.RideAudioStatusView
import com.tembus.customer.data.model.RideReceipt

/**
 * RH-024: kontrak data stage ride untuk layar searching/driver-found/
 * complete. Interface supaya ViewModel bisa dites tanpa Retrofit.
 */
interface RideStageRepository {
    suspend fun trackingDetail(orderId: String): Result<OrderTrackingDetail>

    /**
     * RH-025 C12: pembatalan ride dengan `Idempotency-Key` per percobaan
     * (RH-021 AC2). Server tetap otoritatif atas status akhir order.
     */
    suspend fun cancelRide(
        orderId: String,
        reason: String,
        idempotencyKey: String,
    ): Result<String>

    /**
     * L6 / Perpres 27/2026 Pasal 11 ayat (2): struk ride yang sudah final.
     *
     * Angkanya datang dari settlement server yang juga menulis jurnalnya, jadi
     * layar tidak pernah menghitung ulang tarif. Kegagalan di sini bukan alasan
     * menyembunyikan total yang sudah diketahui layar.
     */
    suspend fun rideReceipt(orderId: String): Result<RideReceipt>

    /**
     * F8: persetujuan customer. Server tetap yang menentukan boleh merekam
     * atau tidak; hasil di sini hanya "tercatat" atau gagal.
     */
    suspend fun consentToAudioRecording(orderId: String, policyVersion: String): Result<Unit>

    /**
     * F8: status rekaman dua pihak. `enabled == false` berarti fitur mati di
     * server dan layar tidak menampilkan indikator maupun tombol consent.
     */
    suspend fun audioRecordingStatus(orderId: String): Result<RideAudioStatusView>
}

class RetrofitRideStageRepository(
    private val api: com.tembus.customer.data.api.TEMBUSApiService,
) : RideStageRepository {

    override suspend fun trackingDetail(orderId: String): Result<OrderTrackingDetail> = runCatching {
        val response = api.getOrderTrackingDetail(orderId)
        val body = response.body() ?: error("empty tracking payload")
        body.data ?: error("missing tracking payload")
    }

    override suspend fun cancelRide(
        orderId: String,
        reason: String,
        idempotencyKey: String,
    ): Result<String> = runCatching {
        val response = api.cancelCustomerOrder(
            id = orderId,
            idempotencyKey = idempotencyKey,
            request = mapOf("reason" to reason),
        )
        val body = response.body() ?: error("empty cancel payload")
        if (response.isSuccessful && body.success) {
            body.message ?: "Perjalanan dibatalkan"
        } else {
            error(body.message ?: "Gagal membatalkan perjalanan")
        }
    }

    override suspend fun rideReceipt(orderId: String): Result<RideReceipt> = runCatching {
        val response = api.getRideReceipt(orderId)
        val body = response.body() ?: error("empty receipt payload")
        require(response.isSuccessful) { "ride receipt unavailable" }
        body.data ?: error("missing receipt payload")
    }

    override suspend fun consentToAudioRecording(
        orderId: String,
        policyVersion: String,
    ): Result<Unit> = runCatching {
        val response = api.submitRideAudioConsent(
            orderId = orderId,
            request = RideAudioConsentRequest(
                party = "CUSTOMER",
                policyVersion = policyVersion,
            ),
        )
        val body = response.body() ?: error("empty consent payload")
        if (!response.isSuccessful || !body.success) {
            error(body.message ?: body.code ?: "audio consent rejected")
        }
    }

    override suspend fun audioRecordingStatus(orderId: String): Result<RideAudioStatusView> = runCatching {
        val response = api.getRideAudioStatus(orderId)
        val body = response.body() ?: error("empty audio status payload")
        require(response.isSuccessful && body.success) { "audio status unavailable" }
        body.data ?: error("missing audio status payload")
    }
}
