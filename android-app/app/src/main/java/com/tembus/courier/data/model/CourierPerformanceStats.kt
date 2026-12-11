package com.tembus.courier.data.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class CourierPerformanceStats(
    @SerialName("courier_id") val courierId: String,
    @SerialName("ontime_deliveries_count") val ontimeDeliveries: Int,
    @SerialName("total_deliveries_count") val totalDeliveries: Int,
    @SerialName("docs_complete_pct") val docsCompletePct: Double,
    @SerialName("avg_partner_rating") val avgPartnerRating: Double,
    @SerialName("complaint_ratio_pct") val complaintRatioPct: Double,
    // LEG-2026-001 decision 5: the authoritative key is courier_score; the
    // server still sends the old relay_score as a deprecated alias for one
    // release window, so accept both and prefer the new one.
    @SerialName("courier_score") val courierScore: Double? = null,
    @SerialName("relay_score") val relayScore: Double? = null,
    @SerialName("tier") val tier: String,
    // FB-116: feedback rating terbaru dengan komentar dari customer.
    @SerialName("recent_ratings") val recentRatings: List<CourierRatingComment> = emptyList()
) {
    /** Skor kinerja kurir, dari kunci baru atau alias deprecated. */
    val score: Double
        get() = courierScore ?: relayScore ?: 0.0
}

@Serializable
data class CourierRatingComment(
    @SerialName("stars") val stars: Int = 5,
    @SerialName("comment") val comment: String = "",
    @SerialName("created_at") val createdAt: String = ""
)
