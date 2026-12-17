package com.tembus.courier.ui.screens.ride

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Chat
import androidx.compose.material.icons.filled.Flag
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.hilt.navigation.compose.hiltViewModel
import com.tembus.courier.domain.CourierNextActionType
import com.tembus.courier.domain.CourierStage
import com.tembus.courier.domain.RideAudioPolicy
import com.tembus.courier.domain.RideBoardingPinPolicy
import com.tembus.courier.domain.RidePassengerRatingPolicy
import com.tembus.courier.ui.localization.CourierText as Text
import com.tembus.courier.ui.theme.TembusComponentDefaults
import com.tembus.courier.ui.theme.TembusRadius
import com.tembus.courier.ui.theme.TembusSpacing

/**
 * RH-028: the ride trip screen. It renders [CourierStage] from the canonical state
 * machine — it decides nothing itself, which is why the same server status always
 * produces the same screen for ride, package and food.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun RideFlowScreen(
    orderId: String,
    onBackClick: () -> Unit,
    onComplete: () -> Unit,
    onContactSupport: () -> Unit = {},
    viewModel: RideFlowViewModel = hiltViewModel()
) {
    val uiState by viewModel.uiState.collectAsState()
    val snackbarHostState = remember { SnackbarHostState() }
    val context = LocalContext.current
    var micPermissionGranted by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) ==
                PackageManager.PERMISSION_GRANTED
        )
    }
    val micPermissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        micPermissionGranted = granted
        if (granted) viewModel.startAudioRecording()
    }

    LaunchedEffect(orderId) { viewModel.loadOrder(orderId) }

    LaunchedEffect(uiState.completed) {
        if (uiState.completed) onComplete()
    }

    LaunchedEffect(uiState.error) {
        uiState.error?.let { snackbarHostState.showSnackbar(it) }
    }

    RideFlowContent(
        uiState = uiState,
        snackbarHostState = snackbarHostState,
        onBackClick = onBackClick,
        onPinChange = viewModel::onPinInput,
        onSubmitPin = viewModel::submitPin,
        onArrived = viewModel::markArrived,
        onCompleteRide = viewModel::completeRide,
        onRatingScore = viewModel::onRatingScore,
        onRatingTagToggle = viewModel::onRatingTagToggle,
        onRatingComment = viewModel::onRatingComment,
        onSubmitRating = viewModel::submitRating,
        onSkipRating = viewModel::skipRating,
        onAudioConsent = viewModel::submitAudioConsent,
        onStartAudio = {
            if (micPermissionGranted) {
                viewModel.startAudioRecording()
            } else {
                micPermissionLauncher.launch(Manifest.permission.RECORD_AUDIO)
            }
        },
        onStopAudio = viewModel::stopAudioRecording,
        onRetryAudioUpload = viewModel::retryAudioUpload,
        onContactSupport = onContactSupport
    )
}

/**
 * Stateless body of the ride screen. Hoisted out of [RideFlowScreen] so the same
 * rendering can be tested on a device without a server, a session or a dispatch.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun RideFlowContent(
    uiState: RideFlowUiState,
    snackbarHostState: SnackbarHostState = remember { SnackbarHostState() },
    onBackClick: () -> Unit = {},
    onPinChange: (String) -> Unit = {},
    onSubmitPin: () -> Unit = {},
    onArrived: () -> Unit = {},
    onCompleteRide: () -> Unit = {},
    onRatingScore: (Int) -> Unit = {},
    onRatingTagToggle: (String) -> Unit = {},
    onRatingComment: (String) -> Unit = {},
    onSubmitRating: () -> Unit = {},
    onSkipRating: () -> Unit = {},
    onAudioConsent: () -> Unit = {},
    onStartAudio: () -> Unit = {},
    onStopAudio: () -> Unit = {},
    onRetryAudioUpload: () -> Unit = {},
    onContactSupport: () -> Unit = {}
) {
    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text("Perjalanan ${uiState.orderNumber}".trim()) },
                navigationIcon = {
                    IconButton(onClick = onBackClick, modifier = Modifier.sizeIn(minWidth = 44.dp, minHeight = 44.dp)) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Kembali")
                    }
                }
            )
        }
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(TembusSpacing.Medium),
            verticalArrangement = Arrangement.spacedBy(TembusSpacing.Medium)
        ) {
            RideStageHeader(stage = uiState.stage, title = uiState.title, instruction = uiState.instruction)

            if (uiState.customerName.isNotBlank()) {
                PassengerCard(
                    name = uiState.customerName,
                    onContactPassenger = onContactSupport
                )
            }

            TripCard(
                pickupAddress = uiState.pickupAddress,
                destination = uiState.destinationArea,
                destinationIsAreaOnly = !(
                    uiState.stage == CourierStage.GOING_TO_PICKUP ||
                        uiState.stage == CourierStage.PICKUP_PIN_REQUIRED ||
                        uiState.stage == CourierStage.IN_TRANSIT ||
                        uiState.stage == CourierStage.DELIVERED
                    ),
                fareIdr = uiState.fareIdr
            )

            if (uiState.audioVisible) {
                RideAudioCard(
                    uiState = uiState,
                    onConsent = onAudioConsent,
                    onStart = onStartAudio,
                    onStop = onStopAudio,
                    onRetryUpload = onRetryAudioUpload
                )
            }

            if (uiState.stage == CourierStage.PICKUP_PIN_REQUIRED) {
                BoardingPinCard(
                    uiState = uiState,
                    onPinChange = onPinChange,
                    onSubmit = onSubmitPin
                )
            }

            if (uiState.pinLocked || uiState.stage == CourierStage.PICKUP_PIN_LOCKED) {
                LockedPinCard(onContactSupport = onContactSupport)
            }

            if (uiState.stage == CourierStage.DELIVERED && !uiState.ratingHandled) {
                PassengerRatingCard(
                    uiState = uiState,
                    onScore = onRatingScore,
                    onTagToggle = onRatingTagToggle,
                    onComment = onRatingComment,
                    onSubmit = onSubmitRating,
                    onSkip = onSkipRating
                )
            }

            Spacer(Modifier.height(TembusSpacing.Small))

            if (!uiState.pinLocked && uiState.nextActionType != CourierNextActionType.NONE) {
                NextActionButton(
                    label = uiState.nextActionLabel,
                    helper = uiState.nextActionHelper,
                    enabled = !uiState.pinSubmitting &&
                        uiState.nextActionType != CourierNextActionType.VERIFY_BOARDING_PIN &&
                        uiState.nextActionType != CourierNextActionType.CONTACT_SUPPORT,
                    onClick = {
                        when (uiState.nextActionType) {
                            CourierNextActionType.MARK_PICKUP_ARRIVED -> onArrived()
                            CourierNextActionType.COMPLETE_RIDE -> onCompleteRide()
                            // PIN and support are handled by their own cards above.
                            else -> Unit
                        }
                    }
                )
            }
        }
    }
}

@Composable
private fun RideStageHeader(stage: CourierStage, title: String, instruction: String) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(
            text = stageLabel(stage),
            color = MaterialTheme.colorScheme.primary,
            fontSize = 12.sp,
            fontWeight = FontWeight.SemiBold
        )
        Text(text = title, fontWeight = FontWeight.Bold, fontSize = 20.sp)
        if (instruction.isNotBlank()) {
            Text(
                text = instruction,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                fontSize = 13.sp
            )
        }
    }
}

@Composable
private fun PassengerCard(name: String, onContactPassenger: () -> Unit) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface)
    ) {
        Row(
            modifier = Modifier.padding(TembusSpacing.Medium).fillMaxWidth(),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                Text("Penumpang", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(name, fontWeight = FontWeight.Medium)
            }
            // Kontak ke penumpang HANYA lewat kanal in-app (chat dan panggilan di
            // aplikasi). Nomor telepon pribadi tidak pernah dikirim ke device
            // driver, sehingga dialer tidak lagi punya nomor untuk dibuka — dan
            // memang tidak boleh: menghubungi nomor pribadi dilarang.
            IconButton(
                onClick = onContactPassenger,
            ) {
                Icon(Icons.AutoMirrored.Filled.Chat, contentDescription = "Chat penumpang")
            }
        }
    }
}

@Composable
private fun TripCard(
    pickupAddress: String,
    destination: String,
    destinationIsAreaOnly: Boolean,
    fareIdr: Long
) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface)
    ) {
        Column(Modifier.padding(TembusSpacing.Medium), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                Icon(Icons.Filled.Place, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                Spacer(Modifier.width(8.dp))
                Column {
                    Text("Titik jemput", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(pickupAddress.ifBlank { "Sedang disinkronkan" }, fontWeight = FontWeight.Medium)
                }
            }
            HorizontalDivider()
            Row(verticalAlignment = Alignment.Top) {
                Icon(Icons.Filled.Flag, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                Spacer(Modifier.width(8.dp))
                Column {
                    Text(
                        if (destinationIsAreaOnly) "Area tujuan" else "Tujuan",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Text(destination.ifBlank { "Sedang disinkronkan" }, fontWeight = FontWeight.Medium)
                }
            }
            if (fareIdr > 0) {
                HorizontalDivider()
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("Perkiraan pendapatan", fontSize = 13.sp)
                    Text(formatRupiah(fareIdr), fontWeight = FontWeight.Bold)
                }
            }
        }
    }
}

@Composable
private fun BoardingPinCard(
    uiState: RideFlowUiState,
    onPinChange: (String) -> Unit,
    onSubmit: () -> Unit
) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant)
    ) {
        Column(Modifier.padding(TembusSpacing.Medium), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Filled.Lock, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("PIN naik", fontWeight = FontWeight.SemiBold)
            }
            Text(
                "Minta penumpang menyebutkan ${RideBoardingPinPolicy.PIN_LENGTH} angka PIN yang tampil di aplikasinya.",
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            OutlinedTextField(
                value = uiState.pinEntry,
                onValueChange = onPinChange,
                label = { Text("PIN ${RideBoardingPinPolicy.PIN_LENGTH} angka") },
                singleLine = true,
                isError = uiState.pinFailure != com.tembus.courier.domain.RideBoardingPinFailure.NONE,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword),
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp)
            )
            if (uiState.pinMessage.isNotBlank()) {
                Text(
                    text = uiState.pinMessage,
                    color = MaterialTheme.colorScheme.error,
                    fontSize = 12.sp
                )
            }
            Button(
                onClick = onSubmit,
                enabled = uiState.canSubmitPin,
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
                colors = TembusComponentDefaults.primaryButtonColors()
            ) {
                Text(if (uiState.pinSubmitting) "Memeriksa PIN…" else "Mulai Perjalanan")
            }
        }
    }
}

@Composable
private fun LockedPinCard(onContactSupport: () -> Unit) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer)
    ) {
        Column(Modifier.padding(TembusSpacing.Medium), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Filled.Lock, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("PIN terkunci", fontWeight = FontWeight.Bold)
            }
            Text(
                "Perjalanan belum bisa dimulai dari aplikasi. Hubungi operasional agar penumpang " +
                    "diverifikasi ulang. Jangan mencoba PIN lagi.",
                fontSize = 13.sp
            )
            Button(
                onClick = onContactSupport,
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp)
            ) {
                Text("Hubungi Operasional")
            }
        }
    }
}

/**
 * F8: perekaman audio dua pihak. Boleh atau tidaknya merekam diputuskan server
 * dan [RideAudioPolicy]; kartu ini hanya menampilkan status dan meneruskan niat
 * kurir. Indikator titik hanya tampil saat perekaman benar-benar aktif.
 */
@Composable
private fun RideAudioCard(
    uiState: RideFlowUiState,
    onConsent: () -> Unit,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onRetryUpload: () -> Unit
) {
    val audio = uiState.audio ?: return
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface)
    ) {
        Column(Modifier.padding(TembusSpacing.Medium), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Rekaman audio", fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                if (uiState.audioRecordingActive) {
                    Box(
                        modifier = Modifier
                            .size(10.dp)
                            .background(MaterialTheme.colorScheme.error, CircleShape)
                    )
                    Spacer(Modifier.width(6.dp))
                    Text(
                        "Merekam",
                        color = MaterialTheme.colorScheme.error,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
            }
            Text(
                "Rekaman hanya berjalan selama perjalanan, disimpan terenkripsi, dan dihapus " +
                    "otomatis dalam ${audio.retentionDays} hari bila tidak ada laporan insiden.",
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            ConsentRow(label = "Penumpang", consented = audio.customerConsented)
            ConsentRow(label = "Kurir", consented = uiState.audioConsentGiven)
            if (uiState.audioBusy || uiState.audioConsentSubmitting) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(8.dp))
                    Text(
                        "Memproses…",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
            when {
                !uiState.audioConsentGiven -> Button(
                    onClick = onConsent,
                    enabled = !uiState.audioConsentSubmitting,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(48.dp),
                    colors = TembusComponentDefaults.primaryButtonColors()
                ) {
                    Text("Setujui Rekaman")
                }

                uiState.audioRecordingActive -> Button(
                    onClick = onStop,
                    enabled = !uiState.audioBusy,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(48.dp),
                    colors = TembusComponentDefaults.primaryButtonColors()
                ) {
                    Text("Selesai dan Kirim Rekaman")
                }

                uiState.audioPendingUpload -> Button(
                    onClick = onRetryUpload,
                    enabled = !uiState.audioBusy,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(48.dp)
                ) {
                    Text("Unggah Ulang Rekaman")
                }

                uiState.canStartAudioRecording -> Button(
                    onClick = onStart,
                    enabled = !uiState.audioBusy,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(48.dp),
                    colors = TembusComponentDefaults.primaryButtonColors()
                ) {
                    Text("Mulai Merekam")
                }

                !RideAudioPolicy.stageAllowsRecording(uiState.stage) -> Text(
                    "Perekaman tersedia saat perjalanan berlangsung.",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )

                audio.dualConsentRequired && !audio.customerConsented -> Text(
                    "Menunggu persetujuan penumpang.",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
            uiState.audioError?.let { message ->
                Text(message, color = MaterialTheme.colorScheme.error, fontSize = 12.sp)
            }
        }
    }
}

@Composable
private fun ConsentRow(label: String, consented: Boolean) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp)
    ) {
        Box(
            modifier = Modifier
                .size(8.dp)
                .background(
                    if (consented) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.outline
                    },
                    CircleShape
                )
        )
        Text(
            "$label: ${if (consented) "sudah setuju" else "belum setuju"}",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
    }
}

/**
 * RH-017 poin 3: rating dua arah. The form itself is the way out of DELIVERED,
 * because the canonical state machine offers no further action on that stage.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PassengerRatingCard(
    uiState: RideFlowUiState,
    onScore: (Int) -> Unit,
    onTagToggle: (String) -> Unit,
    onComment: (String) -> Unit,
    onSubmit: () -> Unit,
    onSkip: () -> Unit
) {
    Card(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(TembusRadius.Card),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant)
    ) {
        Column(Modifier.padding(TembusSpacing.Medium), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("Nilai penumpang", fontWeight = FontWeight.SemiBold)
            Text(
                "Perjalanan sudah selesai. Penilaian membantu menjaga keamanan pengguna lain.",
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Row(horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                (1..5).forEach { value ->
                    IconButton(onClick = { onScore(value) }) {
                        Icon(
                            Icons.Filled.Star,
                            contentDescription = "$value bintang",
                            tint = if (value <= uiState.ratingScore) {
                                MaterialTheme.colorScheme.primary
                            } else {
                                MaterialTheme.colorScheme.onSurfaceVariant
                            }
                        )
                    }
                }
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                RidePassengerRatingPolicy.TAGS.forEach { tag ->
                    FilterChip(
                        selected = tag.code in uiState.ratingTags,
                        onClick = { onTagToggle(tag.code) },
                        label = { Text(tag.label) }
                    )
                }
            }
            OutlinedTextField(
                value = uiState.ratingComment,
                onValueChange = onComment,
                label = { Text("Komentar (opsional)") },
                minLines = 2,
                isError = uiState.ratingCommentError != null,
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp)
            )
            uiState.ratingCommentError?.let { message ->
                Text(message, color = MaterialTheme.colorScheme.error, fontSize = 12.sp)
            }
            Text(
                "Penilaian rendah ditinjau manual oleh tim operasional sebelum ada tindakan.",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Button(
                onClick = onSubmit,
                enabled = uiState.canSubmitRating,
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
                colors = TembusComponentDefaults.primaryButtonColors()
            ) {
                Text(if (uiState.ratingSubmitting) "Mengirim penilaian…" else "Kirim Penilaian")
            }
            TextButton(
                onClick = onSkip,
                enabled = !uiState.ratingSubmitting,
                modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp)
            ) {
                Text("Lewati")
            }
        }
    }
}

@Composable
private fun NextActionButton(
    label: String,
    helper: String,
    enabled: Boolean,
    onClick: () -> Unit
) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        if (helper.isNotBlank()) {
            Text(helper, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Button(
            onClick = onClick,
            enabled = enabled,
            modifier = Modifier.fillMaxWidth().heightIn(min = 44.dp),
            colors = TembusComponentDefaults.primaryButtonColors()
        ) {
            Text(label)
        }
    }
}

private fun stageLabel(stage: CourierStage): String = when (stage) {
    CourierStage.PENDING_OFFER -> "TAWARAN PERJALANAN"
    CourierStage.GOING_TO_PICKUP -> "MENUJU TITIK JEMPUT"
    CourierStage.PICKUP_PIN_REQUIRED -> "VERIFIKASI PENUMPANG"
    CourierStage.PICKUP_PIN_LOCKED -> "PIN TERKUNCI"
    CourierStage.IN_TRANSIT -> "DALAM PERJALANAN"
    CourierStage.DELIVERED -> "PERJALANAN SELESAI"
    CourierStage.CANCELLED -> "PERJALANAN DIBATALKAN"
    CourierStage.CANCEL_REQUESTED -> "PERMINTAAN PEMBATALAN"
    CourierStage.NEXT_TRIP_RESERVED -> "PERJALANAN BERIKUTNYA"
    else -> "PERJALANAN"
}

private fun formatRupiah(amount: Long): String {
    val digits = amount.toString()
    val grouped = digits.reversed().chunked(3).joinToString(".").reversed()
    return "Rp $grouped"
}
