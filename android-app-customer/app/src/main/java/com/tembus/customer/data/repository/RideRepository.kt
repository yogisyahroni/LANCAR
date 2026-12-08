package com.tembus.customer.data.repository

import com.tembus.customer.data.model.CreateRideOrderRequest
import com.tembus.customer.data.model.RideOrderCreated
import com.tembus.customer.data.model.RideQuote
import com.tembus.customer.data.model.RideQuoteRequest
import com.tembus.customer.data.model.RideServiceClassItem

/**
 * RH-023: contract repository alur booking ride. Interface supaya ViewModel
 * bisa dites dengan fake tanpa Retrofit.
 */
interface RideRepository {
    suspend fun listServiceClasses(pickupLat: Double?, pickupLng: Double?): Result<List<RideServiceClassItem>>
    suspend fun requestQuote(request: RideQuoteRequest): Result<RideQuote>
    suspend fun createRideOrder(idempotencyKey: String, request: CreateRideOrderRequest): Result<RideOrderCreated>
}

class RetrofitRideRepository(
    private val api: com.tembus.customer.data.api.TEMBUSApiService,
) : RideRepository {

    override suspend fun listServiceClasses(pickupLat: Double?, pickupLng: Double?): Result<List<RideServiceClassItem>> =
        runCatching {
            val response = api.getRideServiceClasses(pickupLat, pickupLng)
            val body = response.body() ?: error("empty response")
            require(body.success) { body.message ?: "ride service classes unavailable" }
            body.data?.classes.orEmpty()
        }

    override suspend fun requestQuote(request: RideQuoteRequest): Result<RideQuote> =
        runCatching {
            val response = api.estimateRide(request)
            val body = response.body() ?: error("empty response")
            require(body.success) { body.message ?: "quote unavailable" }
            body.data ?: error("missing quote payload")
        }

    override suspend fun createRideOrder(idempotencyKey: String, request: CreateRideOrderRequest): Result<RideOrderCreated> =
        runCatching {
            val response = api.createRideOrder(idempotencyKey, request)
            val body = response.body() ?: error("empty response")
            require(body.success) { body.message ?: "order creation failed" }
            body.data ?: error("missing order payload")
        }
}
