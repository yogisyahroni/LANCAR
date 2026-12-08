package com.tembus.customer.data.repository

import com.tembus.customer.data.model.OrderTrackingDetail

/**
 * RH-024: kontrak data stage ride untuk layar searching/driver-found/
 * complete. Interface supaya ViewModel bisa dites tanpa Retrofit.
 */
interface RideStageRepository {
    suspend fun trackingDetail(orderId: String): Result<OrderTrackingDetail>
}

class RetrofitRideStageRepository(
    private val api: com.tembus.customer.data.api.TEMBUSApiService,
) : RideStageRepository {

    override suspend fun trackingDetail(orderId: String): Result<OrderTrackingDetail> = runCatching {
        val response = api.getOrderTrackingDetail(orderId)
        val body = response.body() ?: error("empty response")
        body.data ?: error("missing tracking payload")
    }
}
