package com.tembus.customer

import android.content.ContentValues
import android.graphics.Bitmap
import android.os.Environment
import android.provider.MediaStore
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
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

    /** Menyimpan tampilan test ke Downloads/HomeShots agar bisa dilihat tanpa login. */
    private fun captureHomeScreenshot(fileName: String) {
        val bitmap = composeRule.onRoot().captureToImage().asAndroidBitmap()
        val resolver = InstrumentationRegistry.getInstrumentation().targetContext.contentResolver
        val values = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, fileName)
            put(MediaStore.MediaColumns.MIME_TYPE, "image/png")
            put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/HomeShots")
        }
        val uri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
            ?: error("cannot create screenshot entry")
        resolver.openOutputStream(uri)?.use { output ->
            bitmap.compress(Bitmap.CompressFormat.PNG, 100, output)
        } ?: error("cannot open screenshot output")
    }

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
        captureHomeScreenshot("home_header_location.png")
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
        captureHomeScreenshot("home_header_wallet.png")
    }

    @Test
    fun serviceGridHasNoSubtitlesNoSearchTileAndSplitsRideByVehicle() {
        composeRule.setContent {
            TEMBUSCustomerTheme {
                TembusHomeServiceGrid(
                    onKirimClick = {},
                    onFoodClick = {},
                    onAggregatorClick = {},
                    onTambalBanClick = {},
                    onTowingClick = {},
                    showRide = true,
                )
            }
        }
        composeRule.onNodeWithText("CEPAT & SIAGA", useUnmergedTree = true).assertDoesNotExist()
        // Subtitle di bawah tile dihapus: label saja.
        listOf(
            "Instant & Sameday",
            "Pick-up Driver",
            "Kuliner Hangat",
            "Antar Jemput",
            "Darurat Siaga",
            "Derek Motor/Mobil",
            "Semua layanan",
        ).forEach { subtitle ->
            composeRule.onNodeWithText(subtitle, useUnmergedTree = true).assertDoesNotExist()
        }
        // "Cari" sudah ada di header, tidak diulang di grid.
        composeRule.onNodeWithContentDescription("Cari").assertDoesNotExist()
        // Ride dipecah per kendaraan.
        composeRule.onNodeWithContentDescription("Motor").assertHeightIsAtLeast(48.dp)
        composeRule.onNodeWithContentDescription("Mobil").assertExists()
        captureHomeScreenshot("home_service_grid.png")
    }
}
