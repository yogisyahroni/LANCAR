package com.tembus.customer.ui.screens.ride

import com.tembus.customer.data.model.CarrierTrackingEvent
import com.tembus.customer.data.model.OrderTrackingDetail
import com.tembus.customer.data.model.TrackingOrder
import com.tembus.customer.data.repository.RideStageRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

/**
 * RH-024 acceptance criteria: kebijakan tracking ride, event tidak berurutan,
 * PIN hanya tampil saat driver_arrived, dan tarif final dari settlement.
 * Polling berjalan terus, jadi pakai runCurrent dan jangan advanceUntilIdle
 * yang tidak pernah mencapai idle.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class RideStageViewModelTest {

    private val dispatcher = StandardTestDispatcher()

    /** UX-RIDE-1: fake funnel untuk memverifikasi event lifecycle terekam. */
    private class FakeRideFunnelSink : RideFunnelSink {
        val events = mutableListOf<Pair<String, Map<String, String>>>()
        override fun record(eventName: String, values: Map<String, String>) {
            events += eventName to values
        }
    }

    private val funnel = FakeRideFunnelSink()

    private class FakeRideStageRepository : RideStageRepository {
        var detail: OrderTrackingDetail = OrderTrackingDetail(
            order = TrackingOrder(id = "o1", status = "pending"),
        )
        var fail = false

        override suspend fun trackingDetail(orderId: String): Result<OrderTrackingDetail> =
            if (fail) Result.failure(IllegalStateException("offline"))
            else Result.success(detail)

        // RH-025 C12: fake pembatalan untuk menguji key idempoten per percobaan.
        data class CancelCall(val orderId: String, val reason: String, val key: String)
        val cancelCalls = mutableListOf<CancelCall>()
        var cancelResult: Result<String> = Result.success("Perjalanan dibatalkan")

        override suspend fun cancelRide(
            orderId: String,
            reason: String,
            idempotencyKey: String,
        ): Result<String> {
            cancelCalls += CancelCall(orderId, reason, idempotencyKey)
            return cancelResult
        }

        // L6: struk hanya diminta saat perjalanan COMPLETE. Default "belum
        // terbit" menjaga test lama tidak berubah perilakunya.
        var receiptResult: Result<com.tembus.customer.data.model.RideReceipt> =
            Result.failure(IllegalStateException("receipt not stubbed"))

        override suspend fun rideReceipt(orderId: String): Result<com.tembus.customer.data.model.RideReceipt> =
            receiptResult

        // F8: status rekaman audio. Default gagal supaya test lama tidak
        // menampilkan kartu audio tanpa diminta.
        var audioResult: Result<com.tembus.customer.data.model.RideAudioStatusView> =
            Result.failure(IllegalStateException("audio not stubbed"))
        val consentPolicyVersions = mutableListOf<String>()
        var consentResult: Result<Unit> = Result.success(Unit)

        override suspend fun audioRecordingStatus(
            orderId: String,
        ): Result<com.tembus.customer.data.model.RideAudioStatusView> = audioResult

        override suspend fun consentToAudioRecording(
            orderId: String,
            policyVersion: String,
        ): Result<Unit> {
            consentPolicyVersions += policyVersion
            return consentResult
        }
    }

    @Before
    fun setUp() {
        funnel.events.clear()
        Dispatchers.setMain(dispatcher)
    }

    @After
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private fun detail(
        status: String,
        pin: String? = null,
        total: Long? = null,
        driverName: String? = null,
        plate: String? = null,
    ) = OrderTrackingDetail(
        order = TrackingOrder(
            id = "o1",
            status = status,
            courierName = driverName,
            courierPlate = plate,
            boardingPin = pin,
            totalPriceIdr = total,
        ),
    )

    @Test
    fun statusTransitionsFollowTheRideFlow() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.SEARCHING, vm.uiState.value.stage)

        repo.detail = detail("accepted", driverName = "Budi", plate = "B-1234CDE")
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, vm.uiState.value.stage)
        assertEquals("Budi", vm.uiState.value.driverName)
        // Event funnel driver found diumumkan sekali.
        assertTrue(vm.consumeDriverFoundEvent())
        assertFalse(vm.consumeDriverFoundEvent())

        repo.detail = detail("driver_arrived", pin = "4821")
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.ARRIVED, vm.uiState.value.stage)
        assertEquals("4821", vm.uiState.value.boardingPin)

        repo.detail = detail("on_trip")
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.ON_TRIP, vm.uiState.value.stage)
        // PIN hilang begitu boarding selesai.
        assertNull(vm.uiState.value.boardingPin)

        repo.detail = detail("completed", total = 18_000L)
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.COMPLETE, vm.uiState.value.stage)
        assertEquals(18_000L, vm.uiState.value.finalTotalIdr)
        vm.stop()
    }

    @Test
    fun staleRealtimeEventsDoNotMoveTheStageBackwards() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        vm.onRealtimeStatus("o1", "accepted", eventVersion = 5)
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, vm.uiState.value.stage)
        // Event lama (versi 4) tidak boleh mengembalikan UI ke searching.
        vm.onRealtimeStatus("o1", "pending", eventVersion = 4)
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, vm.uiState.value.stage)
        // Event untuk order lain diabaikan.
        vm.onRealtimeStatus("other", "completed", eventVersion = 9)
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, vm.uiState.value.stage)
        // Event tanpa versi tidak dipercaya.
        vm.onRealtimeStatus("o1", "completed", eventVersion = null)
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, vm.uiState.value.stage)
        vm.stop()
    }

    @Test
    fun pollFailureKeepsTheLastStageAndSurfacesTheError() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.SEARCHING, vm.uiState.value.stage)

        repo.fail = true
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        // Stage terakhir tetap; error tersaji untuk banner offline (C15).
        assertEquals(RideFlowResolver.RideStage.SEARCHING, vm.uiState.value.stage)
        assertEquals("offline", vm.uiState.value.errorMessage)
        vm.stop()
    }

    @Test
    fun unknownServerStatusDoesNotCrashOrMoveTheStage() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()
        repo.detail = detail("brand_new_status")
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.SEARCHING, vm.uiState.value.stage)
        vm.stop()
    }

    @Test
    fun cancelKeepsOneIdempotencyKeyWhileTheAttemptIsRetried() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        // Percobaan pertama gagal karena jaringan → key harus dipertahankan.
        repo.cancelResult = Result.failure(IllegalStateException("timeout"))
        vm.cancelRide("o1", "change_of_mind")
        dispatcher.scheduler.runCurrent()
        assertEquals(1, repo.cancelCalls.size)
        assertFalse(vm.cancelState.value.cancelled)
        assertEquals("timeout", vm.cancelState.value.errorMessage)

        // Retry memakai key yang SAMA (tap ganda tidak membuat dua pembatalan).
        repo.cancelResult = Result.success("Perjalanan dibatalkan")
        vm.cancelRide("o1", "change_of_mind")
        dispatcher.scheduler.runCurrent()
        assertEquals(2, repo.cancelCalls.size)
        assertEquals(repo.cancelCalls[0].key, repo.cancelCalls[1].key)
        assertTrue(vm.cancelState.value.cancelled)
        vm.stop()
    }

    @Test
    fun duplicateCancelTapWhileSubmittingOnlySendsOnce() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()
        repo.cancelResult = Result.success("Perjalanan dibatalkan")

        vm.cancelRide("o1", "driver_too_far")
        vm.cancelRide("o1", "driver_too_far")
        dispatcher.scheduler.runCurrent()

        assertEquals(1, repo.cancelCalls.size)
        assertEquals("driver_too_far", repo.cancelCalls.single().reason)
        assertEquals("o1", repo.cancelCalls.single().orderId)
        assertTrue(vm.cancelState.value.cancelled)
        vm.stop()
    }

    // ── UX-RIDE-1: event funnel lifecycle terekam sekali per kejadian ──

    @Test
    fun driverFoundIsRecordedExactlyOnce() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        repo.detail = detail("accepted", driverName = "Budi")
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        repo.detail = detail("accepted", driverName = "Budi") // polling ulang, status sama
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()

        assertEquals(1, funnel.events.count { it.first == RideFunnelTelemetry.DRIVER_FOUND })
        vm.stop()
    }

    @Test
    fun completedTripIsRecordedExactlyOnce() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        repo.detail = detail("completed", total = 18_000L)
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        vm.refresh("o1") // polling ulang pada status terminal
        dispatcher.scheduler.runCurrent()

        assertEquals(1, funnel.events.count { it.first == RideFunnelTelemetry.COMPLETED })
        vm.stop()
    }

    @Test
    fun customerCancellationIsRecordedOnce() = runTest {
        val repo = FakeRideStageRepository()
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()
        repo.cancelResult = Result.success("Perjalanan dibatalkan")

        vm.cancelRide("o1", "change_of_mind")
        dispatcher.scheduler.runCurrent()

        assertEquals(1, funnel.events.count { it.first == RideFunnelTelemetry.CANCELLED })
        vm.stop()
    }

    // ── F8: persetujuan dan status rekaman audio dua pihak ──

    @Test
    fun audioStatusIsLoadedWithTrackingAndFailureIsSilent() = runTest {
        val repo = FakeRideStageRepository()
        repo.detail = detail("accepted", driverName = "Budi")
        repo.audioResult = Result.success(
            com.tembus.customer.data.model.RideAudioStatusView(
                enabled = true,
                dualConsentRequired = true,
                retentionDays = 5,
                customerConsented = false,
                courierConsented = true,
            ),
        )
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        val audio = vm.uiState.value.audio
        assertTrue(audio!!.enabled)
        assertEquals(5, audio.retentionDays)
        assertFalse(audio.customerConsented)
        // Kegagalan baca status tidak boleh menimpa stage atau memunculkan error.
        repo.audioResult = Result.failure(IllegalStateException("offline"))
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, vm.uiState.value.stage)
        assertNull(vm.uiState.value.errorMessage)
        vm.stop()
    }

    @Test
    fun consentToRecordingSendsPolicyVersionAndRefreshesStatus() = runTest {
        val repo = FakeRideStageRepository()
        repo.detail = detail("accepted", driverName = "Budi")
        repo.audioResult = Result.success(
            com.tembus.customer.data.model.RideAudioStatusView(
                enabled = true,
                dualConsentRequired = true,
                retentionDays = 5,
                customerConsented = false,
                courierConsented = false,
            ),
        )
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        repo.audioResult = Result.success(
            com.tembus.customer.data.model.RideAudioStatusView(
                enabled = true,
                dualConsentRequired = true,
                retentionDays = 5,
                customerConsented = true,
                courierConsented = false,
            ),
        )
        vm.consentToRecording("o1")
        dispatcher.scheduler.runCurrent()

        assertEquals(listOf("ride-audio-v1"), repo.consentPolicyVersions)
        assertTrue(vm.uiState.value.audio!!.customerConsented)
        assertFalse(vm.uiState.value.audioConsentSubmitting)
        assertNull(vm.uiState.value.audioConsentError)
        vm.stop()
    }

    @Test
    fun consentFailureShowsErrorAndStopsSubmitting() = runTest {
        val repo = FakeRideStageRepository()
        repo.detail = detail("accepted", driverName = "Budi")
        repo.consentResult = Result.failure(IllegalStateException("consent_failed"))
        val vm = RideStageViewModel(repo, funnel)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()

        vm.consentToRecording("o1")
        dispatcher.scheduler.runCurrent()

        assertFalse(vm.uiState.value.audioConsentSubmitting)
        assertEquals("consent_failed", vm.uiState.value.audioConsentError)
        vm.stop()
    }
}
