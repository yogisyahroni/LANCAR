package com.tembus.customer.ui.screens.tracking

import android.content.Intent
import android.graphics.Bitmap
import androidx.compose.material3.MaterialTheme
import android.graphics.BitmapFactory
import android.graphics.Canvas
import androidx.annotation.DrawableRes
import androidx.core.content.ContextCompat
import coil.compose.AsyncImage
import coil.request.ImageRequest
import androidx.compose.ui.platform.LocalContext
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.ChatBubbleOutline
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.RadioButtonUnchecked
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.TrendingUp
import androidx.compose.material3.*
import com.tembus.customer.ui.localization.CustomerText as Text
import com.tembus.customer.ui.localization.CustomerTextCatalog
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.*
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.tembus.customer.ui.components.SosHoldButton
import com.tembus.customer.ui.components.maps.CameraUpdateFactory
import com.tembus.customer.ui.components.maps.BitmapDescriptorFactory
import com.tembus.customer.ui.components.maps.CameraPosition
import com.tembus.customer.ui.components.maps.LatLng
import com.tembus.customer.ui.components.maps.*
import com.tembus.customer.BuildConfig
import com.tembus.customer.R
import com.tembus.customer.data.model.OrderTrackingDetail
import androidx.compose.runtime.saveable.rememberSaveable
import com.tembus.customer.ui.components.maps.RuntimeMapMarker
import com.tembus.customer.ui.components.maps.RuntimeMapRenderer
import com.tembus.customer.ui.theme.Accent
import com.tembus.customer.ui.theme.Primary
import com.tembus.customer.ui.theme.TembusRadius
import com.tembus.customer.ui.screens.detail.OrderActionPolicy
import com.tembus.customer.ui.a11y.criticalAction
import com.tembus.customer.ui.screens.ride.RideSafetyToolkitPolicy
import com.tembus.customer.ui.screens.rating.CourierRatingDialog
import com.tembus.customer.ui.screens.rating.CourierRatingViewModel
import com.tembus.customer.ui.screens.rating.MerchantRatingDialog
import com.tembus.customer.ui.screens.rating.MerchantRatingViewModel
import androidx.hilt.navigation.compose.hiltViewModel
import com.tembus.customer.ui.screens.tip.TipDialog
import com.tembus.customer.ui.screens.tip.TipViewModel
import androidx.compose.material.icons.filled.VolunteerActivism
import com.tembus.customer.util.CustomerNetworkRecoveryBanner
import com.tembus.customer.util.rememberNetworkAvailable

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TrackingScreen(
    orderId: String,
    viewModel: TrackingViewModel,
    onBackClick: () -> Unit,
    onChatClick: (String, String?) -> Unit,
    onCallClick: (String, String?) -> Unit,
    // UX-PAY-2: order pending_payment yang dibuka lewat tracking tetap punya
    // jalur bayar — tanpa ini user terjebak melihat peta tanpa aksi.
    onPayClick: () -> Unit = {},
    onServiceTrackingRedirect: (String, String?, String?) -> Unit = { _, _, _ -> },
    ratingViewModel: CourierRatingViewModel = hiltViewModel(),
    merchantRatingViewModel: MerchantRatingViewModel = hiltViewModel(),
    tipViewModel: TipViewModel = hiltViewModel()
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val ratingState by ratingViewModel.uiState.collectAsStateWithLifecycle()
    val merchantRatingState by merchantRatingViewModel.uiState.collectAsStateWithLifecycle()
    val tipState by tipViewModel.uiState.collectAsStateWithLifecycle()
    val isOnline by rememberNetworkAvailable()
    val context = LocalContext.current
    var wasOffline by remember(orderId) { mutableStateOf(false) }
    var safetyCenterOpen by remember(orderId) { mutableStateOf(false) }
    var sosConfirmationOpen by remember(orderId) { mutableStateOf(false) }
    var safetyNote by remember(orderId) { mutableStateOf("") }
    var serviceRedirected by rememberSaveable(orderId) { mutableStateOf(false) }

    // Tracking lifecycle management
    DisposableEffect(orderId) {
        viewModel.startTracking(orderId)
        tipViewModel.checkTipStatus(orderId)
        onDispose {
            viewModel.stopTracking()
        }
    }

    LaunchedEffect(isOnline) {
        if (!isOnline) {
            wasOffline = true
        } else if (wasOffline) {
            wasOffline = false
            // Polling continues while online; immediately reconcile after a
            // network transition so a stale map is not the only visible state.
            viewModel.refresh(orderId)
        }
    }

    // Deep links and legacy notifications may still open the generic tracking
    // route. Once the authoritative order detail arrives, hand off to the
    // service-specific destination so aggregator/roadside never remain on a
    // parcel courier screen.
    LaunchedEffect(uiState.detail?.order?.id) {
        val order = uiState.detail?.order ?: return@LaunchedEffect
        val category = order.serviceCategory.orEmpty().lowercase()
        val subtype = order.serviceSubType.orEmpty().lowercase()
        val isServiceSpecific = category == "aggregator" ||
            subtype.contains("aggregator") ||
            category.contains("towing") || subtype.contains("towing") || subtype.contains("derek") ||
            category.contains("tambal") || category.contains("ban") ||
            subtype.contains("tambal") || subtype.contains("ban") || subtype.contains("tire")
        if (isServiceSpecific && !serviceRedirected) {
            serviceRedirected = true
            onServiceTrackingRedirect(order.id, order.serviceCategory, order.serviceSubType)
        }
    }

    // Tampilkan dialog rating otomatis ketika order DELIVERED dan belum di-rating
    // courierRating == null berarti customer belum memberikan penilaian
    LaunchedEffect(uiState.detail?.order?.status, uiState.detail?.order?.courierRating) {
        val order = uiState.detail?.order
        if (order != null &&
            order.status.lowercase() == "delivered" &&
            order.courierRating == null &&
            ratingState.pendingReminders.isEmpty() &&
            !ratingState.isSubmitted
        ) {
            ratingViewModel.prepareFromTrackingOrder(
                orderId = orderId,
                orderNumber = order.orderNumber ?: "",
                courierName = order.courierName ?: "",
                courierPhotoUrl = order.courierPhotoUrl ?: "",
                courierPlate = order.courierPlate ?: ""
            )
        }
    }

    // FOOD-BIKE-060: merchant rating hanya dibuka setelah alur rating kurir selesai.
    var lastCourierReminderCount by remember(orderId) { mutableStateOf(0) }
    var openMerchantRating by remember(orderId) { mutableStateOf(false) }

    LaunchedEffect(ratingState.pendingReminders.size, ratingState.isSubmitted) {
        val currentReminderCount = ratingState.pendingReminders.size
        if (ratingState.isSubmitted) {
            openMerchantRating = true
        } else if (lastCourierReminderCount > 0 && currentReminderCount == 0) {
            openMerchantRating = true
        }
        lastCourierReminderCount = currentReminderCount
    }

    LaunchedEffect(openMerchantRating, uiState.detail?.order?.merchantId) {
        val order = uiState.detail?.order
        if (openMerchantRating &&
            order != null &&
            !order.merchantId.isNullOrBlank() &&
            !merchantRatingState.showDialog &&
            !merchantRatingState.isSubmitted
        ) {
            merchantRatingViewModel.prepare(
                orderId = orderId,
                orderNumber = order.orderNumber ?: "",
                merchantName = order.merchantName ?: "Merchant"
            )
            openMerchantRating = false
        }
    }

    val mapMarkers = remember(
        uiState.pickupLocation,
        uiState.dropoffLocation,
        uiState.courierLocation,
        uiState.detail?.order?.courierName,
    ) {
        buildList {
            uiState.pickupLocation?.let { location ->
                add(RuntimeMapMarker("pickup", location, "Lokasi penjemputan", uiState.detail?.order?.pickupAddress))
            }
            uiState.dropoffLocation?.let { location ->
                add(RuntimeMapMarker("dropoff", location, "Tujuan pengantaran", uiState.detail?.order?.dropoffAddress))
            }
            uiState.courierLocation?.let { location ->
                val order = uiState.detail?.order
                val categoryText = "${order?.serviceCategory.orEmpty()} ${order?.serviceSubType.orEmpty()} ${order?.courierVehicle.orEmpty()}".lowercase()
                val driverKind = when {
                    categoryText.contains("towing") -> com.tembus.customer.ui.components.maps.RuntimeMapMarkerKind.DRIVER_TOWING
                    categoryText.contains("car") || categoryText.contains("mobil") -> com.tembus.customer.ui.components.maps.RuntimeMapMarkerKind.DRIVER_CAR
                    else -> com.tembus.customer.ui.components.maps.RuntimeMapMarkerKind.DRIVER_MOTOR
                }
                add(
                    RuntimeMapMarker(
                        id = "courier",
                        position = location,
                        title = order?.courierName ?: "Kurir Anda",
                        snippet = "Posisi diperbarui otomatis",
                        kind = driverKind,
                    )
                )
            }
        }
    }

    PullToRefreshBox(
        isRefreshing = uiState.isLoading && uiState.courierLocation != null,
        onRefresh = { viewModel.refresh(orderId) },
        modifier = Modifier.fillMaxSize()
    ) {
    Box(modifier = Modifier.fillMaxSize()) {
        
        // LAYER 1: MAP VIEW
        val mapProps = remember { MapProperties(isMyLocationEnabled = true) }
        val mapUi = remember { 
            MapUiSettings(
                zoomControlsEnabled = false,
                myLocationButtonEnabled = false,
                compassEnabled = true
            )
        }
        
        RuntimeMapRenderer(
            providerConfig = uiState.mapsProviderConfig,
            markers = mapMarkers,
            routePoints = uiState.routePoints,
            followLocation = uiState.courierLocation ?: uiState.pickupLocation,
            mapProperties = mapProps,
            mapUiSettings = mapUi,
            routeColor = Primary,
            fallbackTitle = "Tracking tetap aktif",
            fallbackMessage = "Posisi kurir dan ETA tetap diperbarui otomatis.",
            modifier = Modifier.fillMaxSize()
        )

        // LAYER 1.5: TOP SCRIM (UIUX-2026-007)
        // Ikon status-bar putih tak terbaca di atas tile peta yang terang (R-25).
        // Scrim gradien hitam→transparan setinggi area status + tombol kembali.
        Box(
            modifier = Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .height(140.dp)
                .background(
                    Brush.verticalGradient(
                        colors = listOf(
                            Color.Black.copy(alpha = 0.35f),
                            Color.Transparent
                        )
                    )
                )
        )

        // LAYER 2: TOP NAVIGATION OVERLAY
        SafeAreaWrapper {
            IconButton(
                onClick = onBackClick,
                modifier = Modifier
                    .padding(20.dp)
                    .size(48.dp)
                    .criticalAction("Kembali dari tracking")
                    .clip(CircleShape)
                    .shadow(10.dp, CircleShape)
                    .background(MaterialTheme.colorScheme.surface)
            ) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                    contentDescription = CustomerTextCatalog.translate("Kembali"),
                    tint = MaterialTheme.colorScheme.onSurface
                )
            }
        }

        // Keep connectivity state visible while the active-order map remains
        // usable from its last known snapshot. Reconnection is reconciled by
        // the effect above and retry remains explicitly user-triggerable.
        CustomerNetworkRecoveryBanner(
            isOnline = isOnline,
            isSlow = isOnline && uiState.staleTrackingReason != null,
            isRetrying = uiState.isLoading,
            onRetry = { viewModel.refresh(orderId) },
            modifier = Modifier
                .align(Alignment.TopCenter)
                .padding(top = 88.dp),
        )

        // RH-011/RH-025: banner peringatan keselamatan ride (deviasi rute /
        // berhenti terlalu lama / tidak bergerak). Muncul hanya saat perjalanan
        // berjalan, alert terbaru menang, dan didebounce 5 menit per jenis
        // (kebijakan murni di RideSafetyUiPolicy, dites unit).
        val rideAlerts = remember(uiState.detail?.safetyAlerts) {
            uiState.detail?.safetyAlerts.orEmpty().mapNotNull { item ->
                val at = item.createdAt ?: return@mapNotNull null
                val millis = runCatching {
                    java.time.Instant.parse(at).toEpochMilli()
                }.getOrNull() ?: return@mapNotNull null
                RideSafetyUiPolicy.SafetyAlert(
                    kind = item.kind,
                    detailKm = item.detailKm,
                    detailMin = item.detailMin,
                    createdAtMillis = millis,
                )
            }
        }
        var safetyAlertShownAtPerKind by remember(orderId) {
            mutableStateOf(emptyMap<String, Long>())
        }
        val activeSafetyAlert = RideSafetyUiPolicy.selectSafetyAlertBanner(
            serviceCategory = uiState.detail?.order?.serviceCategory,
            status = uiState.detail?.order?.status,
            alerts = rideAlerts,
            nowMillis = System.currentTimeMillis(),
            lastShownAtMillisPerKind = safetyAlertShownAtPerKind,
        )
        if (activeSafetyAlert != null) {
            LaunchedEffect(activeSafetyAlert.kind, activeSafetyAlert.createdAtMillis) {
                safetyAlertShownAtPerKind = safetyAlertShownAtPerKind +
                    (activeSafetyAlert.kind to System.currentTimeMillis())
            }
            Card(
                modifier = Modifier
                    .align(Alignment.TopCenter)
                    .padding(top = 140.dp, start = 20.dp, end = 20.dp)
                    .fillMaxWidth()
                    .criticalAction("Peringatan keselamatan perjalanan"),
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.errorContainer,
                ),
            ) {
                Row(
                    modifier = Modifier.padding(14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(
                        imageVector = Icons.Filled.Warning,
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.onErrorContainer,
                    )
                    Spacer(Modifier.width(10.dp))
                    Text(
                        text = RideSafetyUiPolicy.alertBannerMessage(activeSafetyAlert),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onErrorContainer,
                    )
                }
            }
        }

        // UX-PAY-2: kartu pembayaran tertunda — selalu di bawah peta bila
        // order masih pending_payment. PIN naik dan kartu ini tidak pernah
        // tampil bersamaan (status berbeda).
        if (OrderActionPolicy.canResumePayment(uiState.detail?.order?.status.orEmpty())) {
            Card(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = 32.dp, start = 20.dp, end = 20.dp)
                    .criticalAction("Lanjutkan pembayaran pesanan"),
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.surface,
                ),
            ) {
                Column(modifier = Modifier.padding(16.dp)) {
                    Text(
                        text = "Pesanan menunggu pembayaran",
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                    )
                    Text(
                        text = "Selesaikan pembayaran agar pesanan diteruskan ke kurir.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(10.dp))
                    Button(
                        onClick = onPayClick,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(52.dp)
                            .criticalAction("Lanjutkan pembayaran"),
                        shape = RoundedCornerShape(TembusRadius.Button),
                    ) {
                        Text("Lanjutkan Pembayaran", fontWeight = FontWeight.Bold)
                    }
                }
            }
        }

        // RH-011: kartu PIN naik — hanya untuk order ride pada status
        // driver_arrived; PIN menghilang dari layar begitu perjalanan mulai.
        val visibleBoardingPIN = RideSafetyUiPolicy.visibleBoardingPIN(
            serviceCategory = uiState.detail?.order?.serviceCategory,
            status = uiState.detail?.order?.status,
            boardingPin = uiState.detail?.order?.boardingPin,
        )
        if (visibleBoardingPIN) {
            Card(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = 32.dp, start = 20.dp, end = 20.dp)
                    .criticalAction("Tampilkan kode PIN naik"),
                colors = CardDefaults.cardColors(
                    containerColor = MaterialTheme.colorScheme.surface,
                ),
            ) {
                Column(modifier = Modifier.padding(16.dp)) {
                    Text(
                        text = "PIN naik",
                        style = MaterialTheme.typography.labelLarge,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Text(
                        text = uiState.detail?.order?.boardingPin.orEmpty(),
                        style = MaterialTheme.typography.headlineMedium,
                        fontWeight = FontWeight.Bold,
                        letterSpacing = 6.sp,
                    )
                    Text(
                        text = "Berikan ke driver saat naik. PIN berlaku untuk perjalanan ini.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        // LAYER 3: LOADING OVERLAY
        if (uiState.isLoading && uiState.courierLocation == null) {
            Text(
                text = "Memuat posisi kurir...",
                modifier = Modifier.align(Alignment.Center),
                color = Primary,
                fontWeight = FontWeight.Bold
            )
        }

        // LAYER 3.5: Safety Center remains reachable from the active tracking surface.
        if (uiState.detail != null) {
            FloatingActionButton(
                onClick = { safetyCenterOpen = true },
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 88.dp, end = 20.dp)
                    .size(52.dp)
                    .criticalAction("Buka Safety Center"),
                containerColor = MaterialTheme.colorScheme.errorContainer,
                contentColor = MaterialTheme.colorScheme.onErrorContainer
            ) {
                Icon(Icons.Filled.Warning, contentDescription = "Buka Safety Center")
            }
        }

        if (safetyCenterOpen) {
            AlertDialog(
                onDismissRequest = { if (!uiState.safetyActionPending) safetyCenterOpen = false },
                title = { Text("Safety Center") },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                        Text("Tetap tersedia selama order aktif. Laporan safety membuat insiden terpisah dan tidak mengubah status order secara diam-diam.")
                        Text(
                            uiState.safetyCenter?.policy?.sos?.consequence
                                ?: "Memuat konsekuensi tindakan darurat…",
                            style = MaterialTheme.typography.bodySmall
                        )
                        OutlinedTextField(
                            value = safetyNote,
                            onValueChange = { safetyNote = it.take(500) },
                            label = { Text("Jelaskan situasi") },
                            placeholder = { Text("Contoh: lokasi pickup terasa tidak aman") },
                            modifier = Modifier.fillMaxWidth(),
                            enabled = !uiState.safetyActionPending,
                            minLines = 2
                        )
                        if (!uiState.safetyMessage.isNullOrBlank()) {
                            Text(uiState.safetyMessage.orEmpty(), style = MaterialTheme.typography.bodySmall)
                        }
                        Text(
                            "Bagikan status order ke kontak tepercaya. Link hanya menampilkan data minimum dan tidak memberi akses untuk mengubah order.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                },
                confirmButton = {
                    Column(horizontalAlignment = Alignment.End) {
                        OutlinedButton(
                            onClick = {
                                val shareUrl = uiState.safetyShareUrl
                                if (shareUrl.isNullOrBlank()) {
                                    viewModel.createSafetyShare(orderId)
                                } else {
                                    val shareIntent = Intent(Intent.ACTION_SEND).apply {
                                        type = "text/plain"
                                        putExtra(Intent.EXTRA_TEXT, "Status order TEMBUS: $shareUrl")
                                    }
                                    runCatching {
                                        context.startActivity(Intent.createChooser(shareIntent, "Bagikan status order"))
                                    }.onFailure {
                                        // Keep the link in the state; a missing share target
                                        // must not turn a successfully-created token into a fake failure.
                                    }
                                }
                            },
                            enabled = !uiState.safetyActionPending,
                            modifier = Modifier
                                .heightIn(min = 48.dp)
                                .criticalAction("Bagikan status order"),
                        ) { Text(if (uiState.safetyShareUrl.isNullOrBlank()) "Buat link status" else "Bagikan link status") }
                        if (uiState.safetyShareTokenId != null) {
                            TextButton(
                                onClick = viewModel::revokeSafetyShare,
                                enabled = !uiState.safetyActionPending,
                            ) { Text("Cabut link") }
                        }
                        OutlinedButton(
                            onClick = { viewModel.reportSafety(orderId, safetyNote) },
                            enabled = !uiState.safetyActionPending && safetyNote.isNotBlank(),
                            modifier = Modifier
                                .heightIn(min = 48.dp)
                                .criticalAction("Kirim laporan isu keselamatan")
                        ) { Text("Laporkan isu") }
                        // RH-025 C19: tombol SOS wajib tekan-tahan 3 detik.
                        // Tekan-tahan memicu haptic dan langsung membuka dialog
                        // konfirmasi; pengiriman tetap butuh konfirmasi eksplisit.
                        SosHoldButton(
                            enabled = !uiState.safetyActionPending,
                            onArmed = { sosConfirmationOpen = true },
                        )
                        val sosAnnouncement = RideSafetyToolkitPolicy
                            .sosDeliveryAnnouncement(uiState.safetySosState)
                        if (sosAnnouncement != null) {
                            Text(
                                text = sosAnnouncement,
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.semantics {
                                    liveRegion = LiveRegionMode.Assertive
                                },
                            )
                        }
                        // Tutup tinggal di kolom yang sama. Sebagai dismissButton dia
                        // bertabrakan dengan kolom aksi yang tinggi pada AlertDialog.
                        TextButton(
                            onClick = { safetyCenterOpen = false },
                            enabled = !uiState.safetyActionPending,
                        ) { Text("Tutup") }
                    }
                },
            )
        }

        if (sosConfirmationOpen) {
            AlertDialog(
                onDismissRequest = { sosConfirmationOpen = false },
                title = { Text("Konfirmasi SOS") },
                text = { Text("SOS akan membuat insiden CRITICAL dan mengirimkannya ke jalur eskalasi market. Jika vendor belum tersedia, aplikasi hanya mencatat insiden dan menampilkan instruksi darurat yang disetujui (tidak ada respons yang dijanjikan).") },
                confirmButton = {
                    Button(
                        onClick = { sosConfirmationOpen = false; viewModel.triggerSafetySos(orderId) },
                        modifier = Modifier
                            .heightIn(min = 48.dp)
                            .criticalAction("Kirim SOS setelah konfirmasi"),
                        colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                    ) { Text("Kirim SOS") }
                },
                dismissButton = { TextButton(onClick = { sosConfirmationOpen = false }) { Text("Batal") } }
            )
        }

        // LAYER 4: LIVE STATUS PANEL
        // UIUX-2026-006: kartu status wajib ada meski lokasi live kurir belum
        // tersedia (mis. GPS kurir basi) — status order, stage, ETA snapshot,
        // dan alasan basi tetap memberi konteks. Tanpa ini hanya ada peta kosong.
        AnimatedVisibility(
            visible = uiState.courierLocation != null || uiState.detail?.order != null,
            enter = slideInVertically(initialOffsetY = { it }) + fadeIn(),
            modifier = Modifier.align(Alignment.BottomCenter)
        ) {
            CourierStatusCard(
                eta = uiState.eta ?: "Menghitung...",
                detail = uiState.detail,
                staleTrackingReason = uiState.staleTrackingReason,
                lastLiveTrackingAt = uiState.lastLiveTrackingAt,
                // UX-TRK-1: hint kurir diam lama + CTA bantuan di kartu yang sama.
                stallHint = CourierStallPolicy.stallHint(
                    hasCourierLocation = uiState.courierLocation != null,
                    positionChangedAtMs = uiState.courierPositionChangedAtMs,
                    nowMs = System.currentTimeMillis(),
                ),
                onCallClick = {
                    onCallClick(orderId, uiState.detail?.order?.courierName)
                },
                onChatClick = {
                    // Seamless navigation into real-time full duplex chat screen passing the courier metadata
                    onChatClick(
                        orderId,
                        uiState.detail?.order?.courierName
                    )
                },
                hasUnreadMessage = uiState.hasUnreadMessage,
                // FB-077: tip — tampil saat kurir sudah ditugaskan, status eligible, belum di-tip
                canTip = !tipState.tipped &&
                    uiState.detail?.order?.courierName != null &&
                    (uiState.detail?.order?.status?.lowercase() in tipEligibleCustomerStatuses),
                onTipClick = {
                    val order = uiState.detail?.order
                    tipViewModel.prepare(
                        orderId = orderId,
                        orderNumber = order?.orderNumber ?: "",
                        courierName = order?.courierName ?: ""
                    )
                },
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 24.dp)
            )
        }

        // LAYER 5: SEARCH TIMEOUT RETRY SHEET
        // S2-CUSTOMER-03: Muncul saat order cancelled karena no_driver_found
        val showSearchTimeout = uiState.detail?.order?.status?.lowercase() in setOf("cancelled", "failed")
            && uiState.detail?.order?.courierName == null
        if (showSearchTimeout && uiState.courierLocation == null) {
            SearchTimeoutSheet(
                orderId = orderId,
                viewModel = viewModel,
                modifier = Modifier.align(Alignment.BottomCenter).padding(16.dp)
            )
        }

        // LAYER 6: RATING DIALOG
        // Muncul otomatis saat order DELIVERED. Customer bisa skip (Ingatkan Nanti).
        // Jika ada pending reminders atau baru saja di-prepare dari tracking, tampilkan dialog.
        val showRatingDialog = ratingState.pendingReminders.isNotEmpty()
        if (showRatingDialog) {
            CourierRatingDialog(
                courierName = ratingState.courierName,
                courierPhotoUrl = ratingState.courierPhotoUrl,
                courierPlate = ratingState.courierPlate,
                orderNumber = ratingState.orderNumber,
                isSubmitting = ratingState.isSubmitting,
                isSubmitted = ratingState.isSubmitted,
                errorMessage = ratingState.error,
                onSubmit = { rating, comment ->
                    val currentOrderId = ratingState.pendingReminders
                        .getOrNull(ratingState.currentReminderIndex)?.orderId ?: orderId
                    ratingViewModel.submitRating(currentOrderId, rating, comment)
                },
                onDismiss = { ratingViewModel.dismissCurrentReminder() },
                onDismissError = { ratingViewModel.clearError() }
            )
        }

        // FOOD-BIKE-060: dialog rating merchant (muncul setelah rating kurir selesai)
        // UX-RATE-1: urutan pasca-order deterministik — kurir → merchant → tip;
        // dialog berikutnya menunggu dialog sebelumnya tertutup agar tidak bertumpuk.
        if (merchantRatingState.showDialog && !showRatingDialog) {
            MerchantRatingDialog(
                merchantName = merchantRatingState.merchantName,
                orderNumber = merchantRatingState.orderNumber,
                isSubmitting = merchantRatingState.isSubmitting,
                isSubmitted = merchantRatingState.isSubmitted,
                errorMessage = merchantRatingState.error,
                onSubmit = { rating, comment ->
                    merchantRatingViewModel.submitRating(rating, comment)
                },
                onDismiss = { merchantRatingViewModel.dismiss() },
                onDismissError = { merchantRatingViewModel.clearError() }
            )
        }

        // FB-077: dialog tip kurir (semua service)
        // UX-RATE-1: tip selalu paling akhir dalam urutan dialog pasca-order.
        if (tipState.showDialog && !showRatingDialog && !merchantRatingState.showDialog) {
            TipDialog(
                courierName = tipState.courierName,
                orderNumber = tipState.orderNumber,
                isSubmitting = tipState.isSubmitting,
                isSubmitted = tipState.isSubmitted,
                errorMessage = tipState.error,
                onSubmit = { amount -> tipViewModel.submitTip(amount) },
                onDismiss = { tipViewModel.dismiss() },
                onDismissError = { tipViewModel.clearError() }
            )
        }
    }
    }
}

// FB-077: status order customer yang masih bisa di-tip
// (selaras dengan eligible statuses di backend tip_service.go)
