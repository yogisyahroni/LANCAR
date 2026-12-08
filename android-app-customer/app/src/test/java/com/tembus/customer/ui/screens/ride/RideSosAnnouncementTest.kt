package com.tembus.customer.ui.screens.ride

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * RH-025 C19 (paket 06): pengumuman pembaca layar untuk tombol SOS keluar
 * sekali per ambang, bukan setiap frame, dan status pengiriman hanya diumumkan
 * saat berubah.
 */
class RideSosAnnouncementTest {

    @Test
    fun holdOnlyAnnouncesAtCoarseThresholds() {
        assertNull(RideSafetyToolkitPolicy.holdAnnouncement(RideSafetyToolkitPolicy.holdProgress(0L)))
        assertNull(RideSafetyToolkitPolicy.holdAnnouncement(RideSafetyToolkitPolicy.holdProgress(400L)))
        assertEquals(
            "Tahan terus untuk mengaktifkan SOS",
            RideSafetyToolkitPolicy.holdAnnouncement(RideSafetyToolkitPolicy.holdProgress(1_500L)),
        )
        // Ambang 50% tidak berubah-ubah tiap frame: 1,5s dan 2,9s sama-sama
        // menghasilkan teks yang sama sehingga TalkBack tidak mengulang.
        assertEquals(
            RideSafetyToolkitPolicy.holdAnnouncement(RideSafetyToolkitPolicy.holdProgress(1_500L)),
            RideSafetyToolkitPolicy.holdAnnouncement(RideSafetyToolkitPolicy.holdProgress(2_900L)),
        )
        assertEquals(
            "SOS siap dikonfirmasi",
            RideSafetyToolkitPolicy.holdAnnouncement(
                RideSafetyToolkitPolicy.holdProgress(RideSafetyToolkitPolicy.SOS_HOLD_DURATION_MS),
            ),
        )
    }

    @Test
    fun deliveryStatusIsAnnouncedOncePerState() {
        assertNull(RideSafetyToolkitPolicy.sosDeliveryAnnouncement(RideSafetyToolkitPolicy.SosDeliveryState.IDLE))
        assertNull(RideSafetyToolkitPolicy.sosDeliveryAnnouncement(RideSafetyToolkitPolicy.SosDeliveryState.SENDING))
        assertEquals(
            "SOS terkirim ke tim keselamatan",
            RideSafetyToolkitPolicy.sosDeliveryAnnouncement(RideSafetyToolkitPolicy.SosDeliveryState.SENT),
        )
        assertEquals(
            "SOS gagal terkirim. Hubungi 112 atau kontak darurat yang tersimpan.",
            RideSafetyToolkitPolicy.sosDeliveryAnnouncement(RideSafetyToolkitPolicy.SosDeliveryState.FAILED),
        )
    }
}
