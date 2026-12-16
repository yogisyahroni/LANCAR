package com.tembus.customer.ui.screens.ride

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.tembus.customer.ui.a11y.criticalAction
import com.tembus.customer.ui.localization.CustomerTextCatalog
import kotlinx.coroutines.delay

/**
 * RH-024 C5 (paket 06): mencari driver. Batas waktu, batal, dan kasus tidak
 * ada driver diambil dari kebijakan [RideFlowResolver]; server tetap
 * otoritatif untuk pembatalan `cancelled_no_driver`.
 */
@Composable
fun RideSearchingScreen(
    orderId: String,
    onBackClick: () -> Unit,
    onCancelConfirmed: (reasonId: String) -> Unit,
    onNoDriver: () -> Unit,
    stage: RideFlowResolver.RideStage = RideFlowResolver.RideStage.SEARCHING,
    cancellationTerms: RideCancellationPolicy.Terms? = null,
    cancelSubmitting: Boolean = false,
    cancelError: String? = null,
    isOnline: Boolean = true,
    modifier: Modifier = Modifier,
) {
    var searchStartedAt by remember(orderId) { mutableLongStateOf(System.currentTimeMillis()) }
    var timedOut by remember(orderId) { mutableStateOf(false) }
    var cancellationOpen by remember(orderId) { mutableStateOf(false) }

    LaunchedEffect(orderId) {
        while (!timedOut) {
            delay(1_000L)
            if (RideFlowResolver.searchTimedOut(searchStartedAt, System.currentTimeMillis())) {
                timedOut = true
            }
        }
    }
    LaunchedEffect(timedOut) {
        if (timedOut) onNoDriver()
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali dari pencarian driver"),
            ) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null) }
        }
        Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                CircularProgressIndicator()
                Spacer(Modifier.height(16.dp))
                Text(
                    text = CustomerTextCatalog.translate("Mencari driver terdekat"),
                    style = MaterialTheme.typography.titleMedium,
                    modifier = Modifier.semantics {
                        liveRegion = LiveRegionMode.Polite
                    },
                )
            }
        }
        OutlinedButton(
            onClick = { cancellationOpen = true },
            enabled = !cancelSubmitting,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Batalkan pencarian"),
        ) { Text(CustomerTextCatalog.translate("Batalkan pencarian")) }
    }

    // RH-025 C12: pembatalan butuh alasan dan menampilkan kebijakan biaya yang
    // berasal dari server; klien tidak menghitung biaya.
    if (cancellationOpen) {
        RideCancellationDialog(
            stage = stage,
            terms = cancellationTerms,
            submitting = cancelSubmitting,
            isOnline = isOnline,
            errorMessage = cancelError,
            onDismiss = { if (!cancelSubmitting) cancellationOpen = false },
            onConfirm = { reasonId -> onCancelConfirmed(reasonId) },
        )
    }
}

/**
 * RH-024 C6 (paket 06): "cek kendaraan" — data driver, plat, dan PIN naik.
 * PIN tampil besar dengan kontras tinggi dan tidak pernah masuk log.
 */
@Composable
fun DriverFoundScreen(
    orderId: String,
    driverName: String?,
    driverRating: Double?,
    vehiclePlate: String?,
    vehicleModel: String?,
    vehicleColor: String?,
    boardingPin: String?,
    etaMinutes: Int?,
    onBackClick: () -> Unit,
    onCallClick: () -> Unit,
    onChatClick: () -> Unit,
    onTripStarted: () -> Unit,
    onShareTripClick: () -> Unit = {},
    onCancelConfirmed: (reasonId: String) -> Unit = {},
    stage: RideFlowResolver.RideStage = RideFlowResolver.RideStage.WAITING_ARRIVAL,
    cancellationTerms: RideCancellationPolicy.Terms? = null,
    cancelSubmitting: Boolean = false,
    cancelError: String? = null,
    isOnline: Boolean = true,
    // F8: status rekaman dua pihak dari server. Null atau `enabled == false`
    // berarti kontrol tidak ditampilkan sama sekali.
    audio: com.tembus.customer.data.model.RideAudioStatusView? = null,
    audioConsentSubmitting: Boolean = false,
    audioConsentError: String? = null,
    onAudioConsentClick: () -> Unit = {},
    modifier: Modifier = Modifier,
) {
    var cancellationOpen by remember(orderId) { mutableStateOf(false) }
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali"),
            ) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null) }
            Text(
                text = CustomerTextCatalog.translate("Driver menuju lokasi"),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
        }

        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    text = driverName.orEmpty(),
                    style = MaterialTheme.typography.titleMedium,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.semantics {
                        contentDescription = driverName.orEmpty()
                    },
                )
                if (driverRating != null) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Filled.Star, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("%.1f".format(driverRating))
                    }
                }
                vehicleModel?.let {
                    Text(it, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                vehicleColor?.let {
                    Text(it, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                vehiclePlate?.let { plate ->
                    // Plat dibacakan per karakter (ux-spec C6).
                    Text(
                        text = plate,
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                        modifier = Modifier.semantics {
                            contentDescription = RideFlowResolver.plateAccessibilityLabel(plate)
                        },
                    )
                }
                etaMinutes?.let {
                    Text(
                        text = CustomerTextCatalog.translate("Driver tiba dalam $it menit"),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        boardingPin?.takeIf { it.isNotBlank() }?.let { pin ->
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        text = CustomerTextCatalog.translate("PIN naik"),
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = pin,
                        style = MaterialTheme.typography.displaySmall,
                        fontWeight = FontWeight.Bold,
                        modifier = Modifier.semantics {
                            contentDescription = CustomerTextCatalog.translate("PIN naik") + " " + pin.toCharArray().joinToString(" ")
                        },
                    )
                    Text(
                        text = CustomerTextCatalog.translate("Berikan ke driver saat naik. PIN berlaku untuk perjalanan ini."),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        // F8: perekaman audio dua pihak. Kontrol hanya muncul saat server
        // menyatakan fitur aktif; tanpa status server tidak ada yang ditampilkan.
        audio?.takeIf { it.enabled }?.let { status ->
            Card(Modifier.fillMaxWidth()) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = CustomerTextCatalog.translate("Perekaman audio perjalanan"),
                        fontWeight = FontWeight.Bold,
                    )
                    val recordingActive = status.recording?.status == "RECORDING"
                    if (recordingActive) {
                        Text(
                            text = CustomerTextCatalog.translate("Rekaman aktif"),
                            fontWeight = FontWeight.Bold,
                            color = MaterialTheme.colorScheme.error,
                            modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        )
                    }
                    Text(
                        text = CustomerTextCatalog.translate(
                            "Audio disimpan maksimal ${status.retentionDays} hari dan hanya dibuka jika ada laporan insiden.",
                        ),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    when {
                        // Saat rekaman berjalan, layar hanya menjadi indikator.
                        recordingActive -> Unit
                        status.customerConsented -> Text(
                            text = CustomerTextCatalog.translate("Persetujuanmu tercatat."),
                            style = MaterialTheme.typography.bodySmall,
                        )
                        else -> {
                            Text(
                                text = CustomerTextCatalog.translate(
                                    "Driver hanya dapat merekam setelah kamu dan driver menyetujui.",
                                ),
                                style = MaterialTheme.typography.bodySmall,
                            )
                            Button(
                                onClick = onAudioConsentClick,
                                enabled = !audioConsentSubmitting,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 48.dp)
                                    .criticalAction("Setujui perekaman audio perjalanan"),
                            ) {
                                Text(
                                    CustomerTextCatalog.translate(
                                        if (audioConsentSubmitting) "Menyimpan persetujuan" else "Setujui perekaman",
                                    ),
                                )
                            }
                            audioConsentError?.let {
                                Text(
                                    text = CustomerTextCatalog.translate("Gagal menyimpan persetujuan. Coba lagi."),
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.error,
                                )
                            }
                        }
                    }
                }
            }
        }

        Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            OutlinedButton(
                onClick = onCallClick,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 48.dp)
                    .criticalAction("Panggil driver"),
            ) { Text(CustomerTextCatalog.translate("Panggil")) }
            OutlinedButton(
                onClick = onChatClick,
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = 48.dp)
                    .criticalAction("Chat dengan driver"),
            ) { Text(CustomerTextCatalog.translate("Chat")) }
        }

        Button(
            onClick = onTripStarted,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Buka layar perjalanan"),
        ) { Text(CustomerTextCatalog.translate("Lihat perjalanan")) }

        // RH-025 C6/C17: bagikan perjalanan (tautan baca-saja dari server) dan
        // batalkan sebelum naik.
        OutlinedButton(
            onClick = onShareTripClick,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Bagikan perjalanan ke kontak tepercaya"),
        ) { Text(CustomerTextCatalog.translate("Bagikan perjalanan")) }

        TextButton(
            onClick = { cancellationOpen = true },
            enabled = !cancelSubmitting,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Batalkan perjalanan sebelum naik"),
        ) { Text(CustomerTextCatalog.translate("Batalkan perjalanan")) }
    }

    if (cancellationOpen) {
        RideCancellationDialog(
            stage = stage,
            terms = cancellationTerms,
            submitting = cancelSubmitting,
            isOnline = isOnline,
            errorMessage = cancelError,
            onDismiss = { if (!cancelSubmitting) cancellationOpen = false },
            onConfirm = { reasonId -> onCancelConfirmed(reasonId) },
        )
    }
}

/**
 * RH-024 C9 (paket 06): selesai — tarif final dari settlement (server), bukan
 * hasil hitungan klien, lalu lanjut ke rating dan tip yang sudah ada.
 */
@Composable
fun RideCompleteScreen(
    orderId: String,
    finalTotalIdr: Long?,
    // L6: struk terperinci dari server. Null berarti belum terbit, dan layar
    // menampilkan total saja — bukan mengarang perincian.
    receipt: com.tembus.customer.data.model.RideReceipt? = null,
    onBackClick: () -> Unit,
    onRateClick: () -> Unit,
    onTipClick: () -> Unit,
    onReportLostItemClick: () -> Unit = {},
    onGetHelpClick: () -> Unit = {},
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali dari layar selesai"),
            ) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null) }
            Text(
                text = CustomerTextCatalog.translate("Perjalanan selesai"),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
        }

        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(CustomerTextCatalog.translate("Struk"), fontWeight = FontWeight.Bold)
                Text(
                    text = finalTotalIdr?.let { formatRupiah(it) }
                        ?: CustomerTextCatalog.translate("Struk gagal dimuat"),
                    style = MaterialTheme.typography.headlineSmall,
                    fontWeight = FontWeight.Bold,
                    modifier = Modifier.semantics {
                        liveRegion = LiveRegionMode.Polite
                    },
                )

                // Perincian komponen. Angkanya dari server yang juga menulis
                // jurnalnya, jadi penumpang dapat mencocokkan struk dengan
                // pembukuannya.
                receipt?.let { r ->
                    if (r.transportFeeIdr > 0) {
                        RideReceiptLine(
                            label = CustomerTextCatalog.translate("Biaya jasa transportasi"),
                            amountIdr = r.transportFeeIdr,
                        )
                    }
                    if (r.applicationFeeIdr > 0) {
                        RideReceiptLine(
                            label = CustomerTextCatalog.translate("Biaya layanan aplikasi"),
                            amountIdr = r.applicationFeeIdr,
                        )
                    }
                    // F5: biaya tunggu yang benar-benar dibayar. Ditulis eksplisit
                    // beserta durasinya, karena penumpang membeli sejumlah menit.
                    if (r.waitingFeeIdr > 0 && r.waitingFeeCharged) {
                        RideReceiptLine(
                            label = if (r.waitingBlockMinutes > 0) {
                                CustomerTextCatalog.translate("Biaya tunggu") + " ${r.waitingBlockMinutes} menit"
                            } else {
                                CustomerTextCatalog.translate("Biaya tunggu")
                            },
                            amountIdr = r.waitingFeeIdr,
                        )
                    }
                    // F9: biaya jemput. Berbeda dari biaya tunggu — bila belum
                    // ditagih, dinyatakan apa adanya supaya penumpang tidak
                    // mengira ia sudah dibebani.
                    if (r.pickupFeeIdr > 0) {
                        RideReceiptLine(
                            label = CustomerTextCatalog.translate("Biaya jemput penumpang"),
                            amountIdr = r.pickupFeeIdr,
                            note = if (r.pickupFeeCharged) null else CustomerTextCatalog.translate("belum ditagihkan"),
                        )
                    }
                }
            }
        }

        Button(
            onClick = onRateClick,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Beri rating driver"),
        ) { Text(CustomerTextCatalog.translate("Bagaimana perjalananmu?")) }

        OutlinedButton(
            onClick = onTipClick,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Beri tip untuk driver"),
        ) { Text(CustomerTextCatalog.translate("Beri tip untuk driver")) }

        // RH-025 C9/C21: jalur bantuan setelah perjalanan — barang tertinggal
        // dan bantuan/dispute memakai jalur yang sudah ada, bukan alur baru.
        OutlinedButton(
            onClick = onReportLostItemClick,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Laporkan barang tertinggal di kendaraan"),
        ) { Text(CustomerTextCatalog.translate("Barang tertinggal")) }

        TextButton(
            onClick = onGetHelpClick,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Buka bantuan untuk perjalanan ini"),
        ) { Text(CustomerTextCatalog.translate("Butuh bantuan untuk perjalanan ini?")) }
    }
}

/**
 * RH-025 C20 (paket 06): kelola kontak darurat. Nomor lengkap hanya ada pada
 * sesi isian; layar hanya menampilkan `contact_hint` tersamaran.
 */
@Composable
fun RideEmergencyContactsScreen(
    onBackClick: () -> Unit,
    viewModel: RideEmergencyContactsViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    var nameInput by remember { mutableStateOf("") }
    var numberInput by remember { mutableStateOf("") }

    LaunchedEffect(Unit) { viewModel.load() }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali dari kontak darurat"),
            ) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null) }
            Text(
                text = CustomerTextCatalog.translate("Kontak darurat"),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
        }

        // RH-025 C20: penjelasan privasi singkat dan izin yang dipakai ride.
        // Izin diminta saat dibutuhkan (lokasi saat perjalanan, notifikasi
        // untuk status driver), bukan saat layar ini dibuka.
        Card(Modifier.fillMaxWidth()) {
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text(
                    text = CustomerTextCatalog.translate("Privasi dan izin"),
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    text = CustomerTextCatalog.translate(
                        "Nomor kontak darurat disimpan terenkripsi di server dan hanya ditampilkan tersamar. " +
                            "Nomor driver dan penumpang tidak pernah ditampilkan; panggilan dan chat memakai jalur tersamarkan."
                    ),
                    style = MaterialTheme.typography.bodySmall,
                )
                Text(
                    text = CustomerTextCatalog.translate("Izin yang dipakai saat perjalanan"),
                    style = MaterialTheme.typography.labelLarge,
                )
                RideSafetyToolkitPolicy.REQUIRED_PERMISSION_NOTES.forEach { note ->
                    Text(
                        text = "\u2022 " + CustomerTextCatalog.translate(note),
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
        }

        if (uiState.contacts.isEmpty()) {
            Text(CustomerTextCatalog.translate("Belum ada kontak darurat"))
        }
        uiState.contacts.forEach { contact ->
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(contact.displayName, fontWeight = FontWeight.Bold)
                    Text(
                        // Hanya hint tersamaran — nomor penuh tidak pernah
                        // ditampilkan ulang (ux-spec C20).
                        text = RideSafetyToolkitPolicy.displayableContactHint(contact.contactHint),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                TextButton(
                    onClick = { viewModel.revoke(contact.id) },
                    modifier = Modifier.criticalAction(CustomerTextCatalog.translate("Hapus kontak darurat") + " " + contact.displayName),
                ) { Text(CustomerTextCatalog.translate("Hapus")) }
            }
        }

        OutlinedTextField(
            value = nameInput,
            onValueChange = { nameInput = it },
            label = { Text(CustomerTextCatalog.translate("Nama kontak")) },
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
        )
        OutlinedTextField(
            value = numberInput,
            onValueChange = { numberInput = it.filter { ch -> ch.isDigit() || ch == '+' } },
            label = { Text(CustomerTextCatalog.translate("Nomor WhatsApp")) },
            keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                keyboardType = androidx.compose.ui.text.input.KeyboardType.Phone,
            ),
            modifier = Modifier.fillMaxWidth(),
            singleLine = true,
        )
        Button(
            onClick = {
                viewModel.add(nameInput, numberInput)
                nameInput = ""
                numberInput = ""
            },
            enabled = nameInput.isNotBlank() && numberInput.isNotBlank() && !uiState.saving,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Simpan kontak darurat"),
        ) {
            if (uiState.saving) {
                CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(8.dp))
            }
            Text(CustomerTextCatalog.translate("Simpan kontak"))
        }

        uiState.errorMessage?.let {
            Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Assertive })
        }
    }
}

/**
 * Satu baris perincian struk.
 *
 * `note` dipakai untuk menyatakan status biaya yang TIDAK sama: biaya jemput
 * yang belum ditagih harus terbaca sebagai keterangan, bukan sebagai tagihan.
 * Tanpa catatan itu, angka yang tampil akan disangka sudah dibebankan.
 */
@Composable
private fun RideReceiptLine(
    label: String,
    amountIdr: Long,
    note: String? = null,
) {
    Row(
        Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.bodyMedium)
            note?.let {
                Text(
                    it,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Text(formatRupiah(amountIdr), style = MaterialTheme.typography.bodyMedium)
    }
}
