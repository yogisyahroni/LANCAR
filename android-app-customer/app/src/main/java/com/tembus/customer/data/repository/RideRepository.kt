package com.tembus.customer.data.repository

import com.tembus.customer.data.model.CreateRideOrderRequest
import com.tembus.customer.data.model.MapsProviderConfig
import com.tembus.customer.data.model.RideOrderCreated
import com.tembus.customer.data.model.RideQuote
import com.tembus.customer.data.model.RideQuoteRequest
import com.tembus.customer.data.model.RideServiceClassItem
import com.tembus.customer.data.model.RideReceipt

/**
 * RH-023: contract repository alur booking ride. Interface supaya ViewModel
 * bisa dites dengan fake tanpa Retrofit.
 */
interface RideRepository {
    suspend fun listServiceClasses(pickupLat: Double?, pickupLng: Double?): Result<List<RideServiceClassItem>>
    suspend fun requestQuote(request: RideQuoteRequest): Result<RideQuote>
    suspend fun createRideOrder(idempotencyKey: String, request: CreateRideOrderRequest): Result<RideOrderCreated>

    /**
     * RH-023 C1/C2: alamat diketik pengguna harus menjadi koordinat nyata
     * sebelum quote diminta. Klien tidak pernah mengarang koordinat 0,0 —
     * tanpa hasil geocode tombol "Cari layanan" tetap mati.
     */
    suspend fun geocode(query: String): Result<List<com.tembus.customer.data.model.MapsGeocodeResult>>

    /**
     * Konfigurasi penyedia peta untuk layar ride. Default gagal supaya fake
     * repository di test tidak wajib mengimplementasikannya.
     */
    suspend fun mapsProviderConfig(): Result<MapsProviderConfig> =
        Result.failure(IllegalStateException("maps config not available"))

    /**
     * L6: struk ride yang sudah final.
     *
     * Angkanya datang dari server yang juga menulis jurnalnya, sehingga struk dan
     * pembukuan tidak dapat berbeda pendapat. Klien tidak menghitung ulang.
     */
    suspend fun rideReceipt(orderId: String): Result<RideReceipt>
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
            require(response.isSuccessful) { "quote unavailable" }
            response.body() ?: error("missing quote payload")
        }

    override suspend fun geocode(query: String): Result<List<com.tembus.customer.data.model.MapsGeocodeResult>> =
        runCatching {
            val response = api.geocodeAddress(query.trim(), "customer_mobile")
            val body = response.body() ?: error("empty response")
            require(response.isSuccessful) { "geocode unavailable" }
            body.results.filter { it.latitude != 0.0 || it.longitude != 0.0 }
        }

    override suspend fun mapsProviderConfig(): Result<MapsProviderConfig> = runCatching {
        val response = api.getMapsProviderConfig("customer_mobile")
        val body = response.body()
        require(response.isSuccessful && body != null) { "maps config unavailable" }
        body
    }

    override suspend fun createRideOrder(idempotencyKey: String, request: CreateRideOrderRequest): Result<RideOrderCreated> =
        runCatching {
            val response = api.createRideOrder(idempotencyKey, request)
            val body = response.body() ?: error("empty response")
            require(response.isSuccessful) { "order creation failed" }
            val created = body.toCreated()
            require(created.orderId.isNotBlank()) { "missing order payload" }
            created
        }

    override suspend fun rideReceipt(orderId: String): Result<RideReceipt> =
        runCatching {
            val response = api.getRideReceipt(orderId)
            val body = response.body() ?: error("empty response")
            require(response.isSuccessful) { "ride receipt unavailable" }
            body.data ?: error("missing receipt payload")
        }
}
