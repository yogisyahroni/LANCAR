package com.tembus.customer.ui.screens.ride

import android.Manifest
import android.content.pm.PackageManager
import android.location.Geocoder
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SwapVert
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
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.google.android.gms.location.LocationServices
import com.tembus.customer.ui.a11y.criticalAction
import com.tembus.customer.ui.components.getTembusRideClassImageRes
import com.tembus.customer.ui.components.getTembusRideClassLabel
import com.tembus.customer.ui.components.getTembusRideClassSubtitle
import com.tembus.customer.ui.components.maps.LatLng
import com.tembus.customer.ui.components.maps.RuntimeMapMarker
import com.tembus.customer.ui.components.maps.RuntimeMapRenderer
import com.tembus.customer.ui.designsystem.motionDurationMillis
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

    val context = LocalContext.current
    // Titik jemput mengikuti lokasi perangkat bila izin sudah ada; tanpa izin
    // pengguna tetap bisa mengetik alamat sendiri.
    LaunchedEffect(Unit) {
        val fine = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED
        val coarse = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED
        if (!fine && !coarse) return@LaunchedEffect
        runCatching {
            LocationServices.getFusedLocationProviderClient(context)
                .lastLocation
                .addOnSuccessListener { loc ->
                    if (loc != null) {
                        val geocoder = Geocoder(context, java.util.Locale("id", "ID"))
                        @Suppress("DEPRECATION")
                        val resolved = runCatching { geocoder.getFromLocation(loc.latitude, loc.longitude, 1)?.firstOrNull()?.getAddressLine(0) }.getOrNull()
                        viewModel.setPickupFromDevice(
                            loc.latitude,
                            loc.longitude,
                            resolved?.takeIf { it.isNotBlank() } ?: "Lokasi saat ini",
                        )
                    }
                }
        }
    }

    val bothResolved = uiState.pickup != null && uiState.dropoff != null
    val loadingClasses = uiState.state == RideBookingPolicy.BookingState.LOADING_CLASSES

    Column(modifier = modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp)
                .padding(top = 8.dp, bottom = 20.dp),
            verticalArrangement = Arrangement.spacedBy(20.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(
                    onClick = onBackClick,
                    modifier = Modifier.criticalAction("Kembali dari pemesanan ride"),
                ) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = null)
                }
                Column(Modifier.padding(start = 4.dp)) {
                    Text(
                        text = CustomerTextCatalog.translate("Pesan ride"),
                        style = MaterialTheme.typography.titleLarge,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        text = CustomerTextCatalog.translate("Tentukan titik jemput dan tujuan"),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            // Peta ringkas: titik jemput dan tujuan yang sudah punya koordinat.
            // Tanpa titik, renderer menampilkan fallback yang jujur.
            val mapPoints = buildList {
                uiState.pickup?.let { add(RuntimeMapMarker("pickup", LatLng(it.lat, it.lng), it.address)) }
                uiState.dropoff?.let { add(RuntimeMapMarker("dropoff", LatLng(it.lat, it.lng), it.address)) }
            }
            RuntimeMapRenderer(
                providerConfig = uiState.mapsProviderConfig,
                markers = mapPoints,
                routePoints = emptyList(),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(200.dp)
                    .clip(RoundedCornerShape(16.dp)),
                followLocation = mapPoints.firstOrNull()?.position,
                fallbackTitle = CustomerTextCatalog.translate("Peta belum siap"),
                fallbackMessage = CustomerTextCatalog.translate("Isi alamat untuk melihat titik di peta."),
            )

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
                onSwap = viewModel::swapLocations,
            )

            // Preferensi kendaraan: menyaring kelas layanan di layar berikutnya.
            // Dua chip dengan target 48dp; menekan chip aktif mengembalikan ke semua.
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf("Motor", "Mobil").forEach { vehicle ->
                    FilterChip(
                        selected = uiState.preferredVehicle == vehicle,
                        onClick = {
                            viewModel.onPreferredVehicleChange(
                                if (uiState.preferredVehicle == vehicle) null else vehicle,
                            )
                        },
                        label = { Text(CustomerTextCatalog.translate(vehicle)) },
                        modifier = Modifier.heightIn(min = 48.dp),
                    )
                }
            }

            when (uiState.state) {
                RideBookingPolicy.BookingState.NO_CLASSES -> Text(
                    text = CustomerTextCatalog.translate("Tidak ada layanan untuk rute ini"),
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodyMedium,
                )
                else -> Unit
            }
        }

        RideSearchAction(
            enabled = bothResolved,
            loading = loadingClasses,
            onSearch = {
                val pickup = uiState.pickup
                val dropoff = uiState.dropoff
                if (pickup != null && dropoff != null) viewModel.setLocations(pickup, dropoff)
            },
        )
    }
}

/** CTA sticky di zona jempol: satu aksi utama, state jelas saat memuat. */
@Composable
private fun RideSearchAction(
    enabled: Boolean,
    loading: Boolean,
    onSearch: () -> Unit,
) {
    Surface(
        color = MaterialTheme.colorScheme.surface,
        shadowElevation = 8.dp,
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 12.dp),
        ) {
            Button(
                onClick = onSearch,
                enabled = enabled && !loading,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 52.dp)
                    .criticalAction("Lanjut pilih kelas ride"),
            ) {
                if (loading) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(18.dp),
                        strokeWidth = 2.dp,
                        color = MaterialTheme.colorScheme.onPrimary,
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(CustomerTextCatalog.translate("Mencari layanan…"))
                } else {
                    Text(CustomerTextCatalog.translate("Cari layanan"))
                }
            }
        }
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
    onSwap: () -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        RideLocationField(
            query = pickupQuery,
            label = CustomerTextCatalog.translate("Titik jemput"),
            resolved = pickupResolved,
            searching = pickupSearching,
            isError = locationError != null,
            markerColor = MaterialTheme.colorScheme.primary,
            markerShape = CircleShape,
            onQueryChange = onPickupQueryChange,
            onResolve = onResolvePickup,
            onClear = { onPickupQueryChange("") },
        )
        TextButton(
            onClick = onSwap,
            enabled = pickupQuery.isNotBlank() || dropoffQuery.isNotBlank(),
            modifier = Modifier
                .align(Alignment.End)
                .heightIn(min = 48.dp)
                .criticalAction("Tukar titik jemput dan tujuan"),
        ) {
            Icon(Icons.Default.SwapVert, contentDescription = null, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(6.dp))
            Text(CustomerTextCatalog.translate("Tukar"))
        }
        RideLocationField(
            query = dropoffQuery,
            label = CustomerTextCatalog.translate("Mau ke mana?"),
            resolved = dropoffResolved,
            searching = dropoffSearching,
            isError = locationError != null,
            markerColor = MaterialTheme.colorScheme.tertiary,
            markerShape = RoundedCornerShape(2.dp),
            onQueryChange = onDropoffQueryChange,
            onResolve = onResolveDropoff,
            onClear = { onDropoffQueryChange("") },
        )
        if (locationError != null) {
            Text(
                text = CustomerTextCatalog.translate("Alamat tidak ditemukan. Coba tulis lebih lengkap."),
                color = MaterialTheme.colorScheme.error,
                style = MaterialTheme.typography.bodySmall,
            )
        } else {
            Text(
                text = CustomerTextCatalog.translate("Tarif dihitung server setelah kedua titik terisi"),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun RideLocationField(
    query: String,
    label: String,
    resolved: RideBookingViewModel.RideLocation?,
    searching: Boolean,
    isError: Boolean,
    markerColor: Color,
    markerShape: androidx.compose.ui.graphics.Shape,
    onQueryChange: (String) -> Unit,
    onResolve: () -> Unit,
    onClear: () -> Unit,
) {
    OutlinedTextField(
        value = query,
        onValueChange = onQueryChange,
        label = { Text(label) },
        modifier = Modifier
            .fillMaxWidth()
            .semantics { contentDescription = label },
        singleLine = true,
        isError = isError,
        leadingIcon = {
            Box(
                modifier = Modifier
                    .size(10.dp)
                    .clip(markerShape)
                    .background(markerColor),
            )
        },
        supportingText = {
            Text(
                text = resolved?.address
                    ?: CustomerTextCatalog.translate("Cari alamat lalu pilih hasilnya"),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        },
        trailingIcon = {
            when {
                searching -> CircularProgressIndicator(modifier = Modifier.size(20.dp), strokeWidth = 2.dp)
                resolved != null -> IconButton(
                    onClick = onClear,
                    modifier = Modifier.criticalAction("Hapus $label"),
                ) {
                    Icon(Icons.Default.Close, contentDescription = CustomerTextCatalog.translate("Hapus $label"))
                }
                else -> IconButton(
                    onClick = onResolve,
                    modifier = Modifier.criticalAction("Cari $label"),
                ) {
                    Icon(Icons.Default.Search, contentDescription = CustomerTextCatalog.translate("Cari $label"))
                }
            }
        },
    )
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
    // Preferensi kendaraan dari Home menyaring kelas; bila tidak ada yang cocok
    // (mis. zona hanya punya satu jenis), daftar penuh tetap ditampilkan.
    val visibleClasses = uiState.preferredVehicle?.let { vehicle ->
        uiState.classes.filter { it.vehicleType.equals(vehicle, ignoreCase = true) }
            .ifEmpty { uiState.classes }
    } ?: uiState.classes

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
            RideBookingPolicy.BookingState.NO_CLASSES -> Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant),
            ) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = CustomerTextCatalog.translate("Tidak ada layanan untuk rute ini"),
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        text = CustomerTextCatalog.translate("Coba ubah titik jemput atau tujuan, lalu muat ulang."),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    TextButton(onClick = { viewModel.loadClasses() }) {
                        Text(CustomerTextCatalog.translate("Muat ulang layanan"))
                    }
                }
            }
            else -> visibleClasses.forEach { option ->
                val selected = uiState.selectedClass?.serviceClass == option.serviceClass
                val vehicleLabel = when (option.vehicleType.trim().uppercase()) {
                    "MOTOR" -> "Motor"
                    "CAR", "MOBIL" -> "Mobil"
                    else -> option.vehicleType.trim().ifBlank { "Kendaraan" }
                }
                // Motion Spec: perubahan state kartu memakai crossfade singkat
                // dan tetap 0 ms saat pengguna mematikan animasi.
                val containerColor by animateColorAsState(
                    targetValue = if (selected) MaterialTheme.colorScheme.secondaryContainer else MaterialTheme.colorScheme.surface,
                    animationSpec = tween(motionDurationMillis(180)),
                    label = "ride-class-container",
                )
                val borderColor by animateColorAsState(
                    targetValue = if (selected) MaterialTheme.colorScheme.primary else Color.Transparent,
                    animationSpec = tween(motionDurationMillis(180)),
                    label = "ride-class-border",
                )
                Card(
                    onClick = {
                        viewModel.selectClass(option)
                        onClassSelected(option.serviceClass)
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 48.dp)
                        .criticalAction("Pilih layanan ${option.serviceClass}"),
                    border = BorderStroke(2.dp, borderColor),
                    colors = CardDefaults.cardColors(containerColor = containerColor),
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
                            modifier = Modifier.size(64.dp),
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
                            Text(
                                text = vehicleLabel,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            AnimatedVisibility(
                                visible = selected && uiState.quote != null,
                                enter = fadeIn(tween(motionDurationMillis(180))) +
                                    expandVertically(tween(motionDurationMillis(180))),
                            ) {
                                uiState.quote?.let { quote ->
                                    Text(
                                        text = formatRupiah(quote.totalPriceIdr),
                                        style = MaterialTheme.typography.titleMedium,
                                        fontWeight = FontWeight.Bold,
                                    )
                                }
                            }
                        }
                        if (selected) {
                            Icon(
                                Icons.Default.CheckCircle,
                                contentDescription = CustomerTextCatalog.translate("Dipilih"),
                                tint = MaterialTheme.colorScheme.primary,
                            )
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

        // Ringkasan rute dan kelas: apa yang dipesan, sebelum tarif.
        val pickup = uiState.pickup
        val dropoff = uiState.dropoff
        if (pickup != null && dropoff != null) {
            Card(
                modifier = Modifier.fillMaxWidth(),
                colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
            ) {
                Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.size(10.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary))
                        Spacer(Modifier.width(10.dp))
                        Text(pickup.address, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(Modifier.size(10.dp).clip(RoundedCornerShape(2.dp)).background(MaterialTheme.colorScheme.tertiary))
                        Spacer(Modifier.width(10.dp))
                        Text(dropoff.address, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    }
                    uiState.selectedClass?.let { cls ->
                        Text(
                            text = getTembusRideClassLabel(cls.serviceClass),
                            style = MaterialTheme.typography.labelLarge,
                            fontWeight = FontWeight.Bold,
                        )
                    }
                }
            }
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

        // L14 / Pasal 6 huruf g: kebutuhan khusus penumpang.
        //
        // Ditempatkan di layar konfirmasi, bukan disembunyikan di pengaturan akun:
        // kebutuhan ini berlaku untuk PERJALANAN INI, dan penumpang yang butuh
        // kursi roda tidak akan mencarinya di menu lain sebelum memesan.
        //
        // Memilih kebutuhan tidak meminta tarif ulang — harga tidak bergantung
        // padanya — sehingga daftar ini aman ditekan bolak-balik.
        AccessibilityNeedSelector(
            selected = uiState.accessibilityNeeds,
            onToggle = viewModel::toggleAccessibilityNeed,
        )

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

// AccessibilityNeedSelector menampilkan kebutuhan khusus penumpang (L14).
//
// Katalog kode dan labelnya sengaja ditulis di klien HANYA sebagai tampilan:
// server tetap memvalidasi terhadap katalog tertutupnya sendiri, dan kode yang
// tidak dikenal ditolak. Menyalin label ke sini tidak berbahaya karena label bukan
// aturan; yang berbahaya adalah mengarang kode yang tidak ada di server.
//
// Setiap tombol memakai tinggi minimum 44dp sesuai standar aksesibilitas repo.
// Kebutuhan khusus dipilih justru oleh orang yang paling terdampak bila target
// sentuhnya terlalu kecil.
private data class AccessibilityNeedOption(val code: String, val label: String)

private val accessibilityNeedOptions = listOf(
    AccessibilityNeedOption("wheelchair_ramp", "Butuh ruang kursi roda"),
    AccessibilityNeedOption("child_seat", "Butuh kursi anak"),
    AccessibilityNeedOption("service_animal", "Membawa hewan pendamping"),
    AccessibilityNeedOption("hearing_support", "Butuh komunikasi tulis"),
)

@Composable
internal fun AccessibilityNeedSelector(
    selected: Set<String>,
    onToggle: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text = CustomerTextCatalog.translate("Kebutuhan khusus (opsional)"),
            style = MaterialTheme.typography.labelLarge,
            fontWeight = FontWeight.Bold,
        )
        Text(
            text = CustomerTextCatalog.translate(
                "Sampaikan bila kamu membutuhkannya. Pengemudi melihat ini sebelum menerima pesanan.",
            ),
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        accessibilityNeedOptions.forEach { option ->
            val isSelected = option.code in selected
            androidx.compose.material3.OutlinedButton(
                onClick = { onToggle(option.code) },
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 44.dp)
                    // Status terpilih disampaikan lewat semantik, bukan hanya warna
                    // border: pembaca layar tidak melihat border, dan penanda yang
                    // hanya berupa warna membuat "sudah dipilih" tak terbedakan dari
                    // "belum" bagi sebagian pengguna.
                    .semantics {
                        this.selected = isSelected
                        contentDescription = if (isSelected) {
                            CustomerTextCatalog.translate("${option.label}, dipilih")
                        } else {
                            option.label
                        }
                    },
                border = androidx.compose.foundation.BorderStroke(
                    1.dp,
                    if (isSelected) MaterialTheme.colorScheme.primary
                    else MaterialTheme.colorScheme.outline,
                ),
            ) {
                Text(
                    text = option.label,
                    fontWeight = if (isSelected) FontWeight.Bold else FontWeight.Normal,
                )
            }
        }
    }
}
