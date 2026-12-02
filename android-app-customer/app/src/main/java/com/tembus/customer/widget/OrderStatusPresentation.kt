package com.tembus.customer.widget

import com.tembus.customer.data.model.Order
import com.tembus.customer.ui.screens.main.ActiveOrderRecoveryPolicy
import com.tembus.customer.ui.screens.main.activeOrderProgress
import com.tembus.customer.ui.screens.main.humanOrderStatus
import kotlin.math.roundToInt

/**
 * Pure mapping from an order snapshot to the text the widget and the ongoing
 * notification are allowed to render. Android-free so the lock-screen privacy
 * rule and the empty state can be unit tested on the JVM.
 *
 * Non-ASCII output is written with Kotlin escapes because the source stays
 * ASCII-safe; "\u00B1" is the plus-minus sign, "\u00B7" the middle dot.
 */
object OrderStatusPresentation {
    const val ACTIVE_TITLE = "Pesanan aktif"
    const val EMPTY_TITLE = "Tidak ada pesanan aktif"
    const val EMPTY_BODY = "Mulai pesanan, progresnya muncul di sini."
    const val ETA_PENDING = "Perkiraan tiba menyusul"
    private const val PLUS_MINUS = "\u00B1"
    private const val SEPARATOR = " \u00B7 "
    private const val TRACKING_URI_FORMAT = "tembus://orders/%s/tracking"

    fun trackingUri(orderId: String): String = TRACKING_URI_FORMAT.format(orderId)

    fun build(
        order: Order?,
        trackingEtaMinutes: Int? = null,
        trackingStatus: String? = null,
    ): OrderStatusSnapshot {
        if (order == null || !isActive(order)) return OrderStatusSnapshot.empty()
        // Tracking is fresher than the history snapshot; both are server-sourced.
        val status = trackingStatus?.trim()?.takeIf { it.isNotEmpty() }?.lowercase()
            ?: order.status.trim().lowercase()
        val minutes = (trackingEtaMinutes ?: order.etaMinutes)?.takeIf { it > 0 }
        return OrderStatusSnapshot(
            hasActiveOrder = true,
            orderId = order.orderId,
            statusLabel = humanOrderStatus(status),
            etaLabel = etaLabel(minutes),
            progressPercent = (activeOrderProgress(status) * 100).roundToInt().coerceIn(0, 100),
        )
    }

    fun isActive(order: Order): Boolean =
        ActiveOrderRecoveryPolicy.recoverableOrders(listOf(order)).isNotEmpty()

    fun etaLabel(minutes: Int?): String = when {
        minutes == null || minutes <= 0 -> ETA_PENDING
        minutes < 60 -> "$PLUS_MINUS$minutes mnt"
        minutes % 60 == 0 -> "$PLUS_MINUS${minutes / 60} jam"
        else -> "$PLUS_MINUS${minutes / 60} jam ${minutes % 60} mnt"
    }

    fun body(statusLabel: String, etaLabel: String): String = statusLabel + SEPARATOR + etaLabel
}

data class OrderStatusSnapshot(
    val hasActiveOrder: Boolean,
    val orderId: String,
    val statusLabel: String,
    val etaLabel: String,
    val progressPercent: Int,
) {
    val title: String
        get() = if (hasActiveOrder) OrderStatusPresentation.ACTIVE_TITLE else OrderStatusPresentation.EMPTY_TITLE

    val body: String
        get() = if (hasActiveOrder) {
            OrderStatusPresentation.body(statusLabel, etaLabel)
        } else {
            OrderStatusPresentation.EMPTY_BODY
        }

    companion object {
        fun empty(): OrderStatusSnapshot = OrderStatusSnapshot(
            hasActiveOrder = false,
            orderId = "",
            statusLabel = "",
            etaLabel = "",
            progressPercent = 0,
        )
    }
}
