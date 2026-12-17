package com.tembus.courier.ui.screens.ride

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Flag
import androidx.compose.material.icons.filled.Place
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.tembus.courier.domain.RideAcceptFailure
import com.tembus.courier.domain.RideDispatchMode
import com.tembus.courier.domain.RideOffer
import com.tembus.courier.domain.RideOfferPolicy
import com.tembus.courier.ui.theme.TembusComponentDefaults
import com.tembus.courier.ui.theme.TembusRadius
import com.tembus.courier.ui.theme.TembusSpacing

/**
 * RH-027: the ride offer card.
 *
 * Stateless on purpose. Every number shown is passed in from the server snapshot
 * and every decision (can the driver accept, is this a lost race, is it chained)
 * comes from [RideOfferPolicy], so the same card renders identically whether it
 * is driven by a push, a socket event or a test.
 */
@Composable
internal fun RideOfferContent(
    offer: RideOffer,
    remainingSeconds: Int,
    remainingFraction: Float,
    acceptBlocked: Boolean = false,
    submitting: Boolean = false,
    failure: RideAcceptFailure? = null,
    onAccept: () -> Unit = {},
    onDecline: () -> Unit = {}
) {
    val expired = remainingSeconds <= 0
    val canAccept = RideOfferPolicy.canAccept(
        expiresAtMillis = offer.expiresAtMillis,
        nowMillis = offer.expiresAtMillis - remainingSeconds * 1000L,
        acceptBlocked = acceptBlocked,
        alreadyAccepting = submitting
    )

    Surface(
        modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
        shape = RoundedCornerShape(TembusRadius.Sheet),
        color = MaterialTheme.colorScheme.surface
    ) {
        Column(
            modifier = Modifier.padding(TembusSpacing.Large),
            verticalArrangement = Arrangement.spacedBy(TembusSpacing.Medium)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column {
                    Text(
                        "TAWARAN PERJALANAN",
                        fontSize = 11.sp,
                        fontWeight = FontWeight.SemiBold,
                        color = MaterialTheme.colorScheme.primary
                    )
                    Text(
                        RideOfferPolicy.payoutLabel(offer.driverNetPayoutIdr),
                        fontSize = 30.sp,
                        fontWeight = FontWeight.Bold
                    )
                    Text(
                        "Pendapatan bersih",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                CountdownRing(
                    remainingSeconds = remainingSeconds,
                    fraction = remainingFraction,
                    expired = expired
                )
            }

            if (RideOfferPolicy.isChained(offer.dispatchMode)) {
                ChainedBadge()
            }

            HorizontalDivider()

            AddressRow(
                icon = Icons.Filled.Place,
                label = "Jemput · " + RideOfferPolicy.pickupLabel(offer.pickupDistanceMeters, offer.pickupEtaMinutes)
            )
            AddressRow(
                icon = Icons.Filled.Flag,
                label = "Tujuan · " + RideOfferPolicy.tripLabel(offer.tripDistanceKm),
                // Decision 2.22: the area only, never the street the passenger lives on.
                value = RideOfferPolicy.destinationLabel(offer.destinationArea)
            )

            if (RideOfferPolicy.isChained(offer.dispatchMode)) {
                Text(
                    RideOfferPolicy.chainedNotice(),
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }

            failure?.let { RideOfferFailureNote(it) }

            Button(
                onClick = onAccept,
                enabled = canAccept && !expired,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(52.dp),
                colors = TembusComponentDefaults.primaryButtonColors()
            ) {
                Text(
                    when {
                        submitting -> "Menerima…"
                        expired -> "Tawaran kedaluwarsa"
                        else -> "Terima Perjalanan"
                    }
                )
            }

            TextButton(
                onClick = onDecline,
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
                enabled = !submitting
            ) {
                Text("Lewati")
            }
        }
    }
}

@Composable
private fun CountdownRing(remainingSeconds: Int, fraction: Float, expired: Boolean) {
    val ringColor = when {
        expired -> MaterialTheme.colorScheme.outline
        remainingSeconds <= 5 -> MaterialTheme.colorScheme.error
        else -> MaterialTheme.colorScheme.primary
    }
    Box(contentAlignment = Alignment.Center) {
        Canvas(modifier = Modifier.size(64.dp)) {
            val stroke = 5.dp.toPx()
            val diameter = size.minDimension - stroke
            val topLeft = androidx.compose.ui.geometry.Offset(
                (size.width - diameter) / 2f,
                (size.height - diameter) / 2f
            )
            drawArc(
                color = ringColor.copy(alpha = 0.18f),
                startAngle = -90f,
                sweepAngle = 360f,
                useCenter = false,
                topLeft = topLeft,
                size = Size(diameter, diameter),
                style = Stroke(width = stroke)
            )
            drawArc(
                color = ringColor,
                startAngle = -90f,
                sweepAngle = 360f * fraction.coerceIn(0f, 1f),
                useCenter = false,
                topLeft = topLeft,
                size = Size(diameter, diameter),
                style = Stroke(width = stroke)
            )
        }
        Text(
            text = remainingSeconds.toString(),
            fontWeight = FontWeight.Bold,
            fontSize = 18.sp,
            color = ringColor
        )
    }
}

@Composable
private fun ChainedBadge() {
    Box(
        modifier = Modifier
            .background(
                color = MaterialTheme.colorScheme.primary.copy(alpha = 0.12f),
                shape = RoundedCornerShape(TembusRadius.Chip)
            )
            .padding(horizontal = 10.dp, vertical = 4.dp)
    ) {
        Text(
            "PERJALANAN SAMBUNGAN",
            fontSize = 11.sp,
            fontWeight = FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.primary
        )
    }
}

@Composable
private fun AddressRow(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    label: String,
    value: String? = null
) {
    Row(modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp), verticalAlignment = Alignment.Top) {
        Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
        Spacer(Modifier.width(8.dp))
        Column {
            Text(label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (value != null) {
                Text(value, fontWeight = FontWeight.Medium)
            }
        }
    }
}

/**
 * A lost race and an expired window are ordinary marketplace outcomes, so they are
 * rendered as information. Anything else is the driver's problem to act on and is
 * coloured as such.
 */
@Composable
private fun RideOfferFailureNote(failure: RideAcceptFailure) {
    val neutral = RideOfferPolicy.isNeutralOutcome(failure)
    val background = if (neutral) {
        MaterialTheme.colorScheme.surfaceVariant
    } else {
        MaterialTheme.colorScheme.errorContainer
    }
    val content = if (neutral) {
        MaterialTheme.colorScheme.onSurfaceVariant
    } else {
        MaterialTheme.colorScheme.onErrorContainer
    }
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .background(background, RoundedCornerShape(TembusRadius.Card))
            .padding(TembusSpacing.Medium)
    ) {
        Text(
            RideOfferPolicy.acceptFailureMessage(failure),
            color = content,
            fontSize = 13.sp
        )
    }
}

/** Designer-facing default so the offer card can be previewed without a server. */
internal fun previewRideOffer(
    mode: RideDispatchMode = RideDispatchMode.STANDARD,
    destinationArea: String = "Setiabudi, Jakarta Selatan"
): RideOffer = RideOffer(
    orderId = "preview-order",
    orderNumber = "RIDE-PREVIEW",
    offerSeq = 1,
    expiresAtMillis = System.currentTimeMillis() + 15_000L,
    pickupDistanceMeters = 850,
    pickupEtaMinutes = 3,
    tripDistanceKm = 7.4,
    driverNetPayoutIdr = 24_500,
    dispatchMode = mode,
    destinationArea = destinationArea
)
