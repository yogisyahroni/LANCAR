package com.tembus.customer.ui.navigation

sealed class Screen(val route: String) {
    object Onboarding : Screen("onboarding")
    object AuthGraph : Screen("auth_graph")
    object Dashboard : Screen("dashboard")
    object UniversalSearch : Screen("universal-search")
    object Booking : Screen("booking?open={open}&promo={promo}") {
        fun createRoute(open: String? = null, promoCode: String? = null): String {
            val query = mutableListOf<String>()
            if (!open.isNullOrBlank()) {
                query += "open=${java.net.URLEncoder.encode(open, "UTF-8")}"
            }
            if (!promoCode.isNullOrBlank()) {
                query += "promo=${java.net.URLEncoder.encode(promoCode, "UTF-8")}"
            }
            return if (query.isEmpty()) "booking" else "booking?${query.joinToString("&")}"
        }
    }
    object Aggregator : Screen("aggregator?mode={mode}") {
        fun createRoute(): String = "aggregator?mode=aggregator"
    }
    object AggregatorEResi : Screen("aggregator/e-resi/{orderId}") {
        fun createRoute(orderId: String) = "aggregator/e-resi/$orderId"
    }

    // RH-022..RH-024 (paket 06): alur ride-hailing.
    object RideHome : Screen("ride-home")
    object RideClassSelect : Screen("ride-class-select")
    object RideConfirm : Screen("ride-confirm")
    object RideSearching : Screen("ride-searching/{orderId}") {
        fun createRoute(orderId: String) = "ride-searching/$orderId"
    }
    object RideDriverFound : Screen("ride-driver-found/{orderId}") {
        fun createRoute(orderId: String) = "ride-driver-found/$orderId"
    }
    object RideComplete : Screen("ride-complete/{orderId}") {
        fun createRoute(orderId: String) = "ride-complete/$orderId"
    }
    object RideEmergencyContacts : Screen("ride-emergency-contacts")
    object History : Screen("history")
    object Business : Screen("business")
    object Messages : Screen("messages")
    object Profile : Screen("profile")
    object Support : Screen("support")
    object AddressBook : Screen("address-book")
    object WalletTopUp : Screen("wallet-topup")
    object PaymentMethods : Screen("payment-methods")
    object Notifications : Screen("notifications")
    object Promos : Screen("promos")
    
    // Details
    object Tracking : Screen("tracking/{orderId}") {
        fun createRoute(orderId: String) = "tracking/$orderId"
    }
    object OrderDetail : Screen("detail/{orderId}") {
        fun createRoute(orderId: String) = "detail/$orderId"
    }
    object Payment : Screen("payment/{orderId}?serviceSubType={serviceSubType}") {
        fun createRoute(orderId: String, serviceSubType: String? = null): String {
            val subtype = serviceSubType?.takeIf { it.isNotBlank() }?.let {
                "?serviceSubType=${java.net.URLEncoder.encode(it, "UTF-8")}"
            }.orEmpty()
            return "payment/$orderId$subtype"
        }
    }
    object Chat : Screen("chat/{orderId}?name={name}") {
        fun createRoute(orderId: String, name: String?): String {
            val encName = if (name != null) java.net.URLEncoder.encode(name, "UTF-8") else ""
            return "chat/$orderId?name=$encName"
        }
    }
    object InAppCall : Screen("call/{orderId}?name={name}&state={state}&callId={callId}") {
        fun createRoute(orderId: String, name: String?, state: String = "outgoing", callId: String? = null): String {
            val encName = if (name != null) java.net.URLEncoder.encode(name, "UTF-8") else ""
            val encState = java.net.URLEncoder.encode(state, "UTF-8")
            val encCallId = if (callId != null) java.net.URLEncoder.encode(callId, "UTF-8") else ""
            return "call/$orderId?name=$encName&state=$encState&callId=$encCallId"
        }
    }
    
    // Tambal Ban & Towing
    object NearbyCouriers : Screen("nearby-couriers/{serviceSubType}/{lat}/{lng}") {
        fun createRoute(serviceSubType: String, lat: Double, lng: Double): String {
            return "nearby-couriers/$serviceSubType/$lat/$lng"
        }
    }
    // UI/UX tambal ban — home + detail layanan + detail teknisi + search (design Stitch)
    object TambalBanHome : Screen("tambal-ban-home")
    object TambalBanSearch : Screen("tambal-ban-search/{lat}/{lng}?serviceSubType={serviceSubType}") {
        fun createRoute(lat: Double, lng: Double, serviceSubType: String = "tambal_ban_motor"): String {
            return "tambal-ban-search/$lat/$lng?serviceSubType=${java.net.URLEncoder.encode(serviceSubType, "UTF-8")}"
        }
    }
    object CourierDetail : Screen("courier-detail/{courierId}?serviceSubType={serviceSubType}&lat={lat}&lng={lng}") {
        fun createRoute(courierId: String, serviceSubType: String = "tambal_ban_motor", lat: Double = 0.0, lng: Double = 0.0): String {
            return "courier-detail/$courierId?serviceSubType=${java.net.URLEncoder.encode(serviceSubType, "UTF-8")}&lat=$lat&lng=$lng"
        }
    }
    object ServiceTracking : Screen("service-tracking/{orderId}/{serviceSubType}") {
        fun createRoute(orderId: String, serviceSubType: String): String {
            return "service-tracking/$orderId/$serviceSubType"
        }
    }
    object ServiceReport : Screen("service-report/{orderId}/{serviceSubType}") {
        fun createRoute(orderId: String, serviceSubType: String): String {
            return "service-report/$orderId/$serviceSubType"
        }
    }

    // Tambal Ban & Towing — Category Selection
    object ServiceCategory : Screen("service-category")
    object SubTypeSelector : Screen("sub-type-selector/{category}") {
        fun createRoute(category: String): String {
            return "sub-type-selector/$category"
        }
    }

    // Tambal Ban & Towing — Booking
    object ServiceBooking : Screen("service-booking/{serviceSubType}?courierId={courierId}&courierPrice={courierPrice}&courierName={courierName}&courierRating={courierRating}") {
        fun createRoute(
            serviceSubType: String,
            courierId: String? = null,
            courierPrice: Long? = null,
            courierName: String? = null,
            courierRating: Double? = null
        ): String {
            val base = "service-booking/$serviceSubType"
            val query = mutableListOf<String>()
            if (!courierId.isNullOrBlank()) {
                query += "courierId=${java.net.URLEncoder.encode(courierId, "UTF-8")}"
            }
            if (courierPrice != null && courierPrice > 0) {
                query += "courierPrice=$courierPrice"
            }
            if (!courierName.isNullOrBlank()) {
                query += "courierName=${java.net.URLEncoder.encode(courierName, "UTF-8")}"
            }
            if (courierRating != null && courierRating > 0) {
                query += "courierRating=$courierRating"
            }
            return if (query.isEmpty()) base else "$base?${query.joinToString("&")}"
        }
    }

    // FOOD-BIKE-055/056/057/075: Food Delivery
    object FoodHome : Screen("food-home")
    object FoodMerchantDetail : Screen("food-merchant/{merchantId}") {
        fun createRoute(merchantId: String) = "food-merchant/$merchantId"
    }
    object FoodCart : Screen("food-cart")
    object FoodCheckout : Screen("food-checkout")
    object FoodFavorites : Screen("food-favorites")

    // C7: Multi-bahasa
    object Language : Screen("language")

    // C8: Referral
    object Referral : Screen("referral")

    // C9: Loyalty
    object Loyalty : Screen("loyalty")
    object PrivacyTerms : Screen("privacy-terms")
}
