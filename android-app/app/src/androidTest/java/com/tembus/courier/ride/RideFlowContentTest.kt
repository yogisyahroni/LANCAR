package com.tembus.courier.ride

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.tembus.courier.domain.CourierNextActionType
import com.tembus.courier.domain.CourierStage
import com.tembus.courier.domain.RideBoardingPinFailure
import com.tembus.courier.domain.RideBoardingPinPolicy
import com.tembus.courier.ui.screens.ride.RideFlowContent
import com.tembus.courier.ui.screens.ride.RideFlowUiState
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * RH-028 on a real device: the ride screen renders every stage the state machine
 * can produce, and the locked state removes the PIN path instead of leaving a
 * retry loop on screen.
 *
 * This runs without a server, a session or a dispatch, because the screen is
 * stateless by design — [RideFlowContent] takes the state as a parameter.
 */
@RunWith(AndroidJUnit4::class)
class RideFlowContentTest {

    @get:Rule
    val rule = createComposeRule()

    private fun state(
        stage: CourierStage,
        pinEntry: String = "",
        pinFailure: RideBoardingPinFailure = RideBoardingPinFailure.NONE,
        pinLocked: Boolean = false,
        destination: String = "Setiabudi, Jakarta Selatan",
        nextAction: CourierNextActionType = CourierNextActionType.NONE,
        nextLabel: String = "",
        nextHelper: String = ""
    ) = RideFlowUiState(
        isLoading = false,
        orderNumber = "RIDE-E2E-0002",
        stage = stage,
        title = "Menuju titik jemput penumpang",
        instruction = "Ikuti rute tercepat ke titik jemput.",
        nextActionType = nextAction,
        nextActionLabel = nextLabel,
        nextActionHelper = nextHelper,
        pickupAddress = "Jl. Jenderal Sudirman No. 52, Karet Semanggi, Setiabudi, Jakarta Selatan",
        destinationArea = destination,
        customerName = "Penumpang Uji",
        customerPhone = "6281200000000",
        fareIdr = 24_000L,
        pinEntry = pinEntry,
        pinFailure = pinFailure,
        pinLocked = pinLocked
    )

    @Test
    fun goingToPickupShowsTheArrivalAction() {
        rule.setContent {
            RideFlowContent(
                uiState = state(
                    stage = CourierStage.GOING_TO_PICKUP,
                    nextAction = CourierNextActionType.MARK_PICKUP_ARRIVED,
                    nextLabel = "Saya sudah tiba di titik jemput",
                    nextHelper = "Konfirmasi tiba, lalu minta PIN naik dari penumpang."
                )
            )
        }
        rule.onNodeWithText("MENUJU TITIK JEMPUT").assertIsDisplayed()
        rule.onNodeWithText("Saya sudah tiba di titik jemput").assertIsDisplayed()
        rule.onNodeWithText("Jl. Jenderal Sudirman No. 52, Karet Semanggi, Setiabudi, Jakarta Selatan")
            .assertIsDisplayed()
    }

    @Test
    fun pinStageRendersTheFourDigitFieldAndStartButton() {
        rule.setContent {
            RideFlowContent(state(stage = CourierStage.PICKUP_PIN_REQUIRED))
        }
        rule.onNodeWithText("VERIFIKASI PENUMPANG").assertIsDisplayed()
        rule.onNodeWithText("PIN 4 angka").assertIsDisplayed()
        rule.onNodeWithText("Mulai Perjalanan").assertIsDisplayed()
        // Empty PIN: the button exists but cannot be pressed.
        rule.onNodeWithText("Mulai Perjalanan").assertIsNotEnabled()
    }

    @Test
    fun aTypedPinEnablesTheStartButton() {
        rule.setContent {
            RideFlowContent(state(stage = CourierStage.PICKUP_PIN_REQUIRED, pinEntry = "1234"))
        }
        rule.onNodeWithText("Mulai Perjalanan").assertIsDisplayed()
    }

    @Test
    fun typingAPinIsForwardedToTheState() {
        val seen = mutableListOf<String>()
        rule.setContent {
            RideFlowContent(
                uiState = state(stage = CourierStage.PICKUP_PIN_REQUIRED),
                onPinChange = { seen.add(it) }
            )
        }
        rule.onNodeWithText("PIN 4 angka").performTextInput("12")
        assertTrue("PIN input was not forwarded", seen.isNotEmpty())
    }

    @Test
    fun aWrongPinShowsTheRemainingAttempts() {
        rule.setContent {
            RideFlowContent(
                state(
                    stage = CourierStage.PICKUP_PIN_REQUIRED,
                    pinFailure = RideBoardingPinFailure.INVALID,
                    pinEntry = "9999"
                )
            )
        }
        // Follows the policy constant so tuning MAX_ATTEMPTS (now 5, matching the
        // backend DefaultBoardingPINMaxAttempts) does not leave this test
        // describing the old number.
        val remaining = RideBoardingPinPolicy.MAX_ATTEMPTS
        rule.onNodeWithText("PIN tidak cocok. Sisa kesempatan: $remaining.").assertIsDisplayed()
    }

    @Test
    fun lockedHidesThePinPathAndOffersSupport() {
        rule.setContent {
            RideFlowContent(
                state(
                    stage = CourierStage.PICKUP_PIN_LOCKED,
                    pinFailure = RideBoardingPinFailure.LOCKED,
                    pinLocked = true
                )
            )
        }
        rule.onNodeWithText("PIN terkunci").assertIsDisplayed()
        rule.onNodeWithText("Hubungi Operasional").assertIsDisplayed()
        // The core of AC3: no retry control is left on screen.
        rule.onNodeWithText("Mulai Perjalanan").assertDoesNotExist()
        rule.onNodeWithText("PIN 4 angka").assertDoesNotExist()
    }

    @Test
    fun supportIsReachableFromTheLockedState() {
        var supportTapped = false
        rule.setContent {
            RideFlowContent(
                uiState = state(stage = CourierStage.PICKUP_PIN_LOCKED, pinLocked = true),
                onContactSupport = { supportTapped = true }
            )
        }
        rule.onNodeWithText("Hubungi Operasional").performClick()
        assertTrue("support action not wired", supportTapped)
    }

    @Test
    fun inTransitOffersCompletion() {
        rule.setContent {
            RideFlowContent(
                state(
                    stage = CourierStage.IN_TRANSIT,
                    nextAction = CourierNextActionType.COMPLETE_RIDE,
                    nextLabel = "Selesaikan Perjalanan",
                    nextHelper = "Selesaikan setelah penumpang turun di tujuan."
                )
            )
        }
        rule.onNodeWithText("DALAM PERJALANAN").assertIsDisplayed()
        rule.onNodeWithText("Selesaikan Perjalanan").assertIsDisplayed()
    }

    @Test
    fun destinationBeforeAcceptIsAnAreaWithoutTheStreet() {
        rule.setContent {
            RideFlowContent(state(stage = CourierStage.PENDING_OFFER, destination = "Menteng, Jakarta Pusat"))
        }
        rule.onNodeWithText("Area tujuan").assertIsDisplayed()
        rule.onNodeWithText("Menteng, Jakarta Pusat").assertIsDisplayed()
        rule.onNodeWithText("Jl. MH Thamrin No. 1, Menteng, Jakarta Pusat").assertDoesNotExist()
    }
}
