package com.tembus.courier.ui.screens.ride

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.tembus.courier.data.model.Order
import com.tembus.courier.domain.RideAcceptFailure
import com.tembus.courier.domain.RideOfferPolicy
import kotlinx.coroutines.delay

/**
 * RH-027: hosts [RideOfferContent] for a live ride offer.
 *
 * The countdown is derived from the server's `offer_expires_at` on every tick, so
 * a slow device cannot stretch the window. The dialog is not dismissible by the
 * back gesture: an offer the driver ignores must expire on its own, not vanish
 * silently and leave the dispatch waiting.
 */
@Composable
internal fun RideOfferDialog(
    order: Order,
    acceptBlocked: Boolean,
    submitting: Boolean,
    failure: RideAcceptFailure?,
    onAccept: () -> Unit,
    onDecline: () -> Unit,
    onExpired: () -> Unit
) {
    val offer = remember(order.orderId, order.offerExpiresAt) { order.toRideOffer() }
    var now by remember(order.orderId, order.offerExpiresAt) {
        mutableLongStateOf(System.currentTimeMillis())
    }

    LaunchedEffect(offer.orderId) {
        while (true) {
            now = System.currentTimeMillis()
            delay(500)
        }
    }

    val remaining = RideOfferPolicy.remainingSeconds(offer.expiresAtMillis, now)
    val fraction = RideOfferPolicy.remainingFraction(
        expiresAtMillis = offer.expiresAtMillis,
        offeredAtMillis = offer.expiresAtMillis - 30_000L,
        nowMillis = now
    )

    LaunchedEffect(remaining) {
        if (remaining <= 0 && !submitting) onExpired()
    }

    Dialog(
        onDismissRequest = {},
        properties = DialogProperties(
            dismissOnBackPress = false,
            dismissOnClickOutside = false
        )
    ) {
        Box(
            modifier = Modifier.fillMaxSize().padding(12.dp),
            contentAlignment = Alignment.BottomCenter
        ) {
            Surface(color = Color.Transparent) {
                RideOfferContent(
                    offer = offer,
                    remainingSeconds = remaining,
                    remainingFraction = fraction,
                    acceptBlocked = acceptBlocked,
                    submitting = submitting,
                    failure = failure,
                    onAccept = onAccept,
                    onDecline = onDecline
                )
            }
        }
    }
}
