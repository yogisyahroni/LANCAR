package com.tembus.customer.widget

import android.content.Context

/** Last snapshot shared between the worker and the app widget process. */
internal object OrderStatusStore {
    private const val PREFS = "order_status_widget"
    private const val KEY_ACTIVE = "active"
    private const val KEY_ORDER_ID = "order_id"
    private const val KEY_STATUS = "status"
    private const val KEY_ETA = "eta"
    private const val KEY_PROGRESS = "progress"

    fun read(context: Context): OrderStatusSnapshot {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (!prefs.getBoolean(KEY_ACTIVE, false)) return OrderStatusSnapshot.empty()
        return OrderStatusSnapshot(
            hasActiveOrder = true,
            orderId = prefs.getString(KEY_ORDER_ID, "").orEmpty(),
            statusLabel = prefs.getString(KEY_STATUS, "").orEmpty(),
            etaLabel = prefs.getString(KEY_ETA, "").orEmpty(),
            progressPercent = prefs.getInt(KEY_PROGRESS, 0),
        )
    }

    fun write(context: Context, snapshot: OrderStatusSnapshot) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
            .putBoolean(KEY_ACTIVE, snapshot.hasActiveOrder)
            .putString(KEY_ORDER_ID, snapshot.orderId)
            .putString(KEY_STATUS, snapshot.statusLabel)
            .putString(KEY_ETA, snapshot.etaLabel)
            .putInt(KEY_PROGRESS, snapshot.progressPercent)
            .apply()
    }
}
