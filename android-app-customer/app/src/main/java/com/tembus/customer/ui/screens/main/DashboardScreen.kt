package com.tembus.customer.ui.screens.main

import android.Manifest
import android.app.Activity
import android.location.Geocoder
import android.os.Build
import android.content.pm.PackageManager
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.animation.ExperimentalSharedTransitionApi
import androidx.compose.animation.SharedTransitionLayout
import androidx.compose.animation.SharedTransitionScope
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material.icons.filled.ChatBubbleOutline
import androidx.compose.material.icons.filled.History
import androidx.compose.material.icons.filled.LocalShipping
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Restaurant
import androidx.compose.material.icons.filled.Store
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.AccountBalanceWallet
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowUpward
import androidx.compose.material.icons.filled.ChatBubble
import androidx.compose.material.icons.filled.MoreHoriz
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Navigation
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.DirectionsCar
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.foundation.border
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import com.tembus.customer.ui.localization.CustomerText as Text
import com.tembus.customer.ui.components.TembusServiceIcons
import com.tembus.customer.ui.designsystem.TembusBottomNavigation
import com.tembus.customer.ui.designsystem.TembusNavigationItem
import com.tembus.customer.ui.designsystem.TembusPhoneBarIcons
import com.tembus.customer.ui.designsystem.motionDurationMillis
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import androidx.hilt.navigation.compose.hiltViewModel
import com.google.accompanist.permissions.ExperimentalPermissionsApi
import com.google.accompanist.permissions.isGranted
import com.google.accompanist.permissions.rememberPermissionState
import com.google.android.gms.location.LocationServices
import com.google.android.gms.location.Priority
import com.tembus.customer.R
import com.tembus.customer.BuildConfig
import com.tembus.customer.data.model.Order
import com.tembus.customer.data.config.ExperienceBannerEvent
import com.tembus.customer.featureflag.FeatureFlagManager
import com.tembus.customer.ui.screens.ride.RideAvailabilityPolicy
import com.tembus.customer.ui.experience.DynamicHomeRenderer
import com.tembus.customer.ui.navigation.RemoteDeepLinkResolver
import com.tembus.customer.ui.navigation.RemoteDeepLinkTarget
import com.tembus.customer.ui.theme.Accent
import com.tembus.customer.ui.theme.AccentLight
import com.tembus.customer.ui.theme.Background
import com.tembus.customer.ui.theme.CustomerHeroEnd
import com.tembus.customer.ui.theme.CustomerHeroStart
import com.tembus.customer.ui.theme.Error
import com.tembus.customer.ui.theme.Outline
import com.tembus.customer.ui.theme.OrangeCta
import com.tembus.customer.ui.theme.Primary
import com.tembus.customer.ui.theme.PrimaryDark
import com.tembus.customer.ui.theme.PrimaryLight
import com.tembus.customer.ui.theme.Secondary
import com.tembus.customer.ui.theme.SecondaryLight
import com.tembus.customer.ui.theme.Success
import com.tembus.customer.ui.theme.TembusRadius
import com.tembus.customer.ui.theme.LocalCustomerThemeController
import com.tembus.customer.util.CustomerNetworkRecoveryBanner
import com.tembus.customer.util.rememberNetworkAvailable
import kotlinx.coroutines.delay

internal val Ink @Composable get() = MaterialTheme.colorScheme.onSurface
internal val Muted @Composable get() = MaterialTheme.colorScheme.onSurfaceVariant
internal val LcGreen @Composable get() = MaterialTheme.colorScheme.primary
internal val LcGreenDark @Composable get() = MaterialTheme.colorScheme.onPrimaryContainer
internal val SoftGreen @Composable get() = MaterialTheme.colorScheme.primaryContainer
internal val SoftBlue @Composable get() = MaterialTheme.colorScheme.secondaryContainer
internal val SoftOrange @Composable get() = MaterialTheme.colorScheme.tertiaryContainer
internal val SurfaceLine @Composable get() = MaterialTheme.colorScheme.outline

@Composable
private fun HomeStatusBarIcons() {
    val view = LocalView.current
    val darkTheme = LocalCustomerThemeController.current.isDarkTheme
    if (!view.isInEditMode) {
        SideEffect {
            val window = (view.context as? Activity)?.window ?: return@SideEffect
            WindowCompat.getInsetsController(window, view).isAppearanceLightStatusBars = !darkTheme
        }
    }
}

@OptIn(ExperimentalPermissionsApi::class, ExperimentalMaterial3Api::class, ExperimentalSharedTransitionApi::class)
@Composable
fun DashboardScreen(
    viewModel: DashboardViewModel = hiltViewModel(),
    onNotificationsClick: () -> Unit = {},
    onBookingClick: (String?) -> Unit = {},
    onTrackingClick: (Order) -> Unit = {},
    onChatClick: (String) -> Unit = {},
    onHistoryClick: () -> Unit = {},
    onBusinessClick: () -> Unit = {},
    onProfileClick: () -> Unit = {},
    onHomeClick: () -> Unit = {},
    onFoodClick: () -> Unit = {},
    onIncomingClick: () -> Unit = {},
    onSearchClick: () -> Unit = {},
    onMerchantClick: (String) -> Unit = {},
    onRemoteAction: (RemoteDeepLinkTarget) -> Unit = {},
    onWalletTopUpClick: () -> Unit = {},
    onVoucherClick: () -> Unit = {},
    // RH-022 (paket 06): entri ride di grid layanan. Pemanggil yang tidak
    // menyediakan handler tetap aman karena grid hanya dirender saat
    // RideAvailabilityPolicy menyatakan eligible.
    onRideClick: () -> Unit = {},
) {
    HomeStatusBarIcons()

    val context = LocalContext.current
    val customerName by viewModel.customerName.collectAsState()
    val activeOrders by viewModel.activeOrders.collectAsState()
    val recentCompletedOrder by viewModel.recentCompletedOrder.collectAsState()
    val incomingPackages by viewModel.incomingPackages.collectAsState()
    val dataError by viewModel.dataError.collectAsState()
    val notificationUnreadByCategory by viewModel.notificationUnreadByCategory.collectAsState()
    val walletBalance by viewModel.walletBalance.collectAsState()
    val availablePromoCount by viewModel.availablePromoCount.collectAsState()
    val featuredPromo by viewModel.featuredPromo.collectAsState()
    val banners by viewModel.banners.collectAsState()
    val services by viewModel.services.collectAsState()
    val experienceSnapshot by viewModel.experienceSnapshot.collectAsState()
    val isLoading by viewModel.isLoading.collectAsState()
    val isOnline by rememberNetworkAvailable()
    val recommendedMerchants by viewModel.recommendedMerchants.collectAsState()
    val featureFlags by FeatureFlagManager.snapshot.collectAsState()
    val rideZoneEligible by viewModel.rideZoneEligible.collectAsState()
    val foodEntryEnabled = featureFlags["customer_food_entry"]?.enabled ?: true
    val rideFlagEnabled = featureFlags[RideAvailabilityPolicy.FEATURE_FLAG_KEY]?.enabled ?: false
    // RH-022: entri ride di grid hanya boleh muncul bila RideAvailabilityPolicy
    // menyatakan eligible. Geofence berasal dari server (endpoint kelas layanan
    // ride menolak titik di luar zona ride), bukan hardcode; selama belum
    // diketahui, policy tetap fail-closed.
    val rideEntryEnabled = RideAvailabilityPolicy.evaluate(
        flagEnabled = rideFlagEnabled,
        inRideGeofence = rideZoneEligible == true,
        appVersionCode = BuildConfig.VERSION_CODE,
    ).visible
    val visibleServices = services
        .filterNot { !foodEntryEnabled && (it.code.equals("food", ignoreCase = true) || it.code.equals("food_delivery", ignoreCase = true)) }
        .filterNot { !rideEntryEnabled && it.code.equals(RideAvailabilityPolicy.SERVICE_CODE, ignoreCase = true) }
    val hasUnreadMessages = (notificationUnreadByCategory["message"] ?: 0) > 0
    val notificationPermissionState = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        rememberPermissionState(Manifest.permission.POST_NOTIFICATIONS)
    } else {
        null
    }
    var showNotificationPermissionPrompt by rememberSaveable { mutableStateOf(true) }
    val shouldShowNotificationPermissionPrompt = notificationPermissionState != null &&
        !notificationPermissionState.status.isGranted &&
        showNotificationPermissionPrompt

    var isRefreshing by remember { mutableStateOf(false) }
    var slowNetwork by remember { mutableStateOf(false) }

    // DESIGN.md §12: lokasi untuk header brand (reverse-geocode, sekali per lokasi).
    var locationLabel by remember { mutableStateOf<String?>(null) }
    var showLocationPermissionDialog by rememberSaveable { mutableStateOf(false) }
    var locationRequestVersion by remember { mutableStateOf(0) }
    var locationMessage by remember { mutableStateOf<String?>(null) }
    val locationPermissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions()
    ) { result ->
        val granted = result[Manifest.permission.ACCESS_FINE_LOCATION] == true ||
            result[Manifest.permission.ACCESS_COARSE_LOCATION] == true
        if (granted) {
            locationMessage = null
            locationRequestVersion++
        } else {
            locationMessage = "Izin lokasi belum diberikan. Aktifkan agar Lokasi Anda dan Pilih area bisa digunakan."
        }
    }
    val requestLocationAccess: () -> Unit = {
        val fineGranted = ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.ACCESS_FINE_LOCATION
        ) == PackageManager.PERMISSION_GRANTED
        val coarseGranted = ContextCompat.checkSelfPermission(
            context,
            Manifest.permission.ACCESS_COARSE_LOCATION
        ) == PackageManager.PERMISSION_GRANTED
        if (fineGranted || coarseGranted) {
            locationMessage = null
            locationRequestVersion++
        } else {
            showLocationPermissionDialog = true
        }
    }
    LaunchedEffect(locationRequestVersion) {
        val fine = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_FINE_LOCATION) == android.content.pm.PackageManager.PERMISSION_GRANTED
        val coarse = ContextCompat.checkSelfPermission(context, Manifest.permission.ACCESS_COARSE_LOCATION) == android.content.pm.PackageManager.PERMISSION_GRANTED
        if (!fine && !coarse) return@LaunchedEffect
        runCatching {
            val client = LocationServices.getFusedLocationProviderClient(context)
            client.getCurrentLocation(
                if (fine) Priority.PRIORITY_HIGH_ACCURACY else Priority.PRIORITY_BALANCED_POWER_ACCURACY,
                null
            ).addOnSuccessListener { loc ->
                if (loc == null) {
                    locationMessage = "Lokasi belum ditemukan. Pastikan GPS aktif lalu coba lagi."
                    return@addOnSuccessListener
                }
                viewModel.loadFoodRecommendations(loc.latitude, loc.longitude)
                if (rideFlagEnabled) viewModel.checkRideZone(loc.latitude, loc.longitude)
                runCatching {
                    val geo = Geocoder(context, java.util.Locale("id", "ID"))
                    @Suppress("DEPRECATION")
                    val addr = geo.getFromLocation(loc.latitude, loc.longitude, 1)?.firstOrNull()
                    val parts = listOfNotNull(addr?.subLocality, addr?.locality, addr?.adminArea).filter { it.isNotBlank() }
                    // Do not turn a geocoder miss into a fabricated city. The
                    // Figma header may omit the location row until the device
                    // returns an authoritative label.
                    locationLabel = parts.takeIf { it.isNotEmpty() }?.take(2)?.joinToString(", ")
                    locationMessage = if (locationLabel == null) {
                        "Lokasi ditemukan, tetapi nama area belum tersedia."
                    } else {
                        null
                    }
                }
            }.addOnFailureListener {
                locationMessage = "Lokasi belum tersedia. Pastikan GPS aktif lalu coba lagi."
            }
        }
    }

    if (showLocationPermissionDialog) {
        AlertDialog(
            onDismissRequest = { showLocationPermissionDialog = false },
            title = { Text("Aktifkan lokasi") },
            text = {
                Text("Izinkan akses lokasi agar Lokasi Anda terisi otomatis dan pilihan area dapat digunakan.")
            },
            confirmButton = {
                TextButton(
                    onClick = {
                        showLocationPermissionDialog = false
                        locationPermissionLauncher.launch(
                            arrayOf(
                                Manifest.permission.ACCESS_FINE_LOCATION,
                                Manifest.permission.ACCESS_COARSE_LOCATION,
                            )
                        )
                    }
                ) {
                    Text("Izinkan lokasi")
                }
            },
            dismissButton = {
                TextButton(onClick = { showLocationPermissionDialog = false }) {
                    Text("Nanti")
                }
            }
        )
    }

    LaunchedEffect(isLoading) {
        slowNetwork = false
        if (isLoading) {
            delay(5_000L)
            slowNetwork = true
        }
    }

    if (isRefreshing) {
        LaunchedEffect(Unit) {
            viewModel.refreshData()
            isRefreshing = false
        }
    }

    var selectedDestination by rememberSaveable { mutableStateOf("home") }

    // UIUX-2026-002: pill navigasi harus selalu sinkron dengan layar tampil.
    // rememberSaveable mempertahankan pilihan lama saat kembali dari History/
    // Profil/Bisnis (mis. pill Riwayat menyala di atas konten Beranda).
    // Dashboard yang tampil = home, jadi reset setiap komposisi baru.
    LaunchedEffect(Unit) {
        selectedDestination = "home"
    }

    BoxWithConstraints(Modifier.fillMaxSize()) {
        val useNavigationRail = maxWidth >= 600.dp
        SharedTransitionLayout(Modifier.fillMaxSize()) {
            Scaffold(
                containerColor = MaterialTheme.colorScheme.background,
                bottomBar = {
                    if (!useNavigationRail) {
                        CustomerNavigation(
                            selectedDestination = selectedDestination,
                            onSelect = { selectedDestination = it },
                            useNavigationRail = false,
                            onHomeClick = onHomeClick,
                            onHistoryClick = onHistoryClick,
                            onBusinessClick = onBusinessClick,
                            onProfileClick = onProfileClick,
                            onNotificationsClick = onNotificationsClick
                        )
                    }
                }
            ) { paddingValues ->
                Row(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(bottom = paddingValues.calculateBottomPadding())
                ) {
                    if (useNavigationRail) {
                        CustomerNavigation(
                            selectedDestination = selectedDestination,
                            onSelect = { selectedDestination = it },
                            useNavigationRail = true,
                            onHomeClick = onHomeClick,
                            onHistoryClick = onHistoryClick,
                            onBusinessClick = onBusinessClick,
                            onProfileClick = onProfileClick,
                            onNotificationsClick = onNotificationsClick
                        )
                    }
                    PullToRefreshBox(
                        isRefreshing = isRefreshing,
                        onRefresh = { isRefreshing = true },
                        modifier = Modifier.weight(1f).fillMaxHeight()
                    ) {
            Box(modifier = Modifier.fillMaxSize()) {
                LazyColumn(
                    modifier = Modifier
                        .fillMaxSize()
                        .background(MaterialTheme.colorScheme.background),
                    contentPadding = PaddingValues(bottom = 30.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp)
                ) {
                    item {
                        FigmaHomeHeader(
                            customerName = customerName.orEmpty().ifBlank { "Pelanggan" },
                            onSearchClick = onSearchClick,
                            onLocationClick = requestLocationAccess,
                            onWalletTopUpClick = onWalletTopUpClick,
                            onVoucherClick = onVoucherClick,
                            voucherCount = availablePromoCount,
                            locationLabel = locationLabel,
                            locationMessage = locationMessage,
                            walletBalance = walletBalance,
                            networkBanner = {
                                CustomerNetworkRecoveryBanner(
                                    isOnline = isOnline,
                                    isSlow = slowNetwork || (isOnline && dataError != null),
                                    isRetrying = isLoading,
                                    onRetry = viewModel::refreshData,
                                )
                            }
                        )
                    }

                    if (activeOrders.isNotEmpty()) {
                        item {
                            CompactActiveOrdersSummaryCard(
                                orders = activeOrders,
                                hasUnreadMessage = hasUnreadMessages,
                                onTrackingClick = onTrackingClick,
                                onViewAllClick = onHistoryClick,
                            )
                        }
                    } else {
                        item {
                            EmptyActiveOrderCard(onBookingClick = { onBookingClick("kirim") })
                        }
                    }

                    item {
                        val hasCustomServiceGrid = experienceSnapshot.manifest.sections
                            .any { it.enabled && it.component == "service_grid" }

                        if (!hasCustomServiceGrid) {
                            TembusHomeServiceGrid(
                                onKirimClick = { onBookingClick("kirim") },
                                onFoodClick = onFoodClick,
                                showFood = foodEntryEnabled,
                                onAggregatorClick = { onBookingClick("aggregator") },
                                onTambalBanClick = { onBookingClick("tambal_ban") },
                                onTowingClick = { onBookingClick("towing") },
                                onMoreClick = onSearchClick,
                                showRide = rideEntryEnabled,
                                onRideClick = onRideClick,
                            )
                        }

                        val heroSection = experienceSnapshot.manifest.sections
                            .firstOrNull { it.enabled && it.component == "hero_banner" }

                        // Satu sistem promo: hero statis hanya tampil bila
                        // carousel CMS tidak sedang menampilkan banner.
                        if (banners.isEmpty()) {
                            FigmaPromoBanner(
                                heroSection = heroSection,
                                eligiblePromo = featuredPromo,
                                manifestRevision = experienceSnapshot.manifest.revision,
                                marketCode = experienceSnapshot.scope?.marketCode ?: experienceSnapshot.manifest.marketCode,
                                manifestId = experienceSnapshot.manifest.manifestId,
                                onRemoteAction = onRemoteAction,
                                onPromoClick = onVoucherClick,
                                onBannerEvent = viewModel::recordExperienceBannerEvent,
                                modifier = Modifier.padding(top = 16.dp),
                            )
                        }

                        // DESIGN.md §12: hero carousel CMS tepat seusai grid layanan.
                        if (banners.isNotEmpty()) {
                            TembusHeroCarousel(
                                banners = banners,
                                onActionClick = { banner ->
                                    val target = banner.actionUrl?.let { RemoteDeepLinkResolver.resolve(it, null) }
                                    if (target != null && target !is RemoteDeepLinkTarget.Invalid) onRemoteAction(target)
                                    else if (!banner.actionUrl.isNullOrBlank()) onBookingClick(banner.actionUrl)
                                }
                            )
                        }

                        if (experienceSnapshot.manifest.sections.isNotEmpty()) {
                            DynamicHomeRenderer(
                                snapshot = experienceSnapshot,
                                services = visibleServices,
                                onServiceClick = { serviceCode ->
                                    if (foodEntryEnabled ||
                                        (!serviceCode.equals("food", ignoreCase = true) && !serviceCode.equals("food_delivery", ignoreCase = true))) {
                                        onBookingClick(serviceCode)
                                    }
                                },
                                onRemoteAction = onRemoteAction,
                                onBannerEvent = viewModel::recordExperienceBannerEvent,
                                resolveAssetPath = { assetId -> viewModel.resolveExperienceAsset(experienceSnapshot, assetId) },
                                onHistoryClick = onHistoryClick,
                                onFavoritesClick = { onBookingClick("food_favorites") },
                                excludeHeroBanner = true,
                            )
                        }

                        recentCompletedOrder?.let { order ->
                            QuickRepeatOrderCard(
                                order = order,
                                onOpenHistory = onHistoryClick,
                            )
                        } ?: QuickRepeatEmptyState(onOpenHistory = onHistoryClick)
                    }

                    item {
                        TembusFoodRecommendationStrip(
                            merchants = recommendedMerchants,
                            onMerchantClick = onMerchantClick,
                            onSeeAllClick = onFoodClick,
                            locationLabel = locationLabel,
                        )
                    }

                    item {
                        if (incomingPackages.isNotEmpty()) {
                            IncomingPackagesSection(
                                packages = incomingPackages,
                                hasUnreadMessage = hasUnreadMessages,
                                onTrackingClick = onTrackingClick,
                                onChatClick = onChatClick,
                                onViewAllClick = onIncomingClick,
                            )
                        }
                    }

                if (shouldShowNotificationPermissionPrompt) {
                    item {
                        NotificationPermissionPromptCard(
                            onEnable = { notificationPermissionState?.launchPermissionRequest() },
                            onDismiss = { showNotificationPermissionPrompt = false }
                        )
                    }
                }

                dataError?.let { message ->
                    item {
                        DashboardDataErrorCard(
                            message = message,
                            onRetry = viewModel::refreshData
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
}

@OptIn(ExperimentalSharedTransitionApi::class)
@Composable
private fun SharedTransitionScope.CustomerNavigation(
    selectedDestination: String,
    onSelect: (String) -> Unit,
    useNavigationRail: Boolean,
    onHomeClick: () -> Unit,
    onHistoryClick: () -> Unit,
    onBusinessClick: () -> Unit,
    onProfileClick: () -> Unit,
    onNotificationsClick: () -> Unit = {},
) {
    data class NavItem(val key: String, val label: String, val icon: ImageVector, val onClick: () -> Unit)
    // DESIGN.md §11.10 + §12: Beranda, Aktivitas, Pesan, Notifikasi, Akun.
    // Pesan → inbox order-scoped; Notifikasi → Notifications.
    // Alasan: 5-destinasi app shell super-app 2026; orange hanya untuk indicator kecil.
    val items = listOf(
        // The Home shell follows the Indonesian Figma source exactly.
        // UX-GLOB-3: ikon bar bawah disetel eksplisit, bukan dipetakan dari label.
        NavItem("home", "Beranda", Icons.Default.LocalShipping, onHomeClick),
        NavItem("history", "Aktivitas", Icons.Default.History, onHistoryClick),
        NavItem("messages", "Pesan", Icons.Default.ChatBubble, onBusinessClick),
        NavItem("notifications", "Notifikasi", Icons.Default.NotificationsActive, onNotificationsClick),
        NavItem("profile", "Akun", Icons.Default.Person, onProfileClick)
    )
    // Ikon phone bar kanonik dari design system, bukan string label.
    val phoneBarIcons = mapOf(
        "home" to TembusPhoneBarIcons.Home,
        "history" to TembusPhoneBarIcons.History,
        "messages" to TembusPhoneBarIcons.Messages,
        "notifications" to TembusPhoneBarIcons.Notifications,
        "profile" to TembusPhoneBarIcons.Profile,
    )
    val navigationFadeIn = motionDurationMillis(180)
    val navigationFadeOut = motionDurationMillis(120)
    AnimatedContent(
        targetState = selectedDestination,
        label = "customer-navigation-selection",
        transitionSpec = { fadeIn(tween(navigationFadeIn)) togetherWith fadeOut(tween(navigationFadeOut)) },
    ) { selected ->
        if (useNavigationRail) {
            NavigationRail(Modifier.fillMaxHeight()) {
                items.forEach { item ->
                    NavigationRailItem(
                        selected = selected == item.key,
                        onClick = { onSelect(item.key); item.onClick() },
                        icon = {
                            Icon(
                                item.icon,
                                contentDescription = item.label,
                                modifier = if (selected == item.key) Modifier.sharedElement(
                                    rememberSharedContentState("customer-selected-tab-icon"),
                                    this@AnimatedContent
                                ) else Modifier
                            )
                        },
                        label = { Text(item.label) }
                    )
                }
            }
        } else {
            TembusBottomNavigation(
                items = items.map { item ->
                    TembusNavigationItem(
                        label = item.label,
                        icon = item.icon,
                        selected = selected == item.key,
                        onClick = { onSelect(item.key); item.onClick() },
                        phoneBarIcon = phoneBarIcons.getValue(item.key),
                    )
                },
                // Customer Home Figma uses a neutral bar with a small orange
                // active state; other destinations keep the shared green
                // navigation treatment.
                containerColor = MaterialTheme.colorScheme.background,
                selectedColor = OrangeCta,
                indicatorColor = Color.Transparent,
            )
        }
    }
}

