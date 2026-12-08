package com.tembus.customer.ui.screens.payment

import java.net.URI
import java.net.URISyntaxException

/**
 * UX-PAY-1: keputusan apakah sebuah redirect dari WebView pembayaran adalah
 * penanda "sesi selesai" yang layak memicu verifikasi ke server.
 *
 * Aturan standar industri (server tetap satu-satunya sumber kebenaran lunas):
 * - Hanya https (gateway) atau skema deep-link app `tembus` yang dipertimbangkan.
 * - Marker selesai harus berupa **segmen path terakhir** (`/success`, `/finish`,
 *   `/complete`, `/done`), bukan substring di mana pun dalam URL. Substring mentah
 *   membuat query param seperti `?redirect=/success` atau path `.../successfully`
 *   memicu verifikasi palsu.
 * - Kebijakan ini HANYA memicu `verifyPayment()`; status Paid tetap diturunkan
 *   dari status server (`PackageOrderFlowPolicy.paymentOutcome`).
 *
 * Implementasi memakai java.net.URI (murni JVM) supaya bisa di-unit-test tanpa
 * Robolectric dan tanpa dependensi framework Android.
 */
object PaymentRedirectPolicy {

    /** Segmen path terakhir yang menandai sesi pembayaran selesai. */
    val finishPathSegments: Set<String> = setOf("success", "finish", "complete", "done")

    const val APP_DEEP_LINK_SCHEME = "tembus"

    fun isPaymentFinishUrl(rawUrl: String?): Boolean {
        val value = rawUrl?.trim().orEmpty()
        if (value.isEmpty()) return false
        val uri = try {
            URI(value)
        } catch (_: URISyntaxException) {
            return false
        }
        val scheme = uri.scheme?.lowercase() ?: return false
        if (scheme != "https" && scheme != APP_DEEP_LINK_SCHEME) return false
        val pathSegments = uri.rawPath
            ?.split('/')
            ?.map { it.trim().lowercase() }
            ?.filter { it.isNotEmpty() }
            .orEmpty()
        // `tembus://order/success` menaruh marker pada authority, bukan path.
        val authority = uri.rawAuthority?.trim()?.lowercase().orEmpty()
        val markers = if (pathSegments.isEmpty()) listOf(authority) else pathSegments
        return markers.lastOrNull() in finishPathSegments
    }
}
