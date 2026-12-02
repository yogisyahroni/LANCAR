package com.tembus.customer.notification

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.os.Build
import androidx.core.app.NotificationCompat
import com.tembus.customer.R
import com.tembus.customer.widget.OrderStatusSnapshot
import com.tembus.customer.widget.OrderStatusWidget

/**
 * Ongoing, silent notification for the active order.
 *
 * Lock-screen rule: the content is VISIBILITY_PRIVATE, and the public version
 * carries a generic line, so a bystander never sees the order status, ETA,
 * address, or customer name.
 */
internal object OngoingOrderNotification {
    private const val CHANNEL_ID = "tembus_customer_ongoing"
    private const val NOTIFICATION_ID = 4107

    fun show(context: Context, snapshot: OrderStatusSnapshot) {
        if (!snapshot.hasActiveOrder) {
            cancel(context)
            return
        }
        ensureChannel(context)
        val publicVersion = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(context.getString(R.string.widget_order_status_title))
            .setContentText("Buka aplikasi untuk melihat progres")
            .build()

        val builder = NotificationCompat.Builder(context, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(snapshot.title)
            .setContentText(snapshot.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(snapshot.body))
            .setContentIntent(OrderStatusWidget.openApp(context, snapshot.orderId))
            .setProgress(100, snapshot.progressPercent, false)
            .setCategory(NotificationCompat.CATEGORY_PROGRESS)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setSilent(true)
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setPublicVersion(publicVersion)

        notificationManager(context)?.notify(NOTIFICATION_ID, builder.build())
    }

    fun cancel(context: Context) {
        notificationManager(context)?.cancel(NOTIFICATION_ID)
    }

    private fun notificationManager(context: Context): NotificationManager? =
        context.getSystemService(Context.NOTIFICATION_SERVICE) as? NotificationManager

    private fun ensureChannel(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val channel = NotificationChannel(
            CHANNEL_ID,
            "Pesanan Berjalan",
            NotificationManager.IMPORTANCE_LOW,
        ).apply {
            description = "Progres pesanan aktif, tanpa suara."
            setShowBadge(false)
            lockscreenVisibility = NotificationCompat.VISIBILITY_PRIVATE
        }
        notificationManager(context)?.createNotificationChannel(channel)
    }
}
