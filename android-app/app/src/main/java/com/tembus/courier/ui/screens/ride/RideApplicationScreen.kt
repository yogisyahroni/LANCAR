package com.tembus.courier.ui.screens.ride

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.tembus.courier.domain.RideApplicationState
import com.tembus.courier.domain.RideCapabilityApplication
import com.tembus.courier.domain.RideCapabilityPolicy
import com.tembus.courier.ui.theme.TembusComponentDefaults
import com.tembus.courier.ui.theme.TembusRadius
import com.tembus.courier.ui.theme.TembusSpacing

/**
 * RH-026: the driver's ride capability application.
 *
 * Stateless like the other ride screens. Every word on it comes from
 * [RideCapabilityPolicy], which is why the five application states cannot drift
 * between the card, the banner and the eligibility gate used by the offer screen.
 */
@Composable
internal fun RideApplicationContent(
    application: RideCapabilityApplication,
    nowMillis: Long,
    maskedNik: String? = null,
    consentRecorded: Boolean = false,
    submitting: Boolean = false,
    onRegister: () -> Unit = {},
    onResubmit: () -> Unit = {},
    onRecordConsent: () -> Unit = {}
) {
    val state = RideCapabilityPolicy.effectiveState(application, nowMillis)
    val reasons = RideCapabilityPolicy.reasonLines(application)

    Surface(
        modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
        shape = RoundedCornerShape(TembusRadius.Sheet),
        color = MaterialTheme.colorScheme.surface
    ) {
        Column(
            modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(TembusSpacing.Large),
            verticalArrangement = Arrangement.spacedBy(TembusSpacing.Medium)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    imageVector = when (state) {
                        RideApplicationState.APPROVED -> Icons.Filled.CheckCircle
                        RideApplicationState.PENDING -> Icons.Filled.Info
                        else -> Icons.Filled.Lock
                    },
                    contentDescription = null,
                    tint = when (state) {
                        RideApplicationState.APPROVED -> MaterialTheme.colorScheme.primary
                        RideApplicationState.NEEDS_FIX, RideApplicationState.REJECTED ->
                            MaterialTheme.colorScheme.error
                        else -> MaterialTheme.colorScheme.onSurfaceVariant
                    }
                )
                Spacer(Modifier.width(8.dp))
                Text(
                    RideCapabilityPolicy.statusHeadline(application, nowMillis),
                    fontWeight = FontWeight.Bold,
                    fontSize = 18.sp
                )
            }

            Text(
                RideCapabilityPolicy.statusDetail(application, nowMillis),
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            if (reasons.isNotEmpty()) {
                HorizontalDivider()
                Text("Yang perlu diperbaiki", fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                reasons.forEach { reason ->
                    Row(verticalAlignment = Alignment.Top) {
                        Text("•", color = MaterialTheme.colorScheme.error)
                        Spacer(Modifier.width(6.dp))
                        Text(reason, fontSize = 13.sp)
                    }
                }
            }

            if (application.attemptsUsed > 0) {
                Text(
                    "Percobaan terpakai: ${application.attemptsUsed} dari ${application.maxAttempts}",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }

            if (!maskedNik.isNullOrBlank()) {
                HorizontalDivider()
                Text("NIK terdaftar", fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                // Only ever the masked form: the raw NIK is never rendered.
                Text(maskedNik, fontSize = 14.sp)
            }

            if (state == RideApplicationState.NOT_STARTED || state == RideApplicationState.EXPIRED) {
                ConsentBlock(consentRecorded = consentRecorded, onRecordConsent = onRecordConsent)
            }

            PrimaryAction(
                application = application,
                state = state,
                nowMillis = nowMillis,
                submitting = submitting,
                consentRecorded = consentRecorded,
                onRegister = onRegister,
                onResubmit = onResubmit
            )

            Text(
                "Verifikasi wajah dan dokumen diproses sesuai kebijakan privasi. NIK disimpan " +
                    "sebagai pseudonim, bukan teks asli.",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        }
    }
}

@Composable
private fun ConsentBlock(consentRecorded: Boolean, onRecordConsent: () -> Unit) {
    Card(
        modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant)
    ) {
        Column(Modifier.padding(TembusSpacing.Medium), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text("Persetujuan pemrosesan identitas", fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
            RideCapabilityPolicy.consentCopy().forEach { line ->
                Text("• $line", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (!consentRecorded) {
                TextButton(onClick = onRecordConsent) {
                    Text("Saya setuju dan lanjutkan")
                }
            } else {
                Text(
                    "Persetujuan tercatat (${RideCapabilityPolicy.CONSENT_VERSION}).",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.primary
                )
            }
        }
    }
}

@Composable
private fun PrimaryAction(
    application: RideCapabilityApplication,
    state: RideApplicationState,
    nowMillis: Long,
    submitting: Boolean,
    consentRecorded: Boolean,
    onRegister: () -> Unit,
    onResubmit: () -> Unit
) {
    val canResubmit = RideCapabilityPolicy.canResubmit(application, nowMillis)
    val label: String
    val onClick: () -> Unit
    val enabled: Boolean

    when (state) {
        RideApplicationState.NOT_STARTED -> {
            label = "Daftar jadi driver ride"
            onClick = onRegister
            // No identity capture before consent, so the primary action stays closed.
            enabled = RideCapabilityPolicy.canStartIdentityCapture(consentRecorded) && !submitting
        }
        RideApplicationState.EXPIRED -> {
            label = "Perbarui dokumen"
            onClick = onResubmit
            enabled = canResubmit && !submitting
        }
        RideApplicationState.NEEDS_FIX, RideApplicationState.REJECTED -> {
            label = if (canResubmit) "Kirim ulang berkas" else "Menunggu tinjauan operasional"
            onClick = onResubmit
            enabled = canResubmit && !submitting
        }
        RideApplicationState.PENDING -> {
            label = "Sedang ditinjau"
            onClick = {}
            enabled = false
        }
        RideApplicationState.APPROVED -> {
            label = "Siap menerima perjalanan"
            onClick = {}
            enabled = false
        }
    }

    // Pending and approved have nothing to do, and the headline already says so.
    // A disabled button repeating the headline is dead weight on screen.
    if (!enabled && (state == RideApplicationState.PENDING || state == RideApplicationState.APPROVED)) {
        return
    }

    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier
            .fillMaxWidth()
            .height(50.dp),
        colors = TembusComponentDefaults.primaryButtonColors()
    ) {
        Text(if (submitting) "Memproses…" else label)
    }
}

/** Status strip reused wherever the ride capability gates something else. */
@Composable
internal fun RideCapabilityStrip(
    application: RideCapabilityApplication,
    nowMillis: Long
) {
    val state = RideCapabilityPolicy.effectiveState(application, nowMillis)
    val background = when (state) {
        RideApplicationState.APPROVED -> MaterialTheme.colorScheme.primary.copy(alpha = 0.10f)
        RideApplicationState.PENDING -> MaterialTheme.colorScheme.surfaceVariant
        else -> MaterialTheme.colorScheme.errorContainer
    }
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .background(background, RoundedCornerShape(TembusRadius.Card))
            .padding(TembusSpacing.Medium)
    ) {
        Text(
            RideCapabilityPolicy.statusHeadline(application, nowMillis),
            fontSize = 13.sp,
            fontWeight = FontWeight.Medium
        )
    }
}
