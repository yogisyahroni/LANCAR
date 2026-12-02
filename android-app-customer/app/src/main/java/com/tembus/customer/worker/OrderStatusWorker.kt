package com.tembus.customer.worker

import android.content.Context
import android.util.Log
import androidx.hilt.work.HiltWorker
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.tembus.customer.data.repository.OrderRepository
import com.tembus.customer.data.repository.TrackingRepository
import com.tembus.customer.notification.OngoingOrderNotification
import com.tembus.customer.ui.screens.main.ActiveOrderRecoveryPolicy
import com.tembus.customer.widget.OrderStatusPresentation
import com.tembus.customer.widget.OrderStatusSnapshot
import com.tembus.customer.widget.OrderStatusStore
import com.tembus.customer.widget.OrderStatusWidget
import dagger.assisted.Assisted
import dagger.assisted.AssistedInject
import java.util.concurrent.TimeUnit

/**
 * Refreshes the active order into the home-screen widget and the ongoing
 * notification. Battery and quota are respected by WorkManager constraints:
 * network required, battery-not-low, and the OS 15-minute periodic floor.
 */
@HiltWorker
class OrderStatusWorker @AssistedInject constructor(
    @Assisted appContext: Context,
    @Assisted workerParams: WorkerParameters,
    private val orderRepository: OrderRepository,
    private val trackingRepository: TrackingRepository,
) : CoroutineWorker(appContext, workerParams) {

    override suspend fun doWork(): Result {
        val history = orderRepository.refreshOrderHistoryFromServer()
        if (history.isFailure) {
            // Keep the last stored snapshot so the widget does not flicker empty
            // while offline; periodic work retries on the next window.
            Log.w(TAG, "Order history refresh failed: ${history.exceptionOrNull()?.message}")
            return Result.retry()
        }

        val active = ActiveOrderRecoveryPolicy
            .recoverableOrders(history.getOrThrow())
            .firstOrNull()

        val snapshot: OrderStatusSnapshot = if (active == null) {
            OrderStatusSnapshot.empty()
        } else {
            val tracking = trackingRepository.getTrackingData(active.orderId).getOrNull()
            OrderStatusPresentation.build(
                order = active,
                trackingEtaMinutes = tracking?.etaMinutes,
                trackingStatus = tracking?.status,
            )
        }

        OrderStatusStore.write(applicationContext, snapshot)
        OrderStatusWidget.refresh(applicationContext)
        if (snapshot.hasActiveOrder) {
            OngoingOrderNotification.show(applicationContext, snapshot)
        } else {
            OngoingOrderNotification.cancel(applicationContext)
        }
        Log.i(TAG, "Order status refreshed. active=${snapshot.hasActiveOrder}")
        return Result.success()
    }

    companion object {
        private const val TAG = "OrderStatusWorker"
        private const val UNIQUE_PERIODIC = "order-status-widget-periodic"
        private const val UNIQUE_NOW = "order-status-widget-now"

        private fun constraints() = Constraints.Builder()
            .setRequiredNetworkType(NetworkType.CONNECTED)
            .setRequiresBatteryNotLow(true)
            .build()

        /** Idempotent; safe to call on every app launch. */
        fun schedule(context: Context) {
            val request = PeriodicWorkRequestBuilder<OrderStatusWorker>(15, TimeUnit.MINUTES)
                .setConstraints(constraints())
                .build()
            WorkManager.getInstance(context.applicationContext).enqueueUniquePeriodicWork(
                UNIQUE_PERIODIC,
                ExistingPeriodicWorkPolicy.UPDATE,
                request,
            )
        }

        /** Immediate refresh after login, payment, or a status-changing action. */
        fun refreshNow(context: Context) {
            val request = OneTimeWorkRequestBuilder<OrderStatusWorker>()
                .setConstraints(constraints())
                .build()
            WorkManager.getInstance(context.applicationContext).enqueueUniqueWork(
                UNIQUE_NOW,
                ExistingWorkPolicy.REPLACE,
                request,
            )
        }
    }
}
