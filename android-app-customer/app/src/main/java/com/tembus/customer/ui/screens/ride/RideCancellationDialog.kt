package com.tembus.customer.ui.screens.ride

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.tembus.customer.ui.a11y.criticalAction
import com.tembus.customer.ui.localization.CustomerTextCatalog

/**
 * RH-025 C12 (paket 06): dialog pembatalan perjalanan ride.
 *
 * Yang ditampilkan hanya berasal dari data server dan kebijakan murni
 * [RideCancellationPolicy]: alasan batal, baris biaya (nominal hanya bila
 * server mengirimnya), dan status tombol konfirmasi. Klien tidak pernah
 * menghitung biaya sendiri.
 */
@Composable
fun RideCancellationDialog(
    stage: RideFlowResolver.RideStage,
    terms: RideCancellationPolicy.Terms?,
    submitting: Boolean,
    isOnline: Boolean,
    errorMessage: String?,
    onDismiss: () -> Unit,
    onConfirm: (reasonId: String) -> Unit,
) {
    var selectedReasonId by remember { mutableStateOf(RideCancellationPolicy.defaultReasonId()) }
    val gate = RideCancellationPolicy.evaluateSubmitGate(
        selectedReasonId = selectedReasonId,
        stage = stage,
        submitting = submitting,
        isOnline = isOnline,
    )

    AlertDialog(
        onDismissRequest = { if (!submitting) onDismiss() },
        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
        title = { Text(CustomerTextCatalog.translate("Batalkan perjalanan?")) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = RideCancellationPolicy.feeLine(terms),
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.criticalAction(CustomerTextCatalog.translate("Kebijakan biaya pembatalan")),
                )
                RideCancellationPolicy.noteLine(terms)?.let {
                    Text(it, style = MaterialTheme.typography.bodySmall)
                }
                if (!isOnline) {
                    Text(
                        text = CustomerTextCatalog.translate("Kamu sedang offline. Pembatalan menunggu koneksi."),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
                Text(
                    text = CustomerTextCatalog.translate("Pilih alasan pembatalan"),
                    style = MaterialTheme.typography.labelLarge,
                )
                Column(Modifier.selectableGroup()) {
                    RideCancellationPolicy.REASONS.forEach { reason ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 48.dp)
                                .selectable(
                                    selected = selectedReasonId == reason.id,
                                    enabled = !submitting,
                                    role = Role.RadioButton,
                                    onClick = { selectedReasonId = reason.id },
                                )
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            RadioButton(
                                selected = selectedReasonId == reason.id,
                                onClick = null,
                                enabled = !submitting,
                            )
                            Text(
                                text = reason.label(),
                                style = MaterialTheme.typography.bodyMedium,
                                modifier = Modifier.padding(start = 8.dp),
                            )
                        }
                    }
                }
                errorMessage?.let {
                    Text(
                        text = it,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Assertive },
                    )
                }
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(selectedReasonId) },
                enabled = gate.enabled,
                colors = ButtonDefaults.buttonColors(
                    containerColor = MaterialTheme.colorScheme.error,
                    contentColor = MaterialTheme.colorScheme.onError,
                ),
                modifier = Modifier
                    .heightIn(min = 48.dp)
                    .criticalAction(CustomerTextCatalog.translate("Konfirmasi pembatalan perjalanan")),
            ) { Text(CustomerTextCatalog.translate("Batalkan perjalanan")) }
        },
        dismissButton = {
            TextButton(
                onClick = onDismiss,
                enabled = !submitting,
                modifier = Modifier
                    .heightIn(min = 48.dp)
                    .criticalAction(CustomerTextCatalog.translate("Kembali ke perjalanan")),
            ) { Text(CustomerTextCatalog.translate("Lanjutkan perjalanan")) }
        },
    )
}
