package com.tembus.customer.ui.screens.ride

import androidx.compose.foundation.Image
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.filled.Search
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.tembus.customer.ui.a11y.criticalAction
import com.tembus.customer.ui.components.getTembusRideClassImageRes
import com.tembus.customer.ui.components.getTembusRideClassLabel
import com.tembus.customer.ui.components.getTembusRideClassSubtitle
import com.tembus.customer.ui.localization.CustomerTextCatalog

/**
 * RH-023 C1/C2 (paket 06): titik jemput dan tujuan ride. Alamat tersimpan dan
 * pemilih peta yang ada tetap dipakai di atas alur ini (rule 13: jangan
 * menduplikasi yang sudah ada).
 */
@Composable
fun RideHomeScreen(
    onBackClick: () -> Unit,
    onProceed: (pickupLat: Double, pickupLng: Double, pickupAddress: String, dropoffLat: Double, dropoffLng: Double, dropoffAddress: String) -> Unit,
    modifier: Modifier = Modifier,
    viewModel: RideBookingViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()

    // RH-023 C3: begitu server mengembalikan kelas untuk rute ini, layar
    // pilih kelas dibuka. Tanpa ini tombol "Cari layanan" hanya memuat kelas
    // di layar yang sama dan pengguna tidak pernah melihat tarif
    // (ditemukan 2026-12-08).
    LaunchedEffect(uiState.state) {
        if (uiState.state == RideBookingPolicy.BookingState.CLASS_SELECT) {
            val pickup = uiState.pickup ?: return@LaunchedEffect
            val dropoff = uiState.dropoff ?: return@LaunchedEffect
            onProceed(pickup.lat, pickup.lng, pickup.address, dropoff.lat, dropoff.lng, dropoff.address)
        }
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali dari pemesanan ride"),
            ) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null)
            }
            Text(
                text = CustomerTextCatalog.translate("Pesan ride"),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
        }

        RideLocationFields(
            pickupQuery = uiState.pickupQuery,
            dropoffQuery = uiState.dropoffQuery,
            pickupResolved = uiState.pickup,
            dropoffResolved = uiState.dropoff,
            pickupSearching = uiState.pickupSearching,
            dropoffSearching = uiState.dropoffSearching,
            locationError = uiState.locationError,
            onPickupQueryChange = viewModel::onPickupQueryChange,
            onDropoffQueryChange = viewModel::onDropoffQueryChange,
            onResolvePickup = { viewModel.resolveLocation(forPickup = true) },
            onResolveDropoff = { viewModel.resolveLocation(forPickup = false) },
            onConfirm = { pickup, dropoff -> viewModel.setLocations(pickup, dropoff) },
        )

        when (uiState.state) {
            RideBookingPolicy.BookingState.NO_CLASSES -> Text(
                text = CustomerTextCatalog.translate("Tidak ada layanan untuk rute ini"),
                color = MaterialTheme.colorScheme.error,
            )
            else -> Unit
        }

        Spacer(Modifier.height(24.dp))
    }
}

@Composable
private fun RideLocationFields(
    pickupQuery: String,
    dropoffQuery: String,
    pickupResolved: RideBookingViewModel.RideLocation?,
    dropoffResolved: RideBookingViewModel.RideLocation?,
    pickupSearching: Boolean,
    dropoffSearching: Boolean,
    locationError: String?,
    onPickupQueryChange: (String) -> Unit,
    onDropoffQueryChange: (String) -> Unit,
    onResolvePickup: () -> Unit,
    onResolveDropoff: () -> Unit,
    onConfirm: (RideBookingViewModel.RideLocation, RideBookingViewModel.RideLocation) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        RideLocationField(
            query = pickupQuery,
            label = CustomerTextCatalog.translate("Titik jemput"),
            resolved = pickupResolved,
            searching = pickupSearching,
            onQueryChange = onPickupQueryChange,
            onResolve = onResolvePickup,
        )
        RideLocationField(
            query = dropoffQuery,
            label = CustomerTextCatalog.translate("Mau ke mana?"),
            resolved = dropoffResolved,
            searching = dropoffSearching,
            onQueryChange = onDropoffQueryChange,
            onResolve = onResolveDropoff,
        )
        if (locationError != null) {
            Text(
                text = CustomerTextCatalog.translate("Alamat tidak ditemukan. Coba tulis lebih lengkap."),
                color = MaterialTheme.colorScheme.error,
                style = MaterialTheme.typography.bodySmall,
            )
        }
        Button(
            onClick = {
                val pickup = pickupResolved ?: return@Button
                val dropoff = dropoffResolved ?: return@Button
                onConfirm(pickup, dropoff)
            },
            // Klien tidak pernah menghitung harga maupun mengarang koordinat:
            // kedua titik harus sudah punya koordinat hasil geocode server.
            enabled = pickupResolved != null && dropoffResolved != null,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Lanjut pilih kelas ride"),
        ) {
            Text(CustomerTextCatalog.translate("Cari layanan"))
        }
    }
}

@Composable
private fun RideLocationField(
    query: String,
    label: String,
    resolved: RideBookingViewModel.RideLocation?,
    searching: Boolean,
    onQueryChange: (String) -> Unit,
    onResolve: () -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        OutlinedTextField(
            value = query,
            onValueChange = onQueryChange,
            label = { Text(label) },
            modifier = Modifier
                .fillMaxWidth()
                .semantics { contentDescription = label },
            singleLine = true,
            trailingIcon = {
                if (searching) {
                    CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                } else {
                    IconButton(
                        onClick = onResolve,
                        modifier = Modifier.criticalAction("Cari $label"),
                    ) {
                        Icon(Icons.Default.Search, contentDescription = CustomerTextCatalog.translate("Cari $label"))
                    }
                }
            },
        )
        Text(
            text = if (resolved != null) {
                CustomerTextCatalog.translate("Koordinat siap")
            } else {
                CustomerTextCatalog.translate("Cari alamat lalu pilih hasilnya")
            },
            style = MaterialTheme.typography.bodySmall,
            color = if (resolved != null) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/**
 * RH-023 C3 (paket 06): kartu kelas per kelas dari quote server. Hanya kelas
 * yang aktif untuk zona itu yang masuk daftar (server memutuskan).
 */
@Composable
fun RideClassSelectScreen(
    onBackClick: () -> Unit,
    onClassSelected: (serviceClass: String) -> Unit,
    modifier: Modifier = Modifier,
    viewModel: RideBookingViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali memilih titik jemput"),
            ) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null) }
            Text(
                text = CustomerTextCatalog.translate("Pilih layanan"),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
        }

        when (uiState.state) {
            RideBookingPolicy.BookingState.LOADING_CLASSES, RideBookingPolicy.BookingState.LOADING_QUOTE -> Box(
                Modifier.fillMaxWidth().height(120.dp),
                contentAlignment = Alignment.Center,
            ) { CircularProgressIndicator() }
            RideBookingPolicy.BookingState.NO_CLASSES -> Text(
                text = CustomerTextCatalog.translate("Tidak ada layanan untuk rute ini"),
                color = MaterialTheme.colorScheme.error,
            )
            else -> uiState.classes.forEach { option ->
                Card(
                    onClick = {
                        viewModel.selectClass(option)
                        onClassSelected(option.serviceClass)
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 48.dp)
                        .criticalAction("Pilih layanan ${option.serviceClass}"),
                    colors = CardDefaults.cardColors(
                        containerColor = if (uiState.selectedClass?.serviceClass == option.serviceClass) {
                            MaterialTheme.colorScheme.secondaryContainer
                        } else {
                            MaterialTheme.colorScheme.surface
                        },
                    ),
                ) {
                    Row(
                        modifier = Modifier.padding(16.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        val displayName = getTembusRideClassLabel(option.serviceClass)
                        val subtitle = getTembusRideClassSubtitle(option.serviceClass)
                        Image(
                            painter = painterResource(getTembusRideClassImageRes(option.serviceClass)),
                            contentDescription = displayName,
                            modifier = Modifier.size(48.dp),
                        )
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(
                                text = displayName,
                                style = MaterialTheme.typography.titleMedium,
                                fontWeight = FontWeight.Bold,
                            )
                            subtitle?.let { desc ->
                                Text(
                                    text = desc,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            uiState.quote?.let { quote ->
                                if (uiState.selectedClass?.serviceClass == option.serviceClass) {
                                    Text(
                                        text = formatRupiah(quote.totalPriceIdr),
                                        style = MaterialTheme.typography.titleMedium,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

/** RH-023 C4 (paket 06): konfirmasi tarif transparan + tombol pesan. */
@Composable
fun RideConfirmScreen(
    isOnline: Boolean,
    onBackClick: () -> Unit,
    onBooked: (orderId: String) -> Unit,
    modifier: Modifier = Modifier,
    viewModel: RideBookingViewModel = hiltViewModel(),
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val gate = RideBookingPolicy.evaluateConfirmGate(
        state = uiState.state,
        isOnline = isOnline,
        inRideGeofence = uiState.inRideGeofence,
        quote = uiState.quote,
        nowMillis = System.currentTimeMillis(),
    )

    androidx.compose.runtime.LaunchedEffect(uiState.createdOrderId) {
        val orderId = viewModel.consumeCreatedOrderId()
        if (!orderId.isNullOrBlank()) onBooked(orderId)
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier.criticalAction("Kembali dari konfirmasi"),
            ) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null) }
            Text(
                text = CustomerTextCatalog.translate("Konfirmasi pesanan"),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
            )
        }

        // Rincian tarif transparan: base + distance (tanpa label yang
        // menyesatkan). Klien tidak menghitung; hanya menampilkan komponen
        // server.
        val quote = uiState.quote
        if (quote != null) {
            FareLine(CustomerTextCatalog.translate("Tarif dasar"), quote.basePriceIdr)
            FareLine(CustomerTextCatalog.translate("Tarif jarak"), quote.distanceFeeIdr)
            if (quote.discountIdr > 0) {
                FareLine(CustomerTextCatalog.translate("Diskon"), -quote.discountIdr)
            }
            androidx.compose.material3.HorizontalDivider()
            FareLine(CustomerTextCatalog.translate("Total"), quote.totalPriceIdr, bold = true)
        }

        uiState.errorMessage?.let { message ->
            Text(
                text = CustomerTextCatalog.translate("Tarif tidak dapat dihitung"),
                color = MaterialTheme.colorScheme.error,
            )
        }

        // F6: memesan untuk orang lain.
        //
        // Opsional dan MATI secara default: pemesanan untuk diri sendiri tidak
        // boleh berubah sedikit pun. Blok ini hanya muncul setelah pengguna
        // menyatakan perjalanan ini untuk pihak lain.
        RideBookForOtherSection(viewModel = viewModel, uiState = uiState)

        Button(
            onClick = viewModel::confirmBooking,
            enabled = gate.enabled,
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .criticalAction("Pesan sekarang"),
        ) {
            if (uiState.state == RideBookingPolicy.BookingState.SUBMITTING) {
                CircularProgressIndicator(Modifier.width(20.dp).height(20.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(10.dp))
            }
            Text(CustomerTextCatalog.translate("Pesan sekarang"))
        }

        gate.disabledReason?.let { reason ->
            Text(
                text = when (reason) {
                    "offline" -> CustomerTextCatalog.translate("Kamu sedang offline")
                    "outside_ride_geofence" -> CustomerTextCatalog.translate("Di luar zona layanan ride")
                    "quote_expired" -> CustomerTextCatalog.translate("Tarif kedaluwarsa, muat ulang")
                    "payment_failed" -> CustomerTextCatalog.translate("Pembayaran gagal")
                    else -> CustomerTextCatalog.translate("Tidak dapat memesan sekarang")
                },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun FareLine(label: String, amountIdr: Long, bold: Boolean = false) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
        Text(label, fontWeight = if (bold) FontWeight.Bold else FontWeight.Normal)
        Text(
            formatRupiah(amountIdr),
            fontWeight = if (bold) FontWeight.Bold else FontWeight.Normal,
        )
    }
}

/**
 * F6: bagian "untuk orang lain" pada layar konfirmasi.
 *
 * Kenapa MATI secara default: mayoritas perjalanan adalah untuk diri sendiri, dan
 * formulir yang selalu terbuka akan menambah tiga field yang harus dilewati setiap
 * kali memesan. Yang tidak boleh terjadi justru sebaliknya — data penumpang
 * tertinggal dari pesanan sebelumnya lalu terkirim atas nama orang yang salah.
 * Karena itu memilih "diri sendiri" mengosongkan field-nya di ViewModel.
 *
 * Nomor telepon diisi di sini tetapi TIDAK PERNAH diteruskan ke driver: kontak
 * hanya lewat chat dan telepon in-app. Nomor dipakai server untuk identitas dan
 * pemberitahuan, bukan sebagai kanal kontak.
 */
@Composable
private fun RideBookForOtherSection(
    viewModel: RideBookingViewModel,
    uiState: RideBookingViewModel.UiState,
) {
    // Pilihan hubungan. "self" adalah keadaan awal dan tidak membuka formulir.
    val relationships = listOf(
        "self" to "Diri sendiri",
        "family" to "Keluarga",
        "friend" to "Teman",
        "colleague" to "Rekan kerja",
        "other" to "Orang lain",
    )

    Text(
        text = CustomerTextCatalog.translate("Perjalanan ini untuk siapa?"),
        fontWeight = FontWeight.Bold,
    )
    Row(
        Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        relationships.forEach { (value, label) ->
            FilterChip(
                selected = (uiState.passengerRelationship ?: "self") == value,
                onClick = {
                    viewModel.onPassengerRelationshipChange(if (value == "self") null else value)
                },
                label = { Text(CustomerTextCatalog.translate(label)) },
            )
        }
    }

    // Formulir hanya muncul untuk pihak lain.
    if (uiState.passengerRelationship == null || uiState.passengerRelationship == "self") {
        return
    }

    OutlinedTextField(
        value = uiState.passengerName,
        onValueChange = viewModel::onPassengerNameChange,
        label = { Text(CustomerTextCatalog.translate("Nama penumpang")) },
        supportingText = {
            Text(CustomerTextCatalog.translate("Nama ini yang dilihat driver saat menjemput."))
        },
        singleLine = true,
        modifier = Modifier.fillMaxWidth(),
    )
    OutlinedTextField(
        value = uiState.passengerPhone,
        onValueChange = viewModel::onPassengerPhoneChange,
        label = { Text(CustomerTextCatalog.translate("Nomor telepon penumpang")) },
        // Driver TIDAK menghubungi nomor ini: kontak hanya lewat chat dan telepon
        // in-app. Nomor dipakai server untuk identitas dan pemberitahuan.
        supportingText = {
            Text(CustomerTextCatalog.translate("Tidak dibagikan ke driver. Kontak hanya lewat chat dan telepon di aplikasi."))
        },
        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
            keyboardType = androidx.compose.ui.text.input.KeyboardType.Phone,
        ),
        singleLine = true,
        modifier = Modifier.fillMaxWidth(),
    )

    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Checkbox(
            checked = uiState.passengerConsent,
            onCheckedChange = viewModel::onPassengerConsentChange,
        )
        Column(Modifier.weight(1f)) {
            Text(
                text = CustomerTextCatalog.translate("Penumpang sudah tahu namanya dibagikan ke driver"),
                style = MaterialTheme.typography.bodyMedium,
            )
            Text(
                text = CustomerTextCatalog.translate("Penumpang tidak membuka aplikasi, jadi hanya kamu yang bisa memastikan."),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

internal fun formatRupiah(amountIdr: Long): String = "Rp%1\$d".format(amountIdr)
