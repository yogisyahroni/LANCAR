package com.tembus.customer.ui.screens.ride

import com.tembus.customer.data.model.CreateRideOrderRequest
import com.tembus.customer.data.model.RideOrderCreated
import com.tembus.customer.data.model.RideQuote
import com.tembus.customer.data.model.RideQuoteRequest
import com.tembus.customer.data.model.RideServiceClassItem
import com.tembus.customer.data.repository.RideRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/**
 * RH-023 acceptance criteria: ViewModel-level test — quote kedaluwarsa,
 * idempotency key stabil saat retry, dan state error.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class RideBookingViewModelTest {

    private val dispatcher = StandardTestDispatcher()

    private class FakeRideRepository : RideRepository {
        var classesResult: Result<List<RideServiceClassItem>> =
            Result.success(listOf(RideServiceClassItem("RH_MOTOR_HEMAT", "MOTOR", 0, true)))
        var quoteResult: Result<RideQuote> = Result.success(
            RideQuote(
                estimateId = "est-1",
                expiresAt = java.time.Instant.ofEpochMilli(Long.MAX_VALUE / 2).toString(),
                totalPriceIdr = 18_000L,
            ),
        )
        var createResult: Result<RideOrderCreated> = Result.success(
            RideOrderCreated(orderId = "order-1", status = "pending"),
        )
        val createKeys = mutableListOf<String>()
        // F6: request yang benar-benar dikirim, supaya field penumpang dapat
        // dibuktikan terkirim (atau tidak) alih-alih diasumsikan.
        val createRequests = mutableListOf<CreateRideOrderRequest>()
        var createCalls = 0

        override suspend fun listServiceClasses(pickupLat: Double?, pickupLng: Double?): Result<List<RideServiceClassItem>> =
            classesResult

        override suspend fun requestQuote(request: RideQuoteRequest): Result<RideQuote> = quoteResult

        override suspend fun createRideOrder(idempotencyKey: String, request: CreateRideOrderRequest): Result<RideOrderCreated> {
            createCalls += 1
            createKeys += idempotencyKey
            createRequests += request
            return createResult
        }

        // RH-023 C1/C2: alur booking sekarang mengubah alamat menjadi
        // koordinat lewat gateway geocoder sebelum quote diminta.
        override suspend fun geocode(query: String): Result<List<com.tembus.customer.data.model.MapsGeocodeResult>> =
            Result.success(
                listOf(
                    com.tembus.customer.data.model.MapsGeocodeResult(
                        label = query,
                        latitude = -6.2615,
                        longitude = 106.8106,
                    ),
                ),
            )

        // L6: struk ride. Default: belum tersedia, karena test booking tidak
        // menyentuh struk; test yang membutuhkannya mengisi sendiri.
        override suspend fun rideReceipt(orderId: String): Result<com.tembus.customer.data.model.RideReceipt> =
            Result.failure(IllegalStateException("ride receipt not stubbed in this test"))
    }

    @Before
    fun setUp() {
        Dispatchers.setMain(dispatcher)
    }

    @After
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private fun viewModel(repo: FakeRideRepository, keys: MutableList<String>): RideBookingViewModel {
        val vm = RideBookingViewModel(repo, funnel = object : RideFunnelSink {
            override fun record(eventName: String, values: Map<String, String>) {
                keys += eventName
            }
        })
        vm.keyFactory = { "key-${keys.size}-generated" }
        return vm
    }

    @Test
    fun noAvailableClassesSurfacesTheEmptyState() = runTest {
        val repo = FakeRideRepository().apply {
            classesResult = Result.success(emptyList())
        }
        val vm = viewModel(repo, mutableListOf())
        vm.setLocations(
            RideBookingViewModel.RideLocation(-6.2, 106.8, "Pickup"),
            RideBookingViewModel.RideLocation(-6.3, 106.9, "Dropoff"),
        )
        dispatcher.scheduler.advanceUntilIdle()
        assertEquals(RideBookingPolicy.BookingState.NO_CLASSES, vm.uiState.value.state)
        assertEquals("no_service_for_route", vm.uiState.value.errorMessage)
    }

    @Test
    fun swapLocationsKeepsBothCoordinatesAndSwapsTheirOrder() = runTest {
        val vm = viewModel(FakeRideRepository(), mutableListOf())
        vm.onPickupQueryChange("Jalan A")
        vm.onDropoffQueryChange("Jalan B")
        vm.setLocations(
            RideBookingViewModel.RideLocation(-6.2, 106.8, "Pickup"),
            RideBookingViewModel.RideLocation(-6.3, 106.9, "Dropoff"),
        )
        vm.swapLocations()
        val state = vm.uiState.value
        assertEquals("Jalan B", state.pickupQuery)
        assertEquals("Jalan A", state.dropoffQuery)
        assertEquals("Dropoff", state.pickup?.address)
        assertEquals("Pickup", state.dropoff?.address)
    }

    @Test
    fun confirmGoesThroughAndNavigatesWithTheCreatedOrder() = runTest {
        val repo = FakeRideRepository()
        val funnelEvents = mutableListOf<String>()
        val vm = viewModel(repo, funnelEvents)
        vm.setLocations(
            RideBookingViewModel.RideLocation(-6.2, 106.8, "Pickup"),
            RideBookingViewModel.RideLocation(-6.3, 106.9, "Dropoff"),
        )
        dispatcher.scheduler.advanceUntilIdle()
        vm.selectClass(RideServiceClassItem("RH_MOTOR_HEMAT", "MOTOR", 0, true))
        dispatcher.scheduler.advanceUntilIdle()
        assertEquals(RideBookingPolicy.BookingState.CONFIRM, vm.uiState.value.state)

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()
        assertEquals(1, repo.createCalls)
        assertEquals("order-1", vm.uiState.value.createdOrderId)
        // Event funnel konfirmasi terkirim sekali.
        assertTrue(funnelEvents.contains(RideFunnelTelemetry.CONFIRMED))

        // Id dikonsumsi sekali agar layar konfirmasi yang dibuka lagi tidak
        // langsung melempar ke order lama.
        assertEquals("order-1", vm.consumeCreatedOrderId())
        assertNull(vm.uiState.value.createdOrderId)
        assertNull(vm.consumeCreatedOrderId())
    }

    @Test
    fun retryAfterAmbiguousFailureKeepsTheSameIdempotencyKey() = runTest {
        val repo = FakeRideRepository().apply {
            createResult = Result.failure(IllegalStateException("network dropped"))
        }
        val events = mutableListOf<String>()
        val vm = viewModel(repo, events)
        vm.setLocations(
            RideBookingViewModel.RideLocation(-6.2, 106.8, "Pickup"),
            RideBookingViewModel.RideLocation(-6.3, 106.9, "Dropoff"),
        )
        dispatcher.scheduler.advanceUntilIdle()
        vm.selectClass(RideServiceClassItem("RH_MOTOR_HEMAT", "MOTOR", 0, true))
        dispatcher.scheduler.advanceUntilIdle()

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()
        assertEquals(1, repo.createCalls)
        assertEquals(RideBookingPolicy.BookingState.CONFIRM, vm.uiState.value.state)

        // Retry — key yang SAMA dipakai (idempoten di server).
        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()
        assertEquals(2, repo.createCalls)
        assertEquals(repo.createKeys[0], repo.createKeys[1])
        // Error state terlihat di UI state.
        assertEquals("network dropped", vm.uiState.value.errorMessage)
    }

    @Test
    fun confirmBlockedWhenQuoteIsExpired() = runTest {
        val repo = FakeRideRepository().apply {
            quoteResult = Result.success(
                RideQuote(
                    estimateId = "est-1",
                    expiresAt = java.time.Instant.ofEpochMilli(1_000L).toString(),
                ),
            )
        }
        val vm = viewModel(repo, mutableListOf())
        vm.nowMillis = { 2_000L }
        vm.setLocations(
            RideBookingViewModel.RideLocation(-6.2, 106.8, "Pickup"),
            RideBookingViewModel.RideLocation(-6.3, 106.9, "Dropoff"),
        )
        dispatcher.scheduler.advanceUntilIdle()
        vm.selectClass(RideServiceClassItem("RH_MOTOR_HEMAT", "MOTOR", 0, true))
        dispatcher.scheduler.advanceUntilIdle()

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()
        // Tidak ada order dibuat: quote kedaluwarsa memblokir di gerbang.
        assertEquals(0, repo.createCalls)
        assertEquals("quote_expired", vm.uiState.value.disabledReason)
    }

    // ── F6: memesan untuk orang lain ─────────────────────────────────────────

    /** Menyetir ViewModel sampai siap menekan "pesan". */
    private fun readyToConfirm(repo: FakeRideRepository): RideBookingViewModel {
        val vm = viewModel(repo, mutableListOf())
        vm.setLocations(
            RideBookingViewModel.RideLocation(-6.2, 106.8, "Pickup"),
            RideBookingViewModel.RideLocation(-6.3, 106.9, "Dropoff"),
        )
        dispatcher.scheduler.advanceUntilIdle()
        vm.selectClass(RideServiceClassItem("RH_MOTOR_HEMAT", "MOTOR", 0, true))
        dispatcher.scheduler.advanceUntilIdle()
        return vm
    }

    @Test
    fun bookingForSelfSendsNoPassengerFields() = runTest {
        // Jalur lama tidak boleh berubah: tanpa memilih penumpang lain, request
        // harus identik dengan sebelum fitur ini ada.
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()

        assertEquals(1, repo.createCalls)
        val sent = repo.createRequests.single()
        assertNull(sent.passengerRelationship)
        assertNull(sent.passengerName)
        assertNull(sent.passengerPhone)
        assertEquals(false, sent.passengerConsent)
    }

    @Test
    fun bookingForAnotherPersonSendsTheirDetails() = runTest {
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.onPassengerRelationshipChange("family")
        vm.onPassengerNameChange("Siti Rahma")
        vm.onPassengerPhoneChange("081234567890")
        vm.onPassengerConsentChange(true)

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()

        assertEquals(1, repo.createCalls)
        val sent = repo.createRequests.single()
        assertEquals("family", sent.passengerRelationship)
        assertEquals("Siti Rahma", sent.passengerName)
        assertEquals("081234567890", sent.passengerPhone)
        assertEquals(true, sent.passengerConsent)
    }

    @Test
    fun bookingForAnotherPersonWithoutConsentIsBlockedLocally() = runTest {
        // Penumpang tidak membuka aplikasi, jadi tanpa pernyataan pemesan server
        // akan menolak. Klien menolak lebih awal agar pengguna tidak menunggu.
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.onPassengerRelationshipChange("friend")
        vm.onPassengerNameChange("Budi")
        vm.onPassengerPhoneChange("081200000000")
        // consent sengaja tidak dicentang

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()

        assertEquals(0, repo.createCalls)
        assertNotNull(vm.uiState.value.errorMessage)
    }

    @Test
    fun switchingBackToSelfClearsOtherPassengerData() = runTest {
        // Data orang lain tidak boleh tertinggal lalu ikut terkirim pada order
        // berikutnya atas nama pemesan sendiri.
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.onPassengerRelationshipChange("family")
        vm.onPassengerNameChange("Siti Rahma")
        vm.onPassengerPhoneChange("081234567890")
        vm.onPassengerConsentChange(true)
        vm.onPassengerRelationshipChange("self")

        assertEquals("", vm.uiState.value.passengerName)
        assertEquals("", vm.uiState.value.passengerPhone)
        assertEquals(false, vm.uiState.value.passengerConsent)

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()
        val sent = repo.createRequests.single()
        assertNull(sent.passengerName)
        assertNull(sent.passengerPhone)
    }

    // ── L14: kebutuhan khusus penumpang ───────────────────────────────────────

    @Test
    fun bookingWithoutAccessibilityNeedSendsNull() = runTest {
        // Jalur lama tidak boleh berubah: tanpa memilih kebutuhan, request harus
        // identik dengan sebelum fitur ini ada. Null, bukan list kosong — server
        // membedakan "tidak butuh apa-apa" dari "data tidak dikirim" lewat ada
        // tidaknya nilai, dan daftar kosong akan menjadi nilai yang dikirim.
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()

        assertEquals(1, repo.createCalls)
        assertNull(repo.createRequests.single().rideAccessibilityNeeds)
    }

    @Test
    fun selectedAccessibilityNeedsAreSentSorted() = runTest {
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        // Sengaja dipilih dalam urutan tidak alfabetis.
        vm.toggleAccessibilityNeed("wheelchair_ramp")
        vm.toggleAccessibilityNeed("child_seat")

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()

        val sent = repo.createRequests.single().rideAccessibilityNeeds
        assertNotNull(sent)
        // Terurut dan lengkap: bentuk yang bisa dibandingkan tanpa memedulikan
        // urutan penekanan tombol.
        assertEquals(listOf("child_seat", "wheelchair_ramp"), sent)
    }

    @Test
    fun togglingTheSameNeedTwiceRemovesIt() = runTest {
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.toggleAccessibilityNeed("child_seat")
        assertEquals(setOf("child_seat"), vm.uiState.value.accessibilityNeeds)
        vm.toggleAccessibilityNeed("child_seat")
        assertEquals(emptySet<String>(), vm.uiState.value.accessibilityNeeds)

        vm.confirmBooking()
        dispatcher.scheduler.advanceUntilIdle()
        // Kembali ke null: kebutuhan yang dilepas tidak boleh ikut terkirim.
        assertNull(repo.createRequests.single().rideAccessibilityNeeds)
    }

    @Test
    fun accessingNeedsIsCaseAndWhitespaceInsensitive() = runTest {
        // Nilai dari UI bisa datang dengan spasi atau huruf besar; katalog server
        // memakai huruf kecil, jadi normalisasi harus terjadi di klien agar
        // pilihan yang sama tidak terkirim dua kali.
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)

        vm.toggleAccessibilityNeed("  Child_Seat ")
        vm.toggleAccessibilityNeed("CHILD_SEAT")

        assertEquals(emptySet<String>(), vm.uiState.value.accessibilityNeeds)
    }

    @Test
    fun togglingAccessibilityNeedDoesNotDiscardTheQuote() = runTest {
        // Harga tidak bergantung pada kebutuhan khusus. Meminta tarif ulang akan
        // memaksa penumpang menunggu perhitungan yang hasilnya sama, dan membuang
        // quote yang sah membuatnya bisa kedaluwarsa sebelum sempat memesan.
        val repo = FakeRideRepository()
        val vm = readyToConfirm(repo)
        val quoteBefore = vm.uiState.value.quote
        assertNotNull(quoteBefore)

        vm.toggleAccessibilityNeed("wheelchair_ramp")
        dispatcher.scheduler.advanceUntilIdle()

        assertEquals(quoteBefore, vm.uiState.value.quote)
        assertEquals(RideBookingPolicy.BookingState.CONFIRM, vm.uiState.value.state)
    }
}
