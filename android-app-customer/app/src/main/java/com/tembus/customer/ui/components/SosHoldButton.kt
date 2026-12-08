package com.tembus.customer.ui.components

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.tembus.customer.ui.localization.CustomerTextCatalog
import com.tembus.customer.ui.screens.ride.RideSafetyToolkitPolicy
import kotlinx.coroutines.withTimeoutOrNull

/** Jarak polling tekan-tahan; cukup halus untuk progres 3 detik. */
private const val HOLD_POLL_MILLIS = 50L

/**
 * RH-025 C19 (paket 06): tombol SOS dengan tekan-tahan 3 detik.
 *
 * Kenapa tekan-tahan: satu ketukan tidak sengaja pada layar perjalanan tidak
 * boleh membuat insiden CRITICAL. Konfirmasi akhir tetap ada di dialog, jadi
 * alurnya sama seperti aplikasi ride-hailing kelas industri: tahan → konfirmasi.
 *
 * Aksesibilitas (C19):
 * - progres dibacakan lewat `stateDescription` yang hanya berubah pada ambang
 *   kasar (0–49/50–99/100), bukan tiap frame;
 * - pembaca layar tidak perlu bisa menahan jari 3 detik: aksi aksesibilitas
 *   `Aktifkan SOS` melakukan hal yang sama dengan satu kali aktivasi.
 */
@Composable
fun SosHoldButton(
    enabled: Boolean,
    onArmed: () -> Unit,
    modifier: Modifier = Modifier,
    label: String = "SOS",
    onTapClick: () -> Unit = onArmed,
    // Sumber waktu bisa diganti di test agar tekan-tahan 3 detik bisa diuji
    // deterministik tanpa menunggu waktu nyata.
    nowMillis: () -> Long = { System.currentTimeMillis() },
) {
    var heldMillis by remember { mutableLongStateOf(0L) }
    val hold = RideSafetyToolkitPolicy.holdProgress(heldMillis)
    val haptics = LocalHapticFeedback.current
    val holdSeconds = (RideSafetyToolkitPolicy.SOS_HOLD_DURATION_MS / 1000L).toInt()
    val stateText = when {
        !enabled -> CustomerTextCatalog.translate("SOS tidak tersedia")
        hold.ready -> CustomerTextCatalog.translate("SOS siap, lanjutkan konfirmasi")
        hold.progressPercent >= 50 -> CustomerTextCatalog.translate("Tahan terus untuk mengaktifkan SOS")
        else -> CustomerTextCatalog.translate("Tahan $holdSeconds detik untuk mengaktifkan SOS")
    }

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Button(
            onClick = {
                // Ketukan biasa membuka dialog konfirmasi (tidak mengirim apa
                // pun); tekan-tahan 3 detik dan custom action pembaca layar
                // memakai jalur yang sama. Pengiriman tetap butuh konfirmasi.
                onTapClick()
            },
            enabled = enabled,
            shape = RoundedCornerShape(14.dp),
            colors = ButtonDefaults.buttonColors(
                containerColor = MaterialTheme.colorScheme.error,
                contentColor = MaterialTheme.colorScheme.onError,
            ),
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 56.dp)
                .semantics {
                    role = Role.Button
                    contentDescription = CustomerTextCatalog.translate("Tombol SOS darurat")
                    stateDescription = stateText
                    customActions = listOf(
                        CustomAccessibilityAction(CustomerTextCatalog.translate("Aktifkan SOS")) {
                            if (enabled) {
                                onArmed()
                                true
                            } else {
                                false
                            }
                        }
                    )
                }
                .pointerInput(enabled) {
                    if (!enabled) return@pointerInput
                    awaitEachGesture {
                        awaitFirstDown(requireUnconsumed = false)
                        val startedAt = nowMillis()
                        var armed = false
                        while (true) {
                            val elapsed = nowMillis() - startedAt
                            heldMillis = elapsed
                            if (RideSafetyToolkitPolicy.holdProgress(elapsed).ready) {
                                armed = true
                                break
                            }
                            val event = withTimeoutOrNull(HOLD_POLL_MILLIS) { awaitPointerEvent() }
                            if (event != null && event.changes.none { it.pressed }) break
                        }
                        heldMillis = 0L
                        if (armed) {
                            haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                            onArmed()
                        }
                    }
                },
        ) {
            Text(
                text = if (hold.holding) {
                    "$label ${hold.progressPercent}%"
                } else {
                    label
                },
                fontWeight = FontWeight.Bold,
                style = MaterialTheme.typography.titleMedium,
            )
        }
        if (hold.holding) {
            LinearProgressIndicator(
                progress = { hold.progressPercent / 100f },
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 4.dp),
            )
        }
        Text(
            text = stateText,
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

