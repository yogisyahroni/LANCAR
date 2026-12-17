package com.tembus.customer

import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.tembus.customer.ui.screens.main.FigmaHomeHeader
import com.tembus.customer.ui.screens.main.TembusHomeServiceGrid
import com.tembus.customer.ui.theme.TEMBUSCustomerTheme
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

/**
 * UX-HOME-2026-005: invarian Home yang terukur dari kode audit, dibuktikan di
 * emulator. Test merender composable dengan state tetap, jadi tidak butuh
 * backend maupun sesi login.
 */
@RunWith(AndroidJUnit4::class)
class HomeUxTest {

    @get:Rule
    val composeRule = createComposeRule()

    private val address = "Jl. Sudirman, Kecamatan Setiabudi, Jakarta Selatan"

    @Test
    fun locationAppearsOnceWithoutTheDuplicateAreaPill() {
        composeRule.setContent {
            TEMBUSCustomerTheme {
                FigmaHomeHeader(
                    customerName = "Pelanggan",
                    onSearchClick = {},
                    locationLabel = address,
                )
            }
        }
        // Satu baris lokasi aktif, tinggi target sentuh minimal 48dp.
        composeRule
            .onNodeWithContentDescription("Lokasi Anda $address")
            .assertExists()
            .assertHeightIsAtLeast(48.dp)
        // Pill area di samping brand sudah dihapus: tidak ada deskripsi kedua.
        composeRule.onAllNodesWithContentDescription("Lokasi", substring = true)
            .assertCountEquals(1)
        composeRule.onNodeWithContentDescription("Pilih area dan aktifkan lokasi").assertDoesNotExist()
        composeRule.onNodeWithContentDescription("Lokasi aktif", substring = true).assertDoesNotExist()
    }

    @Test
    fun searchAndWalletActionsMeetTheMinimumTouchTarget() {
        composeRule.setContent {
            TEMBUSCustomerTheme {
                FigmaHomeHeader(
                    customerName = "Pelanggan",
                    onSearchClick = {},
                    locationLabel = address,
                    voucherCount = 2,
                )
            }
        }
        composeRule
            .onNodeWithContentDescription("Pelanggan. Cari layanan TEMBUS")
            .assertHeightIsAtLeast(48.dp)
        composeRule
            .onNodeWithContentDescription("Top up saldo")
            .assertHeightIsAtLeast(48.dp)
        composeRule
            .onNodeWithText("2 Voucher")
            .assertHeightIsAtLeast(48.dp)
    }

    @Test
    fun serviceGridDropsTheTaglineAndEveryTileStatesItsSubtitle() {
        composeRule.setContent {
            TEMBUSCustomerTheme {
                TembusHomeServiceGrid(
                    onKirimClick = {},
                    onFoodClick = {},
                    onAggregatorClick = {},
                    onTambalBanClick = {},
                    onTowingClick = {},
                    onMoreClick = {},
                    showRide = true,
                )
            }
        }
        composeRule.onNodeWithText("CEPAT & SIAGA", useUnmergedTree = true).assertDoesNotExist()
        listOf(
            "Instant & Sameday",
            "Pick-up Driver",
            "Kuliner Hangat",
            "Antar Jemput",
            "Darurat Siaga",
            "Derek Motor/Mobil",
            "Semua layanan",
        ).forEach { subtitle ->
            composeRule.onNodeWithText(subtitle, useUnmergedTree = true).assertExists()
        }
        composeRule.onNodeWithContentDescription("Cari").assertHeightIsAtLeast(48.dp)
    }
}
