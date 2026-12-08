package com.tembus.customer.ui.screens.payment

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * UX-PAY-1: redirect finish hanya dipicu oleh segmen path terakhir pada
 * https/skema app, bukan substring mentah. Mencegah verifikasi palsu dari
 * query param atau path yang mengandung kata "success" di posisi lain.
 */
class PaymentRedirectPolicyTest {

    @Test
    fun httpsPathEndingInSuccessIsFinish() {
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/success"))
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/payment/success"))
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/Payment/Finish/"))
    }

    @Test
    fun otherFinishMarkersAreRecognized() {
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/finish"))
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.africa/payment/complete"))
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/x/done"))
    }

    @Test
    fun markerInsideQueryOrFragmentDoesNotTrigger() {
        // Kasus lama: substring "/success" di mana pun memicu verifikasi.
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/checkout?redirect=/success"))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/checkout?return=/finish#done"))
    }

    @Test
    fun lookalikeSegmentsDoNotTrigger() {
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/checkout/successfully"))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/unsuccessful"))
    }

    @Test
    fun nonHttpsAndUnknownSchemesAreRejected() {
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("http://pay.example.test/success"))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("javascript://pay.example.test/success"))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("ftp://pay.example.test/success"))
    }

    @Test
    fun appDeepLinkFinishIsRecognized() {
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("tembus://order/success"))
        assertTrue(PaymentRedirectPolicy.isPaymentFinishUrl("TEMBUS://payment/finish"))
    }

    @Test
    fun blankAndMalformedAreRejected() {
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl(null))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl(""))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("   "))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("https://pay.example.test/"))
        assertFalse(PaymentRedirectPolicy.isPaymentFinishUrl("not a url at all"))
    }
}
