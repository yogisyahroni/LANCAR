package com.tembus.customer.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.widget.RemoteViews
import com.tembus.customer.R
import com.tembus.customer.ui.MainActivity

/**
 * Home-screen widget for the single active order. Classic AppWidgetProvider on
 * purpose: Glance would add a dependency for two TextViews.
 */
class OrderStatusWidget : AppWidgetProvider() {

    override fun onUpdate(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetIds: IntArray,
    ) {
        push(context, appWidgetManager, appWidgetIds, OrderStatusStore.read(context))
    }

    companion object {
        fun trackingUri(orderId: String): String = OrderStatusPresentation.trackingUri(orderId)

        /** Re-renders every placed widget instance from the last stored snapshot. */
        fun refresh(context: Context) {
            val manager = AppWidgetManager.getInstance(context) ?: return
            val ids = manager.getAppWidgetIds(ComponentName(context, OrderStatusWidget::class.java))
            if (ids.isEmpty()) return
            push(context, manager, ids, OrderStatusStore.read(context))
        }

        fun push(
            context: Context,
            manager: AppWidgetManager,
            ids: IntArray,
            snapshot: OrderStatusSnapshot,
        ) {
            ids.forEach { id -> manager.updateAppWidget(id, buildViews(context, snapshot)) }
        }

        fun buildViews(context: Context, snapshot: OrderStatusSnapshot): RemoteViews {
            val views = RemoteViews(context.packageName, R.layout.order_status_widget)
            views.setTextViewText(R.id.widget_title, snapshot.title)
            views.setTextViewText(R.id.widget_body, snapshot.body)
            views.setOnClickPendingIntent(R.id.widget_root, openApp(context, snapshot.orderId))
            return views
        }

        fun openApp(context: Context, orderId: String): PendingIntent {
            val intent = Intent(context, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_CLEAR_TOP or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP
                if (orderId.isBlank()) {
                    action = Intent.ACTION_MAIN
                } else {
                    action = Intent.ACTION_VIEW
                    data = Uri.parse(trackingUri(orderId))
                }
            }
            return PendingIntent.getActivity(
                context,
                orderId.hashCode(),
                intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
            )
        }
    }
}
