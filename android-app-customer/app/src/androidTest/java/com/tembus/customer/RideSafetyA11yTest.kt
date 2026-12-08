package com.tembus.customer

import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.tembus.customer.ui.components.SosHoldButton
import com.tembus.customer.ui.screens.ride.RideCancellationDialog
import com.tembus.customer.ui.screens.ride.RideCancellationPolicy
import com.tembus.customer.ui.screens.ride.RideCompleteScreen
import com.tembus.customer.ui.screens.ride.RideFlowResolver
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * RH-023 AC2, RH-024 AC3, RH-025 AC3 (paket 06) — bukti di emulator/perangkat:
 * tombol safety bisa dioperasikan pembaca layar (custom action), target sentuh
 * memadai pada skala font besar, dan nominal struk ride adalah nilai server apa
 * adanya sehingga sama dengan settlement.
 *
 * Test ini merender composable dengan state tetap, jadi tidak butuh backend.
 * Alur end-to-end dengan server tetap diuji lewat Maestro/uji manual.
 */
@RunWith(AndroidJUnit4::class)
class RideSafetyA11yTest {

    @get:Rule
    val composeRule = createComposeRule()

    @Test
    fun sosIsOperableWithoutHoldingForThreeSeconds() {
        var armed = 0
        composeRule.setContent {
            SosHoldButton(enabled = true, onArmed = { armed += 1 })
        }
        // Pembaca layar tidak bisa menahan jari 3 detik: node tombol harus punya
        // aksi aksesibilitas yang bisa diaktifkan dengan satu aksi.
        val node = composeRule.onNodeWithContentDescription("Tombol SOS darurat")
        val actions = node.fetchSemanticsNode().config[SemanticsActions.CustomActions]
        assertTrue("custom action SOS harus tersedia untuk TalkBack", actions.isNotEmpty())
        assertTrue(actions.first().action())
        composeRule.waitForIdle()
        assertEquals(1, armed)
    }

    @Test
    fun sosSurfacesTheThreeSecondHoldRequirement() {
        composeRule.setContent {
            SosHoldButton(enabled = true, onArmed = {})
        }
        // Syarat tekan-tahan 3 detik harus terbaca di layar (bukan hanya warna).
        composeRule.onNodeWithText("Tahan 3 detik untuk mengaktifkan SOS").assertExists()
    }

    @Test
    fun rideCompleteShowsTheServerSettlementAmountUnchanged() {
        val serverTotal = 27_500L
        composeRule.setContent {
            RideCompleteScreen(
                orderId = "order-1",
                finalTotalIdr = serverTotal,
                onBackClick = {},
                onRateClick = {},
                onTipClick = {},
                onReportLostItemClick = {},
                onGetHelpClick = {},
            )
        }
        // Nilai struk = nilai settlement server (Rupiah utuh, bukan hitungan
        // klien). Ini bukti klaim RH-024 AC4 di tingkat UI.
        composeRule.onNodeWithText("Rp27500").assertExists()
    }

    @Test
    fun emergencyAndCompletionActionsStayTappableAtLargeFontScale() {
        composeRule.setContent {
            // fontScale 2.0 = setelan aksesibilitas "font terbesar" Android.
            CompositionLocalProvider(LocalDensity provides Density(2.75f, 2.0f)) {
                Column {
                    RideCompleteScreen(
                        orderId = "order-1",
                        finalTotalIdr = 27_500L,
                        onBackClick = {},
                        onRateClick = {},
                        onTipClick = {},
                        onReportLostItemClick = {},
                        onGetHelpClick = {},
                    )
                }
            }
        }
        // Semua tombol aksi mempertahankan target sentuh minimal 48dp meski
        // teks dua kali lebih besar.
        listOf(
            "Bagaimana perjalananmu?",
            "Beri tip untuk driver",
            "Barang tertinggal",
            "Butuh bantuan untuk perjalanan ini?",
        ).forEach { label ->
            composeRule.onNodeWithText(label).assertExists().assertHeightIsAtLeast(48.dp)
        }
    }

    @Test
    fun cancellationDialogNeverInventsAFeeWhenServerHasNone() {
        val expectedFeeLine = RideCancellationPolicy.feeLine(terms = null)
        composeRule.setContent {
            RideCancellationDialog(
                stage = RideFlowResolver.RideStage.SEARCHING,
                terms = null,
                submitting = false,
                isOnline = true,
                errorMessage = null,
                onDismiss = {},
                onConfirm = {},
            )
        }
        // Tanpa nominal dari server, dialog hanya menyatakan kebijakan
        // dikonfirmasi server — tidak ada angka karangan.
        composeRule.onNodeWithText(expectedFeeLine).assertExists()
        composeRule.onNodeWithText("Rp0", substring = true).assertDoesNotExist()
    }

    @Test
    fun cancellationSendsTheSelectedReason() {
        var confirmedReason: String? = null
        composeRule.setContent {
            RideCancellationDialog(
                stage = RideFlowResolver.RideStage.WAITING_ARRIVAL,
                terms = RideCancellationPolicy.Terms(feeIdr = 0),
                submitting = false,
                isOnline = true,
                errorMessage = null,
                onDismiss = {},
                onConfirm = { confirmedReason = it },
            )
        }
        composeRule.onNodeWithText("Batalkan perjalanan").performClick()
        composeRule.waitForIdle()
        assertEquals(RideCancellationPolicy.defaultReasonId(), confirmedReason)
    }
}
