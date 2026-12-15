package com.tembus.customer.ui.screens.ride

import com.tembus.customer.data.model.CreateRideOrderRequest
import com.tembus.customer.data.model.MapsGeocodeResult
import com.tembus.customer.data.model.RideOrderCreated
import com.tembus.customer.data.model.RideQuote
import com.tembus.customer.data.model.RideQuoteRequest
import com.tembus.customer.data.model.RideServiceClassItem
import com.tembus.customer.data.repository.RideRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Before
import org.junit.Test

/**
 * RH-023 C1/C2: alamat yang diketik harus menjadi koordinat nyata sebelum
 * quote diminta. Klien tidak pernah mengarang koordinat 0,0.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class RideLocationGeocodeTest {

    private val dispatcher = StandardTestDispatcher()

    private class FakeRideRepository(
        private val geocodeResult: Result<List<MapsGeocodeResult>>,
    ) : RideRepository {
        var quoteRequests = mutableListOf<RideQuoteRequest>()
        var classLookups = mutableListOf<Pair<Double?, Double?>>()

        override suspend fun listServiceClasses(
            pickupLat: Double?,
            pickupLng: Double?,
        ): Result<List<RideServiceClassItem>> {
            classLookups.add(pickupLat to pickupLng)
            return Result.success(
                listOf(
                    RideServiceClassItem(
                        serviceClass = "RH_MOTOR_HEMAT",
                        vehicleType = "MOTOR",
                        positionPct = 0,
                        availableForZone = true,
                        unavailableReason = null,
                    ),
                ),
            )
        }

        override suspend fun requestQuote(request: RideQuoteRequest): Result<RideQuote> {
            quoteRequests.add(request)
            return Result.success(RideQuote())
        }

        override suspend fun createRideOrder(
            idempotencyKey: String,
            request: CreateRideOrderRequest,
        ): Result<RideOrderCreated> = Result.failure(IllegalStateException("not used"))

        override suspend fun geocode(query: String): Result<List<MapsGeocodeResult>> = geocodeResult

        // L6: struk tidak dipakai di test geocode; default "belum terbit".
        override suspend fun rideReceipt(
            orderId: String,
        ): Result<com.tembus.customer.data.model.RideReceipt> =
            Result.failure(IllegalStateException("receipt not used in this test"))
    }

    @Before
    fun setUp() {
        Dispatchers.setMain(dispatcher)
    }

    @After
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private fun viewModel(repo: RideRepository) = RideBookingViewModel(
        repo,
        funnel = object : RideFunnelSink {
            override fun record(eventName: String, values: Map<String, String>) = Unit
        },
    )

    @Test
    fun `typed address resolves to server coordinates before any quote`() = runTest(dispatcher) {
        val repo = FakeRideRepository(
            Result.success(
                listOf(
                    MapsGeocodeResult(label = "Senopati, Jakarta Selatan", latitude = -6.2615, longitude = 106.8106),
                ),
            ),
        )
        val vm = viewModel(repo)

        vm.onPickupQueryChange("Senopati")
        vm.resolveLocation(forPickup = true)
        advanceUntilIdle()

        assertEquals(-6.2615, vm.uiState.value.pickup?.lat ?: 0.0, 0.0001)
        assertEquals(106.8106, vm.uiState.value.pickup?.lng ?: 0.0, 0.0001)
        // Hanya satu titik: kelas belum diminta, jadi tidak ada quote palsu.
        assertEquals(0, repo.classLookups.size)

        vm.onDropoffQueryChange("Tambak")
        vm.resolveLocation(forPickup = false)
        advanceUntilIdle()

        assertNotNull(vm.uiState.value.dropoff)
        assertEquals(1, repo.classLookups.size)
        assertEquals(-6.2615, repo.classLookups.single().first ?: 0.0, 0.0001)
    }

    @Test
    fun `failed geocode keeps the location unresolved so the flow fails closed`() = runTest(dispatcher) {
        val repo = FakeRideRepository(Result.success(emptyList()))
        val vm = viewModel(repo)

        vm.onPickupQueryChange("alamat ngawur")
        vm.resolveLocation(forPickup = true)
        advanceUntilIdle()

        assertNull(vm.uiState.value.pickup)
        assertFalse(vm.uiState.value.pickupSearching)
        assertEquals("lokasi_tidak_ditemukan", vm.uiState.value.locationError)
        assertEquals(0, repo.classLookups.size)
    }

    @Test
    fun `editing a resolved address drops the stale coordinates`() = runTest(dispatcher) {
        val repo = FakeRideRepository(
            Result.success(listOf(MapsGeocodeResult(label = "Senopati", latitude = -6.2615, longitude = 106.8106))),
        )
        val vm = viewModel(repo)

        vm.onPickupQueryChange("Senopati")
        vm.resolveLocation(forPickup = true)
        advanceUntilIdle()
        assertNotNull(vm.uiState.value.pickup)

        vm.onPickupQueryChange("Senopati 2")
        assertNull(vm.uiState.value.pickup)
    }
}
