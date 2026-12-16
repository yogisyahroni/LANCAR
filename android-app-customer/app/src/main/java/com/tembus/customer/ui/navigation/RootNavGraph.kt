package com.tembus.customer.ui.navigation

import android.net.Uri
import android.content.pm.PackageManager
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import android.Manifest
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ChatBubbleOutline
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.LocalOffer
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.navigation.NavHostController
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import androidx.navigation.navDeepLink
import com.google.android.gms.location.LocationServices
import com.google.android.gms.location.Priority
import com.tembus.customer.data.model.NotificationRealtimeEvent
import com.tembus.customer.data.model.Order
import com.tembus.customer.data.session.SessionInvalidationReason
import com.tembus.customer.domain.config.StartupCampaignDecision
import com.tembus.customer.ui.MainViewModel
import com.tembus.customer.ui.experience.CampaignIntroScreen
import com.tembus.customer.ui.screens.auth.AuthNavGraph
import com.tembus.customer.ui.localization.LanguageScreen
import com.tembus.customer.ui.screens.profile.LoyaltyScreen
import com.tembus.customer.ui.screens.profile.ReferralScreen
import com.tembus.customer.ui.screens.booking.BookingScreen
import com.tembus.customer.ui.screens.booking.AggregatorScreen
import com.tembus.customer.ui.screens.booking.BookingViewModel
import com.tembus.customer.ui.screens.business.BusinessScreen
import com.tembus.customer.ui.screens.call.InAppCallScreen
import com.tembus.customer.ui.screens.call.InAppCallState
import com.tembus.customer.ui.screens.chat.ChatScreen
import com.tembus.customer.ui.screens.chat.ChatViewModel
import com.tembus.customer.ui.screens.detail.OrderDetailScreen
import com.tembus.customer.ui.screens.detail.OrderDetailViewModel
import com.tembus.customer.ui.screens.food.FoodCartScreen
import com.tembus.customer.ui.screens.food.FoodCheckoutScreen
import com.tembus.customer.ui.screens.food.FoodFavoritesScreen
import com.tembus.customer.ui.screens.food.FoodHomeScreen
import com.tembus.customer.ui.screens.food.MerchantDetailScreen
import com.tembus.customer.ui.screens.history.OrderHistoryScreen
import com.tembus.customer.ui.screens.history.OrderHistoryViewModel
import com.tembus.customer.ui.screens.main.DashboardScreen
import com.tembus.customer.ui.screens.main.TembusUniversalSearchScreen
import com.tembus.customer.ui.screens.notifications.NotificationCenterScreen
import com.tembus.customer.ui.screens.promo.PromoCenterScreen
import com.tembus.customer.ui.screens.onboarding.OnboardingScreen
import com.tembus.customer.ui.screens.payment.PaymentScreen
import com.tembus.customer.ui.screens.payment.PaymentViewModel
import com.tembus.customer.ui.screens.profile.ProfileScreen
import com.tembus.customer.ui.screens.profile.ProfileViewModel
import com.tembus.customer.ui.screens.profile.AddressBookScreen
import com.tembus.customer.ui.screens.profile.WalletTopUpScreen
import com.tembus.customer.ui.screens.profile.PaymentMethodsScreen
import com.tembus.customer.ui.screens.profile.PrivacyTermsScreen
import com.tembus.customer.ui.screens.profile.SupportScreen
import com.tembus.customer.ui.screens.messages.MessagesScreen
import com.tembus.customer.ui.screens.service.NearbyCouriersScreen
import com.tembus.customer.BuildConfig
import com.tembus.customer.featureflag.FeatureFlagManager
import com.tembus.customer.ui.screens.ride.RideAvailabilityPolicy
import com.tembus.customer.ui.screens.ride.DriverFoundScreen
import com.tembus.customer.ui.screens.ride.RideClassSelectScreen
import com.tembus.customer.ui.screens.ride.RideCompleteScreen
import com.tembus.customer.ui.screens.ride.RideConfirmScreen
import com.tembus.customer.ui.screens.ride.RideEmergencyContactsScreen
import com.tembus.customer.ui.screens.ride.RideHomeScreen
import com.tembus.customer.ui.screens.ride.RideSearchingScreen
import com.tembus.customer.ui.screens.ride.RideFlowResolver
import com.tembus.customer.ui.screens.ride.RideStageViewModel
import com.tembus.customer.ui.screens.service.ServiceBookingScreen
import com.tembus.customer.ui.screens.service.ServiceCategoryScreen
import com.tembus.customer.ui.screens.service.TambalBanHomeScreen
import com.tembus.customer.ui.screens.service.CourierDetailScreen
import com.tembus.customer.ui.screens.service.TambalBanSearchScreen
import com.tembus.customer.ui.screens.service.ServiceReportScreen
import com.tembus.customer.ui.screens.service.ServiceTrackingScreen
import com.tembus.customer.ui.screens.service.SubTypeSelectorScreen
import com.tembus.customer.ui.screens.service.LocalServicePhoto
import com.tembus.customer.ui.screens.service.TowingRoutePoint
import com.tembus.customer.ui.screens.service.restoreServicePhotos
import com.tembus.customer.ui.screens.service.restoreServiceRequestDraft
import com.tembus.customer.ui.screens.service.stageServicePhotos
import com.tembus.customer.ui.screens.service.stageServiceRequestDraft
import com.tembus.customer.ui.security.SecureScreenEffect
import com.tembus.customer.ui.screens.rating.CourierRatingViewModel
import com.tembus.customer.ui.screens.rating.MerchantRatingViewModel
import com.tembus.customer.ui.screens.tip.TipViewModel
import com.tembus.customer.ui.screens.tracking.TrackingScreen
import com.tembus.customer.ui.screens.tracking.TrackingViewModel
import com.tembus.customer.util.MobileTelemetry
import com.tembus.customer.util.rememberNetworkAvailable
import kotlinx.coroutines.delay

@Composable
fun RootNavGraph(
    navController: NavHostController = rememberNavController(),
    viewModel: MainViewModel = hiltViewModel(),
    initialDeepLink: Uri? = null,
    onDeepLinkConsumed: () -> Unit = {},
    onLogout: () -> Unit = {},
    campaignDecision: StartupCampaignDecision? = null,
    onCampaignShown: (StartupCampaignDecision) -> Unit = {},
    onCampaignSkip: (StartupCampaignDecision) -> Unit = {},
    onCampaignDismiss: (StartupCampaignDecision) -> Unit = {},
    onCampaignAssetError: (StartupCampaignDecision) -> Unit = {},
    telemetry: MobileTelemetry? = null,
) {
    val isLoading by viewModel.isLoading.collectAsState()
    val startDestination by viewModel.startDestination.collectAsState()
    val sessionInvalidationReason by viewModel.sessionInvalidationReason.collectAsState()
    val context = LocalContext.current
    val currentBackStackEntry by navController.currentBackStackEntryAsState()
    val currentRoute = currentBackStackEntry?.destination?.route
    var foregroundNotification by remember { mutableStateOf<NotificationRealtimeEvent?>(null) }
    val lastHandledDeepLink = remember { mutableStateOf<String?>(null) }

    LaunchedEffect(initialDeepLink?.toString(), isLoading, startDestination, currentRoute) {
        // The graph is not ready while startup auth is resolving. Keep the
        // validated link pending so a cold-start link is replayed after login
        // instead of navigating into an incomplete graph or being discarded.
        // currentRoute stays null until NavHost has installed the graph, so
        // keying on it replays the link on the frame the graph becomes ready.
        if (isLoading || startDestination == Screen.AuthGraph.route || startDestination == Screen.Onboarding.route) {
            return@LaunchedEffect
        }
        if (currentRoute == null) return@LaunchedEffect
        val deepLink = initialDeepLink ?: return@LaunchedEffect
        val key = deepLink.toString()
        if (lastHandledDeepLink.value == key) return@LaunchedEffect
        lastHandledDeepLink.value = key

        when (val target = resolveCustomerDeepLink(deepLink.scheme, deepLink.host, deepLink.pathSegments, deepLink.getQueryParameter("promo"))) {
            is CustomerDeepLinkTarget.Chat ->
                navController.navigate(Screen.Chat.createRoute(target.orderId, null)) { launchSingleTop = true }
            is CustomerDeepLinkTarget.Tracking ->
                navController.navigate(Screen.Tracking.createRoute(target.orderId)) { launchSingleTop = true }
            is CustomerDeepLinkTarget.OrderDetail ->
                navController.navigate(Screen.OrderDetail.createRoute(target.orderId)) { launchSingleTop = false }
            is CustomerDeepLinkTarget.Booking ->
                navController.navigate(Screen.Booking.createRoute(promoCode = target.promo)) { launchSingleTop = true }
            is CustomerDeepLinkTarget.RideHome -> {
                // RH-022: deep link ride ditolak dengan aman bila ride tidak
                // tersedia (flag mati / di luar geofence / versi di bawah
                // minimum) — pengguna tetap di layar semula.
                val availability = RideAvailabilityPolicy.evaluate(
                    flagEnabled = FeatureFlagManager.isEnabled(
                        RideAvailabilityPolicy.FEATURE_FLAG_KEY,
                        default = false,
                    ),
                    inRideGeofence = true,
                    appVersionCode = BuildConfig.VERSION_CODE,
                )
                if (RideAvailabilityPolicy.deepLinkAllowed(availability)) {
                    navController.navigate(Screen.RideHome.route) { launchSingleTop = true }
                }
            }
            is CustomerDeepLinkTarget.AggregatorEResi ->
                navController.navigate(Screen.AggregatorEResi.createRoute(target.orderId)) { launchSingleTop = true }
            null -> Unit
        }
        onDeepLinkConsumed()
    }

    val secureScreenRequired = currentRoute in setOf(
        Screen.AuthGraph.route,
        Screen.Booking.route,
        Screen.Aggregator.route,
        Screen.AggregatorEResi.route,
        Screen.Profile.route,
        Screen.Support.route,
        Screen.AddressBook.route,
        Screen.Business.route,
        Screen.Messages.route,
        Screen.WalletTopUp.route,
        Screen.PaymentMethods.route,
        Screen.Notifications.route,
        Screen.Promos.route,
        Screen.PrivacyTerms.route,
        Screen.OrderDetail.route,
        Screen.Payment.route,
        Screen.Tracking.route,
        Screen.Chat.route,
        Screen.InAppCall.route,
        Screen.History.route,
        Screen.ServiceCategory.route,
        Screen.SubTypeSelector.route,
        Screen.ServiceBooking.route,
        Screen.ServiceTracking.route,
        Screen.ServiceReport.route,
        Screen.RideHome.route,
        Screen.RideClassSelect.route,
        Screen.RideConfirm.route,
        Screen.RideSearching.route,
        Screen.RideDriverFound.route,
        Screen.RideComplete.route,
        Screen.RideEmergencyContacts.route,
    )
    SecureScreenEffect(enabled = secureScreenRequired)

    val handleRemoteAction: (RemoteDeepLinkTarget) -> Unit = { target ->
        when (target) {
            is RemoteDeepLinkTarget.Internal -> when (target.destination) {
                RemoteInternalDestination.HOME -> navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                RemoteInternalDestination.FOOD -> navController.navigate(Screen.FoodHome.route) { launchSingleTop = true }
                RemoteInternalDestination.FOOD_FAVORITES -> navController.navigate(Screen.FoodFavorites.route) { launchSingleTop = true }
                RemoteInternalDestination.PROMO -> navController.navigate(Screen.Promos.route) { launchSingleTop = true }
                RemoteInternalDestination.ORDERS -> navController.navigate(Screen.History.route) { launchSingleTop = true }
                RemoteInternalDestination.SUPPORT -> navController.navigate(Screen.Support.route) { launchSingleTop = true }
                RemoteInternalDestination.PROFILE -> navController.navigate(Screen.Profile.route) { launchSingleTop = true }
            }
            is RemoteDeepLinkTarget.External -> RemoteDeepLinkResolver.openExternalUrl(context, target)
            RemoteDeepLinkTarget.Invalid -> dispatchRemoteDeepLinkFailure(target)
        }
    }

    if (isLoading) return

    LaunchedEffect(startDestination) {
        if (startDestination == Screen.AuthGraph.route && navController.currentDestination?.route != Screen.AuthGraph.route) {
            navController.navigate(Screen.AuthGraph.route) { popUpTo(0) { inclusive = true } }
        } else if (startDestination == Screen.Dashboard.route && navController.currentDestination?.route?.startsWith("auth") == true) {
            navController.navigate(Screen.Dashboard.route) { popUpTo(0) { inclusive = true } }
        }
    }

    LaunchedEffect(sessionInvalidationReason) {
        if (sessionInvalidationReason == SessionInvalidationReason.TOKEN_EXPIRED) {
            Toast.makeText(context, "Sesi kamu sudah berakhir. Silakan masuk kembali.", Toast.LENGTH_LONG).show()
            viewModel.consumeSessionInvalidationNotice()
        }
    }

    LaunchedEffect(Unit) {
        viewModel.incomingCallInvites.collect { invite ->
            navController.navigate(Screen.InAppCall.createRoute(invite.orderId, invite.callerName, "incoming", invite.callId)) {
                launchSingleTop = true
            }
        }
    }

    LaunchedEffect(Unit) {
        viewModel.foregroundNotifications.collect { event ->
            foregroundNotification = event
        }
    }

    LaunchedEffect(foregroundNotification?.id, foregroundNotification?.createdAt) {
        if (foregroundNotification != null) {
            delay(5_200)
            foregroundNotification = null
        }
    }

    LaunchedEffect(currentRoute, campaignDecision?.campaign?.campaignId) {
        if (currentRoute == Screen.Dashboard.route && campaignDecision != null) {
            onCampaignShown(campaignDecision)
        }
    }

    LaunchedEffect(currentRoute) {
        currentRoute?.let { telemetry?.screenView(it) }
    }

    // Tracking is a service-specific contract. Aggregator ends at the 3PL
    // handoff/e-resi screen; roadside has its own accepted/searching flow;
    // regular on-demand orders use the live courier tracker.
    val openCustomerTrackingByFields: (String, String?, String?) -> Unit = { orderId, rawCategory, rawSubtype ->
        val category = rawCategory.orEmpty().trim().lowercase()
        val subtype = rawSubtype.orEmpty().trim().lowercase()
        when {
            category == "aggregator" || subtype.contains("aggregator") ->
                navController.navigate(Screen.AggregatorEResi.createRoute(orderId))
            category.contains("towing") || subtype.contains("towing") || subtype.contains("derek") ->
                navController.navigate(
                    Screen.ServiceTracking.createRoute(
                        orderId,
                        rawSubtype?.takeIf { it.isNotBlank() } ?: "towing_motor",
                    )
                )
            category.contains("tambal") || category.contains("ban") ||
                subtype.contains("tambal") || subtype.contains("ban") || subtype.contains("tire") ->
                navController.navigate(
                    Screen.ServiceTracking.createRoute(
                        orderId,
                        rawSubtype?.takeIf { it.isNotBlank() } ?: "tambal_ban_motor",
                    )
                )
            else -> navController.navigate(Screen.Tracking.createRoute(orderId))
        }
    }
    val openCustomerTracking: (Order) -> Unit = { order ->
        openCustomerTrackingByFields(order.orderId, order.serviceCategory, order.serviceSubType)
    }

    Box(modifier = Modifier.fillMaxSize()) {
        NavHost(
            navController = navController,
            startDestination = startDestination
        ) {
            composable(Screen.Onboarding.route) {
                OnboardingScreen(
                    onComplete = {
                        val nextRoute = viewModel.completeOnboarding()
                        navController.navigate(nextRoute) {
                            popUpTo(Screen.Onboarding.route) { inclusive = true }
                            launchSingleTop = true
                        }
                    }
                )
            }

            composable(Screen.AuthGraph.route) {
                AuthNavGraph(
                    onAuthSuccess = {
                        navController.navigate(Screen.Dashboard.route) {
                            popUpTo(Screen.AuthGraph.route) { inclusive = true }
                        }
                    }
                )
            }

            composable(Screen.Dashboard.route) {
                DashboardScreen(
                    onNotificationsClick = { navController.navigate(Screen.Notifications.route) },
                    onBookingClick = { open ->
                        when (val destination = dashboardServiceDestination(open)) {
                            is DashboardServiceDestination.ServiceBooking ->
                                navController.navigate(Screen.ServiceBooking.createRoute(destination.serviceSubType))
                            DashboardServiceDestination.TambalBan -> navController.navigate(Screen.TambalBanHome.route)
                            DashboardServiceDestination.Towing -> navController.navigate(Screen.ServiceCategory.route)
                            DashboardServiceDestination.FoodHome -> navController.navigate(Screen.FoodHome.route)
                            DashboardServiceDestination.FoodFavorites -> navController.navigate(Screen.FoodFavorites.route)
                            DashboardServiceDestination.Aggregator -> navController.navigate(Screen.Aggregator.createRoute())
                            DashboardServiceDestination.RideHome -> {
                                val availability = RideAvailabilityPolicy.evaluate(
                                    flagEnabled = FeatureFlagManager.isEnabled(
                                        RideAvailabilityPolicy.FEATURE_FLAG_KEY,
                                        default = false,
                                    ),
                                    inRideGeofence = true,
                                    appVersionCode = BuildConfig.VERSION_CODE,
                                )
                                if (availability.visible) {
                                    navController.navigate(Screen.RideHome.route)
                                }
                            }
                            is DashboardServiceDestination.GenericBooking ->
                                navController.navigate(Screen.Booking.createRoute(destination.serviceCode))
                        }
                    },
                    onFoodClick = { navController.navigate(Screen.FoodHome.route) },
                    onRideClick = {
                        // RH-022: gerbang ketersediaan sudah dijalankan saat
                        // grid dirender (DashboardScreen.rideEntryEnabled).
                        // Mengevaluasi ulang di sini membuat tile yang terlihat
                        // tidak bereaksi ketika snapshot flag belum termuat —
                        // tombol mati tanpa pesan (ditemukan 2026-12-08).
                        navController.navigate(Screen.RideHome.route)
                    },
                    onIncomingClick = { navController.navigate(Screen.History.route) },
                    onRemoteAction = handleRemoteAction,
                    onTrackingClick = openCustomerTracking,
                    onChatClick = { orderId -> navController.navigate(Screen.Chat.createRoute(orderId, null)) },
                    onHistoryClick = { navController.navigate(Screen.History.route) },
                    onBusinessClick = { navController.navigate(Screen.Messages.route) },
                    onProfileClick = { navController.navigate(Screen.Profile.route) },
                    onHomeClick = {
                        navController.popBackStack(Screen.Dashboard.route, inclusive = false)
                            ?: navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                    },
                    onSearchClick = { navController.navigate(Screen.UniversalSearch.route) },
                    onWalletTopUpClick = { navController.navigate(Screen.WalletTopUp.route) },
                    onVoucherClick = { navController.navigate(Screen.Promos.route) { launchSingleTop = true } },
                )
            }

            composable(Screen.Business.route) {
                BusinessScreen(onBackClick = { navController.popBackStack() })
            }

            composable(Screen.Messages.route) {
                MessagesScreen(
                    onBackClick = { navController.popBackStack() },
                    onOpenChat = { orderId, participantName ->
                        navController.navigate(Screen.Chat.createRoute(orderId, participantName))
                    },
                    onOpenOrder = { orderId ->
                        navController.navigate(Screen.OrderDetail.createRoute(orderId))
                    },
                    onHomeClick = {
                        navController.popBackStack(Screen.Dashboard.route, inclusive = false)
                            ?: navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                    },
                    onHistoryClick = { navController.navigate(Screen.History.route) },
                    onNotificationsClick = { navController.navigate(Screen.Notifications.route) },
                    onProfileClick = { navController.navigate(Screen.Profile.route) },
                )
            }

            composable(Screen.UniversalSearch.route) {
                TembusUniversalSearchScreen(
                    onBack = { navController.popBackStack() },
                    onServiceSelected = { open ->
                        when (val destination = dashboardServiceDestination(open)) {
                            is DashboardServiceDestination.ServiceBooking -> navController.navigate(Screen.ServiceBooking.createRoute(destination.serviceSubType))
                            DashboardServiceDestination.TambalBan -> navController.navigate(Screen.TambalBanHome.route)
                            DashboardServiceDestination.Towing -> navController.navigate(Screen.ServiceCategory.route)
                            DashboardServiceDestination.FoodHome -> navController.navigate(Screen.FoodHome.route)
                            DashboardServiceDestination.FoodFavorites -> navController.navigate(Screen.FoodFavorites.route)
                            DashboardServiceDestination.Aggregator -> navController.navigate(Screen.Aggregator.createRoute())
                            DashboardServiceDestination.RideHome -> {
                                if (RideAvailabilityPolicy.evaluate(
                                        flagEnabled = FeatureFlagManager.isEnabled(
                                            RideAvailabilityPolicy.FEATURE_FLAG_KEY,
                                            default = false,
                                        ),
                                        inRideGeofence = true,
                                        appVersionCode = BuildConfig.VERSION_CODE,
                                    ).visible
                                ) {
                                    navController.navigate(Screen.RideHome.route)
                                }
                            }
                            is DashboardServiceDestination.GenericBooking -> navController.navigate(Screen.Booking.createRoute(destination.serviceCode))
                        }
                    },
                )
            }

            composable(Screen.FoodHome.route) {
                val featureFlags by FeatureFlagManager.snapshot.collectAsState()
                if (featureFlags["customer_food_entry"]?.enabled == false) {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text("Food sedang dinonaktifkan sementara")
                    }
                    return@composable
                }
                val context = LocalContext.current
                var userLat by remember { mutableStateOf<Double?>(null) }
                var userLng by remember { mutableStateOf<Double?>(null) }
                var locationMessage by remember { mutableStateOf<String?>(null) }
                var locationRequestVersion by remember { mutableStateOf(0) }
                val locationPermissionLauncher = rememberLauncherForActivityResult(
                    ActivityResultContracts.RequestMultiplePermissions()
                ) { result ->
                    val granted = result[Manifest.permission.ACCESS_FINE_LOCATION] == true ||
                        result[Manifest.permission.ACCESS_COARSE_LOCATION] == true
                    if (granted) {
                        locationMessage = null
                        locationRequestVersion++
                    } else {
                        locationMessage = "Lokasi ditolak. Aktifkan izin lokasi untuk melihat merchant di sekitar kamu."
                    }
                }
                LaunchedEffect(locationRequestVersion) {
                    val fused = LocationServices.getFusedLocationProviderClient(context)
                    val hasFinePermission = ContextCompat.checkSelfPermission(
                        context,
                        Manifest.permission.ACCESS_FINE_LOCATION
                    ) == PackageManager.PERMISSION_GRANTED
                    val hasCoarsePermission = ContextCompat.checkSelfPermission(
                        context,
                        Manifest.permission.ACCESS_COARSE_LOCATION
                    ) == PackageManager.PERMISSION_GRANTED
                    if (!hasFinePermission && !hasCoarsePermission) {
                        userLat = null
                        userLng = null
                        return@LaunchedEffect
                    }
                    try {
                        fused.getCurrentLocation(
                            if (hasFinePermission) Priority.PRIORITY_HIGH_ACCURACY else Priority.PRIORITY_BALANCED_POWER_ACCURACY,
                            null
                        )
                            .addOnSuccessListener { loc ->
                                if (loc != null) {
                                    userLat = loc.latitude
                                    userLng = loc.longitude
                                    locationMessage = null
                                } else {
                                    userLat = null
                                    userLng = null
                                    locationMessage = "Lokasi belum ditemukan. Pastikan GPS aktif lalu coba lagi."
                                }
                            }
                            .addOnFailureListener { error ->
                                userLat = null
                                userLng = null
                                locationMessage = error.localizedMessage?.takeIf { it.isNotBlank() }
                                    ?: "Lokasi belum tersedia. Pastikan GPS aktif lalu coba lagi."
                            }
                    } catch (_: Exception) {
                        userLat = null
                        userLng = null
                        locationMessage = "Lokasi belum tersedia. Pastikan GPS aktif lalu coba lagi."
                    }
                }
                FoodHomeScreen(
                    initialLat = userLat,
                    initialLng = userLng,
                    onBack = { navController.popBackStack() },
                    onMerchantClick = { merchantId -> navController.navigate(Screen.FoodMerchantDetail.createRoute(merchantId)) },
                    onCartClick = { navController.navigate(Screen.FoodCart.route) },
                    onAccountClick = { navController.navigate(Screen.Profile.route) },
                    onPromoAction = handleRemoteAction,
                    onRequestLocation = {
                        locationPermissionLauncher.launch(
                            arrayOf(
                                Manifest.permission.ACCESS_FINE_LOCATION,
                                Manifest.permission.ACCESS_COARSE_LOCATION,
                            )
                        )
                    },
                    locationMessage = locationMessage,
                )
            }

            composable(
                route = Screen.FoodMerchantDetail.route,
                arguments = listOf(navArgument("merchantId") { type = NavType.StringType })
            ) { backStackEntry ->
                val merchantId = backStackEntry.arguments?.getString("merchantId").orEmpty()
                MerchantDetailScreen(
                    merchantId = merchantId,
                    onBack = { navController.popBackStack() },
                    onCartClick = { navController.navigate(Screen.FoodCart.route) },
                    onCheckoutClick = { navController.navigate(Screen.FoodCheckout.route) }
                )
            }

            composable(Screen.FoodCart.route) {
                FoodCartScreen(
                    onBack = { navController.popBackStack() },
                    onCheckout = { navController.navigate(Screen.FoodCheckout.route) }
                )
            }

            composable(Screen.FoodCheckout.route) {
                FoodCheckoutScreen(
                    onBack = { navController.popBackStack() },
                    onOrderCreated = { orderId ->
                        // Food order dibuat dalam status pending_payment. Selalu
                        // lewati payment screen agar merchant/courier hanya melihat
                        // order setelah payment service mengonfirmasi pembayaran.
                        navController.navigate(Screen.Payment.createRoute(orderId)) {
                            popUpTo(Screen.Dashboard.route)
                        }
                    }
                )
            }

            composable(Screen.FoodFavorites.route) {
                FoodFavoritesScreen(
                    onBack = { navController.popBackStack() },
                    onMerchantClick = { merchantId -> navController.navigate(Screen.FoodMerchantDetail.createRoute(merchantId)) }
                )
            }

            composable(Screen.Profile.route) {
                ProfileScreen(
                    onLogout = onLogout,
                    onAddressesClick = { navController.navigate(Screen.AddressBook.route) },
                    onLanguageClick = { navController.navigate(Screen.Language.route) },
                    onLoyaltyClick = { navController.navigate(Screen.Loyalty.route) },
                    onPrivacyTermsClick = { navController.navigate(Screen.PrivacyTerms.route) },
                    onHelpClick = { navController.navigate(Screen.Support.route) { launchSingleTop = true } },
                    onBusinessClick = { navController.navigate(Screen.Business.route) },
                    onTopUpClick = { navController.navigate(Screen.WalletTopUp.route) },
                    onPaymentMethodsClick = { navController.navigate(Screen.PaymentMethods.route) },
                    onHomeClick = {
                        navController.popBackStack(Screen.Dashboard.route, inclusive = false)
                            ?: navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                    },
                    onHistoryClick = { navController.navigate(Screen.History.route) },
                    onMessagesClick = { navController.navigate(Screen.Messages.route) },
                    onNotificationsClick = { navController.navigate(Screen.Notifications.route) },
                )
            }

            composable(Screen.WalletTopUp.route) {
                WalletTopUpScreen(onBack = { navController.popBackStack() })
            }

            composable(Screen.PaymentMethods.route) {
                PaymentMethodsScreen(
                    onBack = { navController.popBackStack() },
                    onTopUp = { navController.navigate(Screen.WalletTopUp.route) },
                    onSecurity = { navController.popBackStack(); navController.navigate(Screen.Profile.route) },
                )
            }

            composable(Screen.AddressBook.route) {
                AddressBookScreen(
                    onBack = { navController.popBackStack() },
                    onSelectAddress = null
                )
            }

            composable(Screen.Language.route) {
                LanguageScreen(onBack = { navController.popBackStack() })
            }

            composable(Screen.Referral.route) {
                ReferralScreen(onBack = { navController.popBackStack() })
            }

            composable(Screen.Loyalty.route) {
                LoyaltyScreen(onBack = { navController.popBackStack() })
            }

            composable(Screen.PrivacyTerms.route) {
                PrivacyTermsScreen(onBack = { navController.popBackStack() })
            }

            composable(
                route = Screen.Booking.route,
                arguments = listOf(
                    navArgument("open") { type = NavType.StringType; nullable = true; defaultValue = null },
                    navArgument("promo") { type = NavType.StringType; nullable = true; defaultValue = null }
                ),
                deepLinks = listOf(navDeepLink { uriPattern = "tembus://booking?promo={promo}" })
            ) { backStackEntry ->
                val initialOpen = backStackEntry.arguments?.getString("open")
                val initialPromoCode = backStackEntry.arguments?.getString("promo")
                val bookingViewModel: BookingViewModel = hiltViewModel()
                BookingScreen(
                    viewModel = bookingViewModel,
                    initialOpen = initialOpen,
                    initialPromoCode = initialPromoCode,
                    onBackClick = { navController.popBackStack() },
                    onBookingSuccess = { orderId ->
                        navController.navigate(Screen.Payment.createRoute(orderId)) {
                            popUpTo(Screen.Dashboard.route)
                        }
                    }
                )
            }

            // ── RH-022..RH-025 (paket 06): ride-hailing flow ──────────────
            composable(Screen.RideHome.route) {
                RideHomeScreen(
                    onBackClick = { navController.popBackStack() },
                    onProceed = { _, _, _, _, _, _ ->
                        navController.navigate(Screen.RideClassSelect.route)
                    },
                )
            }
            composable(Screen.RideClassSelect.route) { entry ->
                // RH-023: satu ViewModel untuk seluruh alur booking. Instance
                // per-route membuat daftar kelas kosong tepat setelah kelas
                // dimuat di layar sebelumnya.
                val bookingEntry = remember(entry) { navController.getBackStackEntry(Screen.RideHome.route) }
                RideClassSelectScreen(
                    onBackClick = { navController.popBackStack() },
                    onClassSelected = { navController.navigate(Screen.RideConfirm.route) },
                    viewModel = hiltViewModel(bookingEntry),
                )
            }
            composable(Screen.RideConfirm.route) { entry ->
                val isOnline by rememberNetworkAvailable()
                val bookingEntry = remember(entry) { navController.getBackStackEntry(Screen.RideHome.route) }
                RideConfirmScreen(
                    isOnline = isOnline,
                    onBackClick = { navController.popBackStack() },
                    onBooked = { orderId ->
                        navController.navigate(Screen.RideSearching.createRoute(orderId)) {
                            popUpTo(Screen.RideHome.route)
                        }
                    },
                    viewModel = hiltViewModel(bookingEntry),
                )
            }
            composable(Screen.RideSearching.route) { entry ->
                val orderId = entry.arguments?.getString("orderId").orEmpty()
                // RH-024 C5/C6: satu ViewModel memegang stage server, dipakai
                // bersama untuk perpindahan layar dan pembatalan (RH-025 C12).
                val stageViewModel: RideStageViewModel = hiltViewModel()
                val state by stageViewModel.uiState.collectAsState()
                val cancelState by stageViewModel.cancelState.collectAsState()
                val isOnline by rememberNetworkAvailable()
                LaunchedEffect(orderId) { stageViewModel.start(orderId) }
                LaunchedEffect(state.stage) {
                    val route = when (state.stage) {
                        RideFlowResolver.RideStage.DRIVER_FOUND,
                        RideFlowResolver.RideStage.WAITING_ARRIVAL,
                        RideFlowResolver.RideStage.ARRIVED,
                        -> Screen.RideDriverFound.createRoute(orderId)
                        RideFlowResolver.RideStage.ON_TRIP -> Screen.Tracking.createRoute(orderId)
                        RideFlowResolver.RideStage.COMPLETE -> Screen.RideComplete.createRoute(orderId)
                        else -> null
                    }
                    if (route != null) {
                        navController.navigate(route) { popUpTo(Screen.RideHome.route) }
                    }
                }
                LaunchedEffect(cancelState.cancelled) {
                    if (cancelState.cancelled) {
                        navController.popBackStack(Screen.RideHome.route, inclusive = true)
                    }
                }
                RideSearchingScreen(
                    orderId = orderId,
                    onBackClick = { navController.popBackStack() },
                    onCancelConfirmed = { reasonId -> stageViewModel.cancelRide(orderId, reasonId) },
                    onNoDriver = {
                        navController.popBackStack(Screen.RideHome.route, inclusive = true)
                    },
                    stage = state.stage,
                    cancelSubmitting = cancelState.submitting,
                    cancelError = cancelState.errorMessage,
                    isOnline = isOnline,
                )
            }
            composable(Screen.RideDriverFound.route) { entry ->
                val orderId = entry.arguments?.getString("orderId").orEmpty()
                // RH-024 C6: data driver dan PIN datang dari server, bukan
                // parameter navigasi kosong.
                val stageViewModel: RideStageViewModel = hiltViewModel()
                val state by stageViewModel.uiState.collectAsState()
                val cancelState by stageViewModel.cancelState.collectAsState()
                val isOnline by rememberNetworkAvailable()
                LaunchedEffect(orderId) { stageViewModel.start(orderId) }
                LaunchedEffect(cancelState.cancelled) {
                    if (cancelState.cancelled) {
                        navController.popBackStack(Screen.RideHome.route, inclusive = true)
                    }
                }
                DriverFoundScreen(
                    orderId = orderId,
                    driverName = state.driverName,
                    driverRating = state.driverRating,
                    vehiclePlate = state.vehiclePlate,
                    vehicleModel = state.vehicleModel,
                    vehicleColor = null,
                    boardingPin = state.boardingPin,
                    etaMinutes = state.etaMinutes,
                    onBackClick = { navController.popBackStack() },
                    onCallClick = { navController.navigate(Screen.InAppCall.createRoute(orderId, null)) },
                    onChatClick = { navController.navigate(Screen.Chat.createRoute(orderId, null)) },
                    onTripStarted = { navController.navigate(Screen.Tracking.createRoute(orderId)) },
                    // Tautan share dibuat server (RH-011) dan diambil dari sisi
                    // tracking yang sudah memegang token; tidak ada sistem kedua.
                    onShareTripClick = { navController.navigate(Screen.Tracking.createRoute(orderId)) },
                    onCancelConfirmed = { reasonId -> stageViewModel.cancelRide(orderId, reasonId) },
                    stage = state.stage,
                    cancelSubmitting = cancelState.submitting,
                    cancelError = cancelState.errorMessage,
                    isOnline = isOnline,
                    // F8: persetujuan dan indikator rekaman audio dua pihak.
                    audio = state.audio,
                    audioConsentSubmitting = state.audioConsentSubmitting,
                    audioConsentError = state.audioConsentError,
                    onAudioConsentClick = { stageViewModel.consentToRecording(orderId) },
                )
            }
            composable(Screen.RideComplete.route) { entry ->
                val orderId = entry.arguments?.getString("orderId").orEmpty()
                // RH-024 C9: tarif final = nilai settlement server.
                val stageViewModel: RideStageViewModel = hiltViewModel()
                val state by stageViewModel.uiState.collectAsState()
                LaunchedEffect(orderId) { stageViewModel.start(orderId) }
                RideCompleteScreen(
                    orderId = orderId,
                    finalTotalIdr = state.finalTotalIdr,
                    // L6: struk terperinci dari server; null = belum terbit.
                    receipt = state.receipt,
                    onBackClick = { navController.popBackStack() },
                    // Rating dan tip adalah dialog yang sudah ada di layar
                    // tracking (rule 13: jangan duplikasi).
                    onRateClick = { navController.navigate(Screen.Tracking.createRoute(orderId)) },
                    onTipClick = { navController.navigate(Screen.Tracking.createRoute(orderId)) },
                    // RH-025 C21: barang tertinggal memakai dispute yang sudah ada
                    // di detail order; bantuan memakai jalur Support (RH-017).
                    onReportLostItemClick = {
                        navController.navigate(Screen.OrderDetail.createRoute(orderId))
                    },
                    onGetHelpClick = {
                        navController.navigate(Screen.Support.route) { launchSingleTop = true }
                    },
                )
            }
            composable(Screen.RideEmergencyContacts.route) {
                RideEmergencyContactsScreen(onBackClick = { navController.popBackStack() })
            }
            composable(
                route = Screen.Aggregator.route,
                arguments = listOf(
                    navArgument("mode") { type = NavType.StringType; defaultValue = "aggregator" }
                )
            ) {
                val aggregatorViewModel: BookingViewModel = hiltViewModel()
                AggregatorScreen(
                    viewModel = aggregatorViewModel,
                    onBackClick = { navController.popBackStack() },
                    onHelpClick = { navController.navigate(Screen.Support.route) { launchSingleTop = true } },
                    onBookingSuccess = { orderId ->
                        navController.navigate(Screen.AggregatorEResi.createRoute(orderId)) {
                            popUpTo(Screen.Dashboard.route)
                        }
                    }
                )
            }

            composable(
                route = Screen.AggregatorEResi.route,
                arguments = listOf(
                    navArgument("orderId") { type = NavType.StringType }
                )
            ) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId").orEmpty()
                val eResiViewModel: com.tembus.customer.ui.screens.booking.AggregatorEResiViewModel = hiltViewModel()
                com.tembus.customer.ui.screens.booking.AggregatorEResiScreen(
                    orderId = orderId,
                    viewModel = eResiViewModel,
                    onBackClick = { navController.popBackStack() },
                    onNavigateHome = {
                        navController.popBackStack(Screen.Dashboard.route, inclusive = false)
                            ?: navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                    }
                )
            }

            composable(Screen.History.route) {
                val historyViewModel: OrderHistoryViewModel = hiltViewModel()
                OrderHistoryScreen(
                    viewModel = historyViewModel,
                    onBackClick = { navController.popBackStack() },
                    onOrderClick = { orderId -> navController.navigate(Screen.OrderDetail.createRoute(orderId)) },
                    onReorderNavigate = { navController.navigate(Screen.FoodCart.route) },
                    onTrackClick = openCustomerTracking,
                    onChatClick = { orderId -> navController.navigate(Screen.Chat.createRoute(orderId, null)) },
                    onCallClick = { orderId, name -> navController.navigate(Screen.InAppCall.createRoute(orderId, name)) },
                    onSearchClick = { navController.navigate(Screen.UniversalSearch.route) },
                    onHomeClick = {
                        navController.popBackStack(Screen.Dashboard.route, inclusive = false)
                            ?: navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                    },
                    onMessagesClick = { navController.navigate(Screen.Messages.route) },
                    onNotificationsClick = { navController.navigate(Screen.Notifications.route) },
                    onProfileClick = { navController.navigate(Screen.Profile.route) },
                )
            }

            composable(Screen.ServiceCategory.route) {
                val initialPhotos = restoreServicePhotos(navController.previousBackStackEntry?.savedStateHandle)
                ServiceCategoryScreen(
                    onBackClick = { navController.popBackStack() },
                    initialPhotos = initialPhotos,
                    onCategorySelected = { category, photos, routeSelection ->
                        // Towing landing already captures the vehicle choice. Do not ask for
                        // the same choice a second time; keep the canonical subtype for the
                        // quote/courier flow. Tambal ban keeps the existing selector route.
                        if (category == "towing_motor" || category == "towing_mobil") {
                            stageServicePhotos(navController.currentBackStackEntry?.savedStateHandle, photos)
                            routeSelection.pickup?.let { point ->
                                navController.currentBackStackEntry?.savedStateHandle?.set("towing_pickup_label", point.label)
                                navController.currentBackStackEntry?.savedStateHandle?.set("towing_pickup_lat", point.latitude)
                                navController.currentBackStackEntry?.savedStateHandle?.set("towing_pickup_lng", point.longitude)
                            }
                            routeSelection.dropoff?.let { point ->
                                navController.currentBackStackEntry?.savedStateHandle?.set("towing_dropoff_label", point.label)
                                navController.currentBackStackEntry?.savedStateHandle?.set("towing_dropoff_lat", point.latitude)
                                navController.currentBackStackEntry?.savedStateHandle?.set("towing_dropoff_lng", point.longitude)
                            }
                            navController.currentBackStackEntry?.savedStateHandle?.set(
                                "towing_conditions",
                                ArrayList(routeSelection.conditions),
                            )
                            navController.currentBackStackEntry?.savedStateHandle?.set(
                                "towing_notes",
                                routeSelection.notes,
                            )
                            navController.navigate(Screen.ServiceBooking.createRoute(category))
                        } else {
                            stageServicePhotos(navController.currentBackStackEntry?.savedStateHandle, photos)
                            navController.navigate(Screen.SubTypeSelector.createRoute(category))
                        }
                    }
                )
            }

            composable(
                route = Screen.SubTypeSelector.route,
                arguments = listOf(navArgument("category") { type = NavType.StringType })
            ) { backStackEntry ->
                val category = backStackEntry.arguments?.getString("category") ?: "tambal_ban"
                SubTypeSelectorScreen(
                    category = category,
                    onBackClick = { navController.popBackStack() },
                    onSubTypeSelected = { subType -> navController.navigate(Screen.ServiceBooking.createRoute(subType)) }
                )
            }

            composable(
                route = Screen.ServiceBooking.route,
                arguments = listOf(
                    navArgument("serviceSubType") { type = NavType.StringType },
                    navArgument("courierId") { type = NavType.StringType; nullable = true; defaultValue = null },
                    navArgument("courierPrice") { type = NavType.StringType; nullable = true; defaultValue = null },
                    navArgument("courierName") { type = NavType.StringType; nullable = true; defaultValue = null },
                    navArgument("courierRating") { type = NavType.StringType; nullable = true; defaultValue = null }
                )
            ) { backStackEntry ->
                val serviceSubType = backStackEntry.arguments?.getString("serviceSubType") ?: "tambal_ban_motor"
                val courierId = backStackEntry.arguments?.getString("courierId")
                val courierPrice = backStackEntry.arguments?.getString("courierPrice")?.toLongOrNull()
                // UIUX-2026-003: courierName dikirim ter-encode (URLEncoder, spasi jadi '+').
                // Decode seperti rute Chat agar nama tampil benar ("Andri Pratama").
                val courierName = backStackEntry.arguments?.getString("courierName")?.let { raw ->
                    runCatching { java.net.URLDecoder.decode(raw, "UTF-8") }.getOrDefault(raw)
                }
                val courierRating = backStackEntry.arguments?.getString("courierRating")?.toDoubleOrNull()
                val initialPhotos = restoreServicePhotos(navController.previousBackStackEntry?.savedStateHandle)
                val initialDraft = restoreServiceRequestDraft(navController.previousBackStackEntry?.savedStateHandle)
                val routeHandle = navController.previousBackStackEntry?.savedStateHandle
                val initialPickup = routeHandle?.get<String>("towing_pickup_label")?.let { label ->
                    TowingRoutePoint(
                        label = label,
                        latitude = routeHandle.get<Double>("towing_pickup_lat") ?: 0.0,
                        longitude = routeHandle.get<Double>("towing_pickup_lng") ?: 0.0,
                    )
                }
                val initialDropoff = routeHandle?.get<String>("towing_dropoff_label")?.let { label ->
                    TowingRoutePoint(
                        label = label,
                        latitude = routeHandle.get<Double>("towing_dropoff_lat") ?: 0.0,
                        longitude = routeHandle.get<Double>("towing_dropoff_lng") ?: 0.0,
                    )
                }
                val initialTowingConditions = routeHandle?.get<ArrayList<String>>("towing_conditions")?.toList().orEmpty()
                val initialTowingNotes = routeHandle?.get<String>("towing_notes").orEmpty()
                ServiceBookingScreen(
                    serviceSubType = serviceSubType,
                    courierId = courierId,
                    courierPrice = courierPrice,
                    courierName = courierName ?: "",
                    courierRating = courierRating ?: 0.0,
                    initialPhotos = initialPhotos,
                    initialDamageType = initialDraft.damageType,
                    initialNotes = initialDraft.notes,
                    initialRequestedHoleCount = initialDraft.requestedHoleCount,
                    initialTowingConditions = initialTowingConditions,
                    initialTowingNotes = initialTowingNotes,
                    initialPickup = initialPickup,
                    initialDropoff = initialDropoff,
                    onBackClick = { navController.popBackStack() },
                    onSelectCourierClick = { lat, lng -> navController.navigate(Screen.NearbyCouriers.createRoute(serviceSubType, lat, lng)) },
                    onBookingSuccess = { orderId ->
                        // Roadside/towing menggunakan order lifecycle yang sama:
                        // pending_payment -> payment confirmation -> dispatch.
                        navController.navigate(Screen.Payment.createRoute(orderId, serviceSubType)) {
                            popUpTo(Screen.Dashboard.route)
                        }
                    }
                )
            }

            composable(
                route = Screen.NearbyCouriers.route,
                arguments = listOf(
                    navArgument("serviceSubType") { type = NavType.StringType },
                    navArgument("lat") { type = NavType.StringType },
                    navArgument("lng") { type = NavType.StringType }
                )
            ) { backStackEntry ->
                val serviceSubType = backStackEntry.arguments?.getString("serviceSubType") ?: ""
                val lat = backStackEntry.arguments?.getString("lat")?.toDoubleOrNull() ?: 0.0
                val lng = backStackEntry.arguments?.getString("lng")?.toDoubleOrNull() ?: 0.0
                val draftPhotos = restoreServicePhotos(navController.previousBackStackEntry?.savedStateHandle)
                val draft = restoreServiceRequestDraft(navController.previousBackStackEntry?.savedStateHandle)
                NearbyCouriersScreen(
                    serviceSubType = serviceSubType,
                    customerLat = lat,
                    customerLng = lng,
                    onBackClick = { navController.popBackStack() },
                    onCourierSelected = { courierId, _, _, _ ->
                        // Figma roadside flow: pilih penawaran -> profil mitra -> kunci tarif/booking.
                        // Detail mengambil harga, foto, kendaraan, sertifikasi, dan performa dari API berdasarkan courierId.
                        stageServicePhotos(navController.currentBackStackEntry?.savedStateHandle, draftPhotos)
                        stageServiceRequestDraft(
                            navController.currentBackStackEntry?.savedStateHandle,
                            draft.damageType,
                            draft.notes,
                            draft.requestedHoleCount,
                        )
                        navController.navigate(Screen.CourierDetail.createRoute(serviceSubType = serviceSubType, courierId = courierId, lat = lat, lng = lng))
                    }
                )
            }

            composable(
                route = Screen.ServiceTracking.route,
                arguments = listOf(
                    navArgument("orderId") { type = NavType.StringType },
                    navArgument("serviceSubType") { type = NavType.StringType }
                )
            ) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId").orEmpty()
                val serviceSubType = backStackEntry.arguments?.getString("serviceSubType").orEmpty()
                ServiceTrackingScreen(
                    orderId = orderId,
                    serviceSubType = serviceSubType,
                    onBackClick = { navController.popBackStack() },
                    onChatClick = { id -> navController.navigate(Screen.Chat.createRoute(id, null)) },
                    onCallClick = { id -> navController.navigate(Screen.InAppCall.createRoute(id, null, "outgoing")) },
                    onReportClick = { id -> navController.navigate(Screen.OrderDetail.createRoute(id)) }
                )
            }

            composable(
                route = Screen.ServiceReport.route,
                arguments = listOf(
                    navArgument("orderId") { type = NavType.StringType },
                    navArgument("serviceSubType") { type = NavType.StringType }
                )
            ) { backStackEntry ->
                ServiceReportScreen(
                    orderId = backStackEntry.arguments?.getString("orderId").orEmpty(),
                    serviceSubType = backStackEntry.arguments?.getString("serviceSubType").orEmpty(),
                    onBackClick = { navController.popBackStack() }
                )
            }

            // ============================================================
            // TAMBAL BAN HOME + DETAIL + SEARCH (design Stitch UI/UX)
            // ============================================================
            composable(Screen.TambalBanHome.route) {
                TambalBanHomeScreen(
                    onBackClick = { navController.popBackStack() },
                    onServiceSelected = { serviceSubType, photos, problemLabels, notes, requestedHoleCount, lat, lng ->
                        stageServicePhotos(navController.currentBackStackEntry?.savedStateHandle, photos)
                        stageServiceRequestDraft(
                            navController.currentBackStackEntry?.savedStateHandle,
                            problemLabels.joinToString("; "),
                            notes,
                            requestedHoleCount,
                        )
                        if (serviceSubType.startsWith("towing")) {
                            // The Figma emergency flow is the canonical towing entry point.
                            // Keep the legacy booking route for tire-repair subtypes only.
                            navController.navigate(Screen.ServiceCategory.route)
                        } else if (lat != 0.0 && lng != 0.0) {
                            // Figma's primary Tambal Ban CTA opens the live technician offers.
                            // The selected problem and notes travel with the draft; quote/payment
                            // remain authoritative in the later booking step.
                            navController.navigate(Screen.NearbyCouriers.createRoute(serviceSubType, lat, lng))
                        } else {
                            navController.navigate(Screen.ServiceBooking.createRoute(serviceSubType))
                        }
                    },
                    onCourierSelected = { courier, photos, problemLabels, notes, requestedHoleCount, lat, lng ->
                        stageServicePhotos(navController.currentBackStackEntry?.savedStateHandle, photos)
                        stageServiceRequestDraft(
                            navController.currentBackStackEntry?.savedStateHandle,
                            problemLabels.joinToString("; "),
                            notes,
                            requestedHoleCount,
                        )
                        navController.navigate(
                            Screen.CourierDetail.createRoute(
                                courier.courierId,
                                courier.serviceSubType,
                                lat,
                                lng,
                            )
                        )
                    },
                    onSearchClick = { lat, lng ->
                        navController.navigate(Screen.TambalBanSearch.createRoute(lat, lng))
                    }
                )
            }

            composable(
                route = Screen.CourierDetail.route,
                arguments = listOf(
                    navArgument("courierId") { type = NavType.StringType },
                    navArgument("serviceSubType") { type = NavType.StringType; defaultValue = "tambal_ban_motor" },
                    navArgument("lat") { type = NavType.StringType; defaultValue = "0" },
                    navArgument("lng") { type = NavType.StringType; defaultValue = "0" }
                )
            ) { backStackEntry ->
                val courierId = backStackEntry.arguments?.getString("courierId") ?: ""
                val serviceSubType = backStackEntry.arguments?.getString("serviceSubType") ?: "tambal_ban_motor"
                val lat = backStackEntry.arguments?.getString("lat")?.toDoubleOrNull() ?: 0.0
                val lng = backStackEntry.arguments?.getString("lng")?.toDoubleOrNull() ?: 0.0
                CourierDetailScreen(
                    courierId = courierId,
                    serviceSubType = serviceSubType,
                    lat = lat,
                    lng = lng,
                    onBackClick = { navController.popBackStack() },
                    onBookClick = { courierId, price, name, rating ->
                        val previousHandle = navController.previousBackStackEntry?.savedStateHandle
                        stageServicePhotos(
                            navController.currentBackStackEntry?.savedStateHandle,
                            restoreServicePhotos(previousHandle),
                        )
                        val draft = restoreServiceRequestDraft(previousHandle)
                        stageServiceRequestDraft(
                            navController.currentBackStackEntry?.savedStateHandle,
                            draft.damageType,
                            draft.notes,
                            draft.requestedHoleCount,
                        )
                        navController.navigate(Screen.ServiceBooking.createRoute(serviceSubType, courierId, price, name, rating))
                    }
                )
            }

            composable(
                route = Screen.TambalBanSearch.route,
                arguments = listOf(
                    navArgument("lat") { type = NavType.StringType },
                    navArgument("lng") { type = NavType.StringType },
                    navArgument("serviceSubType") { type = NavType.StringType; defaultValue = "tambal_ban_motor" }
                )
            ) { backStackEntry ->
                val lat = backStackEntry.arguments?.getString("lat")?.toDoubleOrNull() ?: 0.0
                val lng = backStackEntry.arguments?.getString("lng")?.toDoubleOrNull() ?: 0.0
                val serviceSubType = backStackEntry.arguments?.getString("serviceSubType") ?: "tambal_ban_motor"
                TambalBanSearchScreen(
                    lat = lat,
                    lng = lng,
                    serviceSubType = serviceSubType,
                    onBackClick = { navController.popBackStack() },
                    onCourierSelected = { courierId, price ->
                        navController.navigate(Screen.ServiceBooking.createRoute(serviceSubType, courierId, price))
                    }
                )
            }

            composable(Screen.Notifications.route) {
                NotificationCenterScreen(
                    onBackClick = { navController.popBackStack() },
                    onOpenChat = { orderId -> navController.navigate(Screen.Chat.createRoute(orderId, null)) },
                    onOpenOrder = { orderId -> navController.navigate(Screen.OrderDetail.createRoute(orderId)) },
                    onOpenPromo = { promoCode -> navController.navigate(Screen.Booking.createRoute(open = null, promoCode = promoCode)) },
                    onOpenSupport = { navController.navigate(Screen.Support.route) { launchSingleTop = true } },
                    onHomeClick = {
                        navController.popBackStack(Screen.Dashboard.route, inclusive = false)
                            ?: navController.navigate(Screen.Dashboard.route) { launchSingleTop = true }
                    },
                    onHistoryClick = { navController.navigate(Screen.History.route) },
                    onMessagesClick = { navController.navigate(Screen.Messages.route) },
                    onProfileClick = { navController.navigate(Screen.Profile.route) },
                )
            }

            composable(Screen.Promos.route) {
                PromoCenterScreen(
                    onBackClick = { navController.popBackStack() },
                    onUsePromo = { code ->
                        navController.navigate(Screen.Booking.createRoute(promoCode = code))
                    }
                )
            }

            composable(Screen.Support.route) {
                SupportScreen(
                    onBackClick = { navController.popBackStack() },
                    onOpenOrder = { orderId ->
                        navController.navigate(Screen.OrderDetail.createRoute(orderId))
                    }
                )
            }

            composable(Screen.OrderDetail.route, arguments = listOf(navArgument("orderId") { type = NavType.StringType })) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId") ?: ""
                val detailViewModel: OrderDetailViewModel = hiltViewModel()
                OrderDetailScreen(
                    orderId = orderId,
                    viewModel = detailViewModel,
                    onBackClick = { navController.popBackStack() },
                    onTrackClick = { trackedId ->
                        val currentOrder = (detailViewModel.uiState.value as? com.tembus.customer.ui.screens.detail.OrderDetailUiState.Success)?.order
                        if (currentOrder != null) openCustomerTracking(currentOrder)
                        else navController.navigate(Screen.Tracking.createRoute(trackedId))
                    },
                    onPaymentClick = { id, subtype ->
                        navController.navigate(Screen.Payment.createRoute(id, subtype))
                    },
                    onChatClick = { id, name -> navController.navigate(Screen.Chat.createRoute(id, name)) }
                )
            }

            composable(
                route = Screen.Payment.route,
                arguments = listOf(
                    navArgument("orderId") { type = NavType.StringType },
                    navArgument("serviceSubType") { type = NavType.StringType; nullable = true; defaultValue = "" }
                )
            ) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId").orEmpty()
                val serviceSubType = backStackEntry.arguments?.getString("serviceSubType").orEmpty()
                PaymentScreen(
                    orderId = orderId,
                    onClose = { navController.popBackStack() },
                    onPaymentSuccess = {
                        if (serviceSubType.isNotBlank()) {
                            if (serviceSubType == "aggregator") {
                                navController.navigate(Screen.AggregatorEResi.createRoute(orderId)) {
                                    popUpTo(Screen.Payment.route) { inclusive = true }
                                }
                            } else {
                                navController.navigate(Screen.ServiceTracking.createRoute(orderId, serviceSubType)) {
                                    popUpTo(Screen.Payment.route) { inclusive = true }
                                }
                            }
                        } else {
                            navController.navigate(Screen.Tracking.createRoute(orderId)) {
                                popUpTo(Screen.Payment.route) { inclusive = true }
                            }
                        }
                    }
                )
            }

            composable(Screen.Tracking.route, arguments = listOf(navArgument("orderId") { type = NavType.StringType }), deepLinks = listOf(navDeepLink { uriPattern = "tembus://orders/{orderId}/tracking" })) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId") ?: ""
                val trackingViewModel: TrackingViewModel = hiltViewModel()
                val courierRatingViewModel: CourierRatingViewModel = hiltViewModel()
                val merchantRatingViewModel: MerchantRatingViewModel = hiltViewModel()
                val tipViewModel: TipViewModel = hiltViewModel()
                TrackingScreen(
                    orderId = orderId,
                    viewModel = trackingViewModel,
                    onBackClick = { navController.popBackStack() },
                    onChatClick = { id, name -> navController.navigate(Screen.Chat.createRoute(id, name)) },
                    onCallClick = { id, name -> navController.navigate(Screen.InAppCall.createRoute(id, name, "outgoing")) },
                    onPayClick = { navController.navigate(Screen.Payment.createRoute(orderId)) },
                    onServiceTrackingRedirect = openCustomerTrackingByFields,
                    ratingViewModel = courierRatingViewModel,
                    merchantRatingViewModel = merchantRatingViewModel,
                    tipViewModel = tipViewModel
                )
            }

            composable(Screen.Chat.route, arguments = listOf(navArgument("orderId") { type = NavType.StringType }, navArgument("name") { type = NavType.StringType; nullable = true; defaultValue = "" }), deepLinks = listOf(navDeepLink { uriPattern = "tembus://orders/{orderId}/chat" })) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId") ?: ""
                val rawName = backStackEntry.arguments?.getString("name") ?: ""
                val courierName = if (rawName.isNotBlank()) java.net.URLDecoder.decode(rawName, "UTF-8") else null
                val chatVm: ChatViewModel = hiltViewModel()
                ChatScreen(orderId = orderId, courierName = courierName, onInAppCallClick = { navController.navigate(Screen.InAppCall.createRoute(orderId, courierName, "outgoing")) }, onBackClick = { navController.popBackStack() }, onOrderDetailClick = { detailOrderId -> navController.navigate(Screen.OrderDetail.createRoute(detailOrderId)) }, viewModel = chatVm)
            }

            composable(Screen.InAppCall.route, arguments = listOf(navArgument("orderId") { type = NavType.StringType }, navArgument("name") { type = NavType.StringType; nullable = true; defaultValue = "" }, navArgument("state") { type = NavType.StringType; nullable = true; defaultValue = "outgoing" }, navArgument("callId") { type = NavType.StringType; nullable = true; defaultValue = "" })) { backStackEntry ->
                val orderId = backStackEntry.arguments?.getString("orderId") ?: ""
                val rawName = backStackEntry.arguments?.getString("name") ?: ""
                val rawState = backStackEntry.arguments?.getString("state") ?: "outgoing"
                val rawCallId = backStackEntry.arguments?.getString("callId") ?: ""
                val targetName = if (rawName.isNotBlank()) java.net.URLDecoder.decode(rawName, "UTF-8") else null
                InAppCallScreen(orderId = orderId, targetName = targetName, initialState = InAppCallState.fromRoute(rawState), routeCallId = rawCallId.takeIf { it.isNotBlank() }, onBackClick = { navController.popBackStack() }, onOpenChat = { navController.navigate(Screen.Chat.createRoute(orderId, targetName)) { popUpTo(Screen.InAppCall.route) { inclusive = true } } })
            }
        }

        ForegroundNotificationBanner(
            notification = foregroundNotification,
            visible = foregroundNotification != null && currentRoute != Screen.Chat.route,
            onDismiss = { foregroundNotification = null },
            onOpen = { event ->
                foregroundNotification = null
                openForegroundNotification(navController, event)
            },
            modifier = Modifier.align(Alignment.TopCenter)
        )
        if (currentRoute == Screen.Dashboard.route && campaignDecision != null) {
            CampaignIntroScreen(
                decision = campaignDecision,
                onSkip = { onCampaignSkip(campaignDecision) },
                onDismiss = { onCampaignDismiss(campaignDecision) },
                onAssetError = { onCampaignAssetError(campaignDecision) },
                modifier = Modifier.align(Alignment.Center),
            )
        }
    }
}

private fun openForegroundNotification(
    navController: NavHostController,
    event: NotificationRealtimeEvent
) {
    val orderId = event.orderId.orEmpty()
    val deepLink = event.deepLink.orEmpty()
    val promoCode = runCatching { Uri.parse(deepLink).getQueryParameter("promo") }.getOrNull()

    when {
        event.target == "customer_order_detail" && orderId.isNotBlank() -> {
            navController.navigate(Screen.OrderDetail.createRoute(orderId)) { launchSingleTop = false }
        }
        event.category == "message" && orderId.isNotBlank() -> {
            navController.navigate(Screen.Chat.createRoute(orderId, null)) { launchSingleTop = true }
        }
        deepLink.contains("/chat") && orderId.isNotBlank() -> {
            navController.navigate(Screen.Chat.createRoute(orderId, null)) { launchSingleTop = true }
        }
        event.category == "activity" && orderId.isNotBlank() -> {
            navController.navigate(Screen.Tracking.createRoute(orderId)) { launchSingleTop = true }
        }
        deepLink.startsWith("tembus://booking") -> {
            navController.navigate(Screen.Booking.createRoute(open = null, promoCode = promoCode)) { launchSingleTop = true }
        }
        event.category == "promo" -> {
            navController.navigate(Screen.Booking.createRoute(open = null, promoCode = promoCode)) { launchSingleTop = true }
        }
        else -> {
            navController.navigate(Screen.Notifications.route) { launchSingleTop = true }
        }
    }
}

@Composable
private fun ForegroundNotificationBanner(
    notification: NotificationRealtimeEvent?,
    visible: Boolean,
    onDismiss: () -> Unit,
    onOpen: (NotificationRealtimeEvent) -> Unit,
    modifier: Modifier = Modifier
) {
    AnimatedVisibility(
        visible = visible && notification != null,
        enter = slideInVertically(initialOffsetY = { -it }) + fadeIn(),
        exit = slideOutVertically(targetOffsetY = { -it }) + fadeOut(),
        modifier = modifier
            .fillMaxWidth()
            .statusBarsPadding()
            .padding(horizontal = 16.dp, vertical = 12.dp)
    ) {
        val event = notification ?: return@AnimatedVisibility
        Card(
            modifier = Modifier
                .fillMaxWidth()
                .clickable { onOpen(event) },
            shape = RoundedCornerShape(22.dp),
            colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            elevation = CardDefaults.cardElevation(defaultElevation = 10.dp)
        ) {
            Row(
                modifier = Modifier.padding(14.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(CircleShape)
                        .background(
                            when (event.category) {
                                "message" -> Color(0xFFE8F6EE)
                                "promo" -> Color(0xFFFFF3E3)
                                else -> Color(0xFFEAF2FF)
                            }
                        ),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        imageVector = when (event.category) {
                            "message" -> Icons.Default.ChatBubbleOutline
                            "promo" -> Icons.Default.LocalOffer
                            else -> Icons.Default.NotificationsActive
                        },
                        contentDescription = "",
                        tint = when (event.category) {
                            "promo" -> MaterialTheme.colorScheme.tertiary
                            else -> MaterialTheme.colorScheme.primary
                        }
                    )
                }
                androidx.compose.foundation.layout.Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(
                        event.title,
                        color = MaterialTheme.colorScheme.onSurface,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.ExtraBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Text(
                        event.body.ifBlank { "Buka untuk melihat detail terbaru." },
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        fontSize = 12.sp,
                        lineHeight = 16.sp,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                Text(
                    "Buka",
                    color = MaterialTheme.colorScheme.primary,
                    fontSize = 12.sp,
                    fontWeight = FontWeight.ExtraBold,
                    modifier = Modifier
                        .clip(RoundedCornerShape(999.dp))
                        .clickable { onOpen(event) }
                        .padding(horizontal = 10.dp, vertical = 6.dp)
                )
                Box(
                    modifier = Modifier
                        .size(24.dp)
                        .clip(CircleShape)
                        .clickable { onDismiss() },
                    contentAlignment = Alignment.Center
                ) {
                    Icon(Icons.Default.Close, contentDescription = "", tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(16.dp))
                }
            }
        }
    }
}
