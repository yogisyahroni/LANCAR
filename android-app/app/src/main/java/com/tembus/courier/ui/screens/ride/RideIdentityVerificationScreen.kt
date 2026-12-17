package com.tembus.courier.ui.screens.ride

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.PhotoCamera
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.tembus.courier.domain.RideIdentityCapturePolicy
import com.tembus.courier.domain.RideIdentityCapturePolicy.DocumentKind
import com.tembus.courier.domain.RideIdentityCapturePolicy.UploadState
import com.tembus.courier.ui.screens.auth.KtpScannerScreen
import com.tembus.courier.ui.screens.face.ActiveLivenessScreen
import com.tembus.courier.ui.theme.TembusComponentDefaults
import com.tembus.courier.ui.theme.TembusRadius
import com.tembus.courier.ui.theme.TembusSpacing

/**
 * RH-026: identity verification inside the ride application.
 *
 * Capture reuses the scanners the registration flow already ships
 * ([KtpScannerScreen], [ActiveLivenessScreen]) instead of a second camera
 * implementation; this screen only owns consent, upload state and retry.
 */
@Composable
internal fun RideIdentityVerificationRoute(
    onDone: () -> Unit,
    onBack: () -> Unit,
    viewModel: RideIdentityVerificationViewModel = hiltViewModel()
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    var capturing by remember { mutableStateOf<DocumentKind?>(null) }

    when (capturing) {
        DocumentKind.KTP -> KtpScannerScreen(
            onSuccess = { bitmap, _ ->
                capturing = null
                viewModel.onCaptured(DocumentKind.KTP, bitmap)
            },
            onCancel = { capturing = null }
        )
        DocumentKind.SELFIE -> ActiveLivenessScreen(
            onSuccess = { bitmap ->
                capturing = null
                viewModel.onCaptured(DocumentKind.SELFIE, bitmap)
            },
            onCancel = { capturing = null }
        )
        null -> RideIdentityVerificationContent(
            consentRecorded = uiState.consentRecorded,
            states = uiState.states,
            submitting = uiState.submitting,
            submitted = uiState.submitted,
            errorMessage = uiState.errorMessage,
            onRecordConsent = viewModel::recordConsent,
            onCapture = { capturing = it },
            onRetry = viewModel::retry,
            onSubmit = { viewModel.onSubmitAcknowledged() },
            onDone = onDone,
            onBack = onBack
        )
    }
}

@Composable
internal fun RideIdentityVerificationContent(
    consentRecorded: Boolean,
    states: Map<DocumentKind, UploadState>,
    submitting: Boolean = false,
    submitted: Boolean = false,
    errorMessage: String? = null,
    onRecordConsent: () -> Unit = {},
    onCapture: (DocumentKind) -> Unit = {},
    onRetry: (DocumentKind) -> Unit = {},
    onSubmit: () -> Unit = {},
    onDone: () -> Unit = {},
    onBack: () -> Unit = {}
) {
    val canSubmit = RideIdentityCapturePolicy.canSubmit(states) && !submitting

    Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(
            modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(TembusSpacing.Large),
            verticalArrangement = Arrangement.spacedBy(TembusSpacing.Medium)
        ) {
            Text("Verifikasi identitas", fontSize = 20.sp, fontWeight = FontWeight.SemiBold)
            Text(
                "Foto KTP dan wajah dipakai sekali untuk memastikan yang mengemudi adalah pemilik akun.",
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )

            if (!consentRecorded) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(
                            MaterialTheme.colorScheme.surfaceVariant,
                            RoundedCornerShape(TembusRadius.Card)
                        )
                        .padding(TembusSpacing.Medium)
                ) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(
                            "Persetujuan pemrosesan identitas",
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 13.sp
                        )
                        RideIdentityCapturePolicy.consentLines().forEach { line ->
                            Text("• $line", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        TextButton(onClick = onRecordConsent) { Text("Saya setuju") }
                    }
                }
            }

            RideIdentityCapturePolicy.requiredDocuments.forEach { kind ->
                DocumentRow(
                    kind = kind,
                    state = states[kind] ?: UploadState.Pending,
                    captureEnabled = RideIdentityCapturePolicy.canStartCapture(consentRecorded) &&
                        !submitting && states[kind] !is UploadState.Uploading,
                    onCapture = { onCapture(kind) },
                    onRetry = { onRetry(kind) }
                )
            }

            if (errorMessage != null) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Filled.Warning, contentDescription = null, tint = MaterialTheme.colorScheme.error)
                    Spacer(Modifier.padding(horizontal = 4.dp))
                    Text(errorMessage, fontSize = 13.sp, color = MaterialTheme.colorScheme.error)
                }
            }

            if (submitted) {
                Text(
                    "Berkas terkirim. Tim verifikasi meninjau 1–2 hari kerja.",
                    fontSize = 13.sp,
                    color = MaterialTheme.colorScheme.primary
                )
                Button(
                    onClick = onDone,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp).height(50.dp),
                    colors = TembusComponentDefaults.primaryButtonColors()
                ) { Text("Selesai") }
            } else {
                Button(
                    onClick = onSubmit,
                    enabled = canSubmit,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp).height(50.dp),
                    colors = TembusComponentDefaults.primaryButtonColors()
                ) { Text(if (submitting) "Mengirim…" else "Kirim untuk verifikasi") }

                val outstanding = RideIdentityCapturePolicy.outstanding(states)
                if (outstanding.isNotEmpty() && !submitting) {
                    Text(
                        "Masih perlu: " + outstanding.joinToString(", ") { it.title },
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                TextButton(onClick = onBack) { Text("Kembali") }
            }
        }
    }
}

@Composable
private fun DocumentRow(
    kind: DocumentKind,
    state: UploadState,
    captureEnabled: Boolean,
    onCapture: () -> Unit,
    onRetry: () -> Unit
) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.surface, RoundedCornerShape(TembusRadius.Card))
            .padding(TembusSpacing.Medium)
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    imageVector = if (state is UploadState.Uploaded) {
                        Icons.Filled.CheckCircle
                    } else {
                        Icons.Filled.PhotoCamera
                    },
                    contentDescription = null,
                    tint = if (state is UploadState.Uploaded) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    }
                )
                Spacer(Modifier.padding(horizontal = 4.dp))
                Text(kind.title, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
            }
            Text(kind.guidance, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)

            when (state) {
                is UploadState.Uploaded -> Text(
                    "Tersimpan",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.primary
                )
                is UploadState.Uploading -> Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(modifier = Modifier.height(14.dp))
                    Spacer(Modifier.padding(horizontal = 4.dp))
                    Text("Mengunggah…", fontSize = 12.sp)
                }
                is UploadState.Failed -> Column {
                    Text(state.message, fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
                    TextButton(onClick = onRetry) { Text("Coba lagi") }
                }
                is UploadState.Pending -> Button(onClick = onCapture, enabled = captureEnabled) {
                    Text("Ambil foto")
                }
            }
        }
    }
}
