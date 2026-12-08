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

    private class FakeRideStageRepository : RideStageRepository {
        var detail: OrderTrackingDetail = OrderTrackingDetail(
            order = TrackingOrder(id = "o1", status = "pending"),
        )
        var fail = false

        override suspend fun trackingDetail(orderId: String): Result<OrderTrackingDetail> =
            if (fail) Result.failure(IllegalStateException("offline"))
            else Result.success(detail)
    }

    @Before
    fun setUp() {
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
        val vm = RideStageViewModel(repo)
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
        val vm = RideStageViewModel(repo)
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
        val vm = RideStageViewModel(repo)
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
        val vm = RideStageViewModel(repo)
        vm.start("o1")
        dispatcher.scheduler.runCurrent()
        repo.detail = detail("brand_new_status")
        vm.refresh("o1")
        dispatcher.scheduler.runCurrent()
        assertEquals(RideFlowResolver.RideStage.SEARCHING, vm.uiState.value.stage)
        vm.stop()
    }
}
