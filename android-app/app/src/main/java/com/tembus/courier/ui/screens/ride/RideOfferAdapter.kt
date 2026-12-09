package com.tembus.courier.ui.screens.ride

import com.tembus.courier.data.model.Order
import com.tembus.courier.data.model.distanceKmValue
import com.tembus.courier.data.model.estimatedNetEarningsIdr
import com.tembus.courier.domain.RideDispatchMode
import com.tembus.courier.domain.RideOffer
import com.tembus.courier.domain.RideOfferPolicy

/**
 * RH-027: turns the server's order payload into the offer the driver sees.
 *
 * Pure, so the mapping is testable and the card never reaches into [Order].
 *
 * The accept window comes from the server's `offer_expires_at`. When the payload
 * carries none, the offer is treated as already expired rather than granted a
 * made-up deadline: a countdown the server never agreed to is worse than no offer.
 */
internal fun Order.toRideOffer(
    nowMillis: Long = System.currentTimeMillis(),
    pickupDistanceMeters: Int = 0,
    pickupEtaMinutes: Int = 0,
    dispatchMode: String? = null
): RideOffer = RideOffer(
    orderId = orderId,
    orderNumber = orderNumber.orEmpty().ifBlank { orderId.take(8) },
    offerSeq = sequenceNo ?: 0,
    expiresAtMillis = offerExpiresAt ?: nowMillis,
    pickupDistanceMeters = pickupDistanceMeters.coerceAtLeast(0),
    pickupEtaMinutes = pickupEtaMinutes.coerceAtLeast(0),
    tripDistanceKm = distanceKmValue(),
    driverNetPayoutIdr = estimatedNetEarningsIdr(),
    dispatchMode = RideDispatchMode.fromServer(dispatchMode),
    // Decision 2.22: the driver sees an area before accepting, never the street.
    destinationArea = RideOfferPolicy.areaOnly(dropAddress)
)
