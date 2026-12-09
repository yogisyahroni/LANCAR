package com.tembus.courier.ride

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.tembus.courier.domain.RideAcceptFailure
import com.tembus.courier.domain.RideApplicationState
import com.tembus.courier.domain.RideCapabilityApplication
import com.tembus.courier.domain.RideDispatchMode
import com.tembus.courier.domain.RideOffer
import com.tembus.courier.ui.screens.ride.RideApplicationContent
import com.tembus.courier.ui.screens.ride.RideOfferContent
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * RH-026 and RH-027 on a real device.
 *
 * Both screens are stateless, so the whole surface can be exercised without a
 * server: what is proven here is exactly what a driver would see.
 */
@RunWith(AndroidJUnit4::class)
class RideOfferAndApplicationContentTest {

    @get:Rule
    val rule = createComposeRule()

    private val now = 1_000_000L

    private fun offer(
        mode: RideDispatchMode = RideDispatchMode.STANDARD,
        destinationArea: String = "Setiabudi, Jakarta Selatan",
        expiresAtMillis: Long = now + 15_000L
    ) = RideOffer(
        orderId = "order-1",
        orderNumber = "RIDE-0007",
        offerSeq = 1,
        expiresAtMillis = expiresAtMillis,
        pickupDistanceMeters = 850,
        pickupEtaMinutes = 3,
        tripDistanceKm = 7.4,
        driverNetPayoutIdr = 24_500,
        dispatchMode = mode,
        destinationArea = destinationArea
    )

    // --- RH-027 -------------------------------------------------------------

    @Test
    fun offerShowsPayoutPickupAndTrip() {
        rule.setContent {
            RideOfferContent(offer = offer(), remainingSeconds = 15, remainingFraction = 1f)
        }
        rule.onNodeWithText("Rp24.500").assertIsDisplayed()
        rule.onNodeWithText("Jemput · 850 m · 3 mnt").assertIsDisplayed()
        rule.onNodeWithText("Tujuan · 7.4 km perjalanan").assertIsDisplayed()
        rule.onNodeWithText("Setiabudi, Jakarta Selatan").assertIsDisplayed()
        rule.onNodeWithText("Terima Perjalanan").assertIsDisplayed()
    }

    @Test
    fun chainedOfferExplainsWherePickupIsMeasured() {
        rule.setContent {
            RideOfferContent(
                offer = offer(mode = RideDispatchMode.CHAINED),
                remainingSeconds = 12,
                remainingFraction = 0.8f
            )
        }
        rule.onNodeWithText("PERJALANAN SAMBUNGAN").assertIsDisplayed()
        rule.onNodeWithText(
            "Perjalanan sambungan: penjemputan dihitung dari titik akhir trip kamu sekarang, tanpa bonus jemput."
        ).assertIsDisplayed()
    }

    @Test
    fun anExpiredOfferCannotBeAccepted() {
        rule.setContent {
            RideOfferContent(
                offer = offer(expiresAtMillis = now),
                remainingSeconds = 0,
                remainingFraction = 0f
            )
        }
        rule.onNodeWithText("Tawaran kedaluwarsa").assertIsNotEnabled()
    }

    @Test
    fun aLostRaceIsShownAsInformationNotAnError() {
        rule.setContent {
            RideOfferContent(
                offer = offer(),
                remainingSeconds = 9,
                remainingFraction = 0.6f,
                failure = RideAcceptFailure.ALREADY_ASSIGNED
            )
        }
        rule.onNodeWithText("Perjalanan ini sudah diambil driver lain. Kami carikan tawaran berikutnya.")
            .assertIsDisplayed()
    }

    @Test
    fun acceptingCallsBackOnce() {
        var accepted = 0
        rule.setContent {
            RideOfferContent(
                offer = offer(),
                remainingSeconds = 15,
                remainingFraction = 1f,
                onAccept = { accepted++ }
            )
        }
        rule.onNodeWithText("Terima Perjalanan").performClick()
        assertTrue("accept was not wired", accepted == 1)
    }

    @Test
    fun aBlockedCapabilityDisablesAccept() {
        rule.setContent {
            RideOfferContent(
                offer = offer(),
                remainingSeconds = 15,
                remainingFraction = 1f,
                acceptBlocked = true
            )
        }
        rule.onNodeWithText("Terima Perjalanan").assertIsNotEnabled()
    }

    // --- RH-026 -------------------------------------------------------------

    private fun application(
        state: RideApplicationState,
        attemptsUsed: Int = 0,
        reasons: List<String> = emptyList(),
        inManualReview: Boolean = false
    ) = RideCapabilityApplication(
        state = state,
        rejectionReasons = reasons,
        attemptsUsed = attemptsUsed,
        inManualReview = inManualReview
    )

    @Test
    fun aBlockedApplicationExplainsWhatToFix() {
        rule.setContent {
            RideApplicationContent(
                application = application(
                    state = RideApplicationState.NEEDS_FIX,
                    attemptsUsed = 1,
                    reasons = listOf("Foto STNK tidak terbaca")
                ),
                nowMillis = now
            )
        }
        rule.onNodeWithText("Perlu perbaikan").assertIsDisplayed()
        rule.onNodeWithText("Foto STNK tidak terbaca").assertIsDisplayed()
        rule.onNodeWithText("Percobaan terpakai: 1 dari 3").assertIsDisplayed()
        rule.onNodeWithText("Kirim ulang berkas").assertIsDisplayed()
    }

    @Test
    fun exhaustedAttemptsRemoveTheResubmitButton() {
        rule.setContent {
            RideApplicationContent(
                application = application(state = RideApplicationState.REJECTED, attemptsUsed = 3),
                nowMillis = now
            )
        }
        rule.onNodeWithText("Menunggu tinjauan operasional").assertIsNotEnabled()
    }

    @Test
    fun anApprovedDriverIsToldToGoOnline() {
        rule.setContent {
            RideApplicationContent(
                application = application(state = RideApplicationState.APPROVED),
                nowMillis = now
            )
        }
        rule.onNodeWithText("Siap menerima perjalanan").assertIsDisplayed()
    }

    @Test
    fun identityCaptureStaysClosedUntilConsent() {
        rule.setContent {
            RideApplicationContent(
                application = application(state = RideApplicationState.NOT_STARTED),
                nowMillis = now,
                consentRecorded = false
            )
        }
        rule.onNodeWithText("Saya setuju dan lanjutkan").assertIsDisplayed()
        rule.onNodeWithText("Daftar jadi driver ride").assertIsNotEnabled()
    }

    @Test
    fun consentOpensTheRegistrationAction() {
        var consented = false
        rule.setContent {
            RideApplicationContent(
                application = application(state = RideApplicationState.NOT_STARTED),
                nowMillis = now,
                consentRecorded = true,
                onRegister = { consented = true }
            )
        }
        rule.onNodeWithText("Daftar jadi driver ride").performClick()
        assertTrue("register was not wired", consented)
    }

    @Test
    fun onlyTheMaskedNikIsRendered() {
        rule.setContent {
            RideApplicationContent(
                application = application(state = RideApplicationState.PENDING),
                nowMillis = now,
                maskedNik = "3174••••••••0001",
                consentRecorded = true
            )
        }
        rule.onNodeWithText("3174••••••••0001").assertIsDisplayed()
        rule.onNodeWithText("3174012507900001").assertDoesNotExist()
    }
}
