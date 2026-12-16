package com.tembus.customer.data.api

import com.tembus.customer.data.model.*
import com.tembus.customer.data.config.model.ExperienceBannerEventRequest
import com.tembus.customer.data.config.model.ExperienceBannerEventResponse
import com.tembus.customer.data.config.model.ExperienceManifestEnvelope
import kotlinx.serialization.json.JsonElement
import retrofit2.Response
import retrofit2.http.*

interface TEMBUSApiService {

    // Universal discovery. Search returns discovery metadata only; prices,
    // ratings, ETA and transaction truth stay in their owning services.
    @GET("api/v1/search")
    suspend fun universalSearch(
        @Query("q") query: String,
        @Query("market_code") marketCode: String? = null,
        @Query("locale") locale: String? = null,
        @Query("service") service: String? = null,
        @Query("open_now") openNow: Boolean? = null,
        @Query("lat") latitude: Double? = null,
        @Query("lng") longitude: Double? = null,
        @Query("radius_m") radiusM: Int? = null,
    ): Response<UniversalSearchEnvelope>

    @GET("api/v1/search/autocomplete")
    suspend fun universalSearchAutocomplete(
        @Query("q") query: String,
        @Query("market_code") marketCode: String? = null,
        @Query("locale") locale: String? = null,
    ): Response<UniversalAutocompleteEnvelope>

    // System Endpoints
    @GET("api/v1/system/latest-version")
    suspend fun getLatestVersion(
        @Query("type") type: String,
        @Query("market_code") marketCode: String? = null,
        @Query("platform") platform: String = "android",
        @Query("locale") locale: String? = null
    ): Response<AppVersion>

    @GET("api/v1/mobile/feature-flags")
    suspend fun getFeatureFlags(): Response<JsonElement>

    @GET("api/v1/experience/manifest")
    suspend fun getExperienceManifest(
        @Query("market_code") marketCode: String,
        @Query("locale") locale: String,
        @Query("surface") surface: String,
        @Query("app_version") appVersion: String,
        @Query("cohort") cohort: String? = null,
        @Query("experiment_ref") experimentRef: String? = null,
        @Header("If-None-Match") ifNoneMatch: String? = null,
    ): Response<ExperienceManifestEnvelope>

    /** Read-only market policy metadata. Legal documents stay server-approved. */
    @GET("api/v1/markets/config")
    suspend fun getPublicMarketConfig(
        @Query("market_code") marketCode: String,
        @Query("city_code") cityCode: String? = null,
    ): Response<ApiResponse<PublicMarketConfig>>

    @POST("api/v1/customer/experience/events")
    suspend fun recordCustomerExperienceEvent(
        @Body request: ExperienceBannerEventRequest,
    ): Response<ExperienceBannerEventResponse>

    @GET("api/v1/maps/config")
    suspend fun getMapsProviderConfig(
        @Query("scope") scope: String = "customer_mobile"
    ): Response<MapsProviderConfig>

    @GET("api/v1/config/runtime")
    suspend fun getPublicRuntimeConfigs(): Response<PublicRuntimeConfigsResponse>

    @GET("api/v1/maps/geocode")
    suspend fun geocodeAddress(
        @Query("query") query: String,
        @Query("scope") scope: String = "customer_mobile"
    ): Response<MapsGeocodeResponse>

    @GET("api/v1/maps/reverse-geocode")
    suspend fun reverseGeocodePoint(
        @Query("latitude") latitude: Double,
        @Query("longitude") longitude: Double,
        @Query("scope") scope: String = "customer_mobile"
    ): Response<MapsReverseGeocodeResponse>


    // Auth Endpoints

    @POST("api/v1/auth/otp/send")
    suspend fun requestOtpV1(@Body request: OtpV1Request): Response<AuthResponse>

    @POST("api/v1/auth/otp/verify")
    suspend fun loginV1(@Body request: LoginV1Request): Response<AuthResponse>

    @POST("api/v1/auth/customer/login/start")
    suspend fun startCustomerPasswordLogin(
        @Body request: CustomerPasswordLoginStartRequest
    ): Response<AuthResponse>

    @POST("api/v1/auth/customer/register/start")
    suspend fun startCustomerPasswordRegistration(
        @Body request: CustomerPasswordRegisterStartRequest
    ): Response<AuthResponse>

    @POST("api/v1/auth/password-reset/request")
    suspend fun requestPasswordReset(
        @Body request: PasswordResetRequest
    ): Response<PasswordResetResponse>

    @POST("api/v1/auth/password-reset/confirm")
    suspend fun confirmPasswordReset(
        @Body request: PasswordResetConfirmRequest
    ): Response<PasswordResetResponse>

    @POST("api/v1/auth/customer/google/start")
    suspend fun startGoogleAuth(
        @Body request: GoogleAuthStartRequest
    ): Response<GoogleAuthStartResponse>

    @POST("api/v1/auth/customer/google/complete")
    suspend fun completeGoogleAuth(
        @Body request: GoogleAuthCompleteRequest
    ): Response<GoogleAuthCompleteResponse>

    @POST("api/v1/auth/customer/otp/send")
    suspend fun sendCustomerOtp(
        @Body request: CustomerOtpSendRequest
    ): Response<CustomerOtpSendResponse>

    @POST("api/v1/auth/customer/otp/verify")
    suspend fun verifyCustomerOtp(
        @Body request: CustomerOtpVerifyRequest
    ): Response<CustomerOtpVerifyResponse>

    @POST("api/v1/customer/security/pin")
    suspend fun changeCustomerPin(
        @Body request: ChangeCustomerPinRequest
    ): Response<CustomerSecurityResponse>

    // Tracking Endpoints
    @GET("api/v1/tracking")
    suspend fun getTracking(
        @Query("order_id") orderId: String
    ): Response<ApiResponse<TrackingResponse>>

    // Order Endpoints
    @GET("api/v1/customer/orders")
    suspend fun getOrderHistory(): Response<ApiResponse<List<Order>>>

    @GET("api/v1/customer/incoming-packages")
    suspend fun getIncomingPackages(
        @Query("limit") limit: Int = 20
    ): Response<ApiResponse<List<Order>>>

    @GET("api/v1/customer/orders/{id}")
    suspend fun getOrderDetail(
        @Path("id") id: String
    ): Response<ApiResponse<Order>>

    @GET("api/v1/customer/orders/{id}/tracking-detail")
    suspend fun getOrderTrackingDetail(
        @Path("id") id: String
    ): Response<OrderTrackingDetailResponse>

    @GET("api/v1/customer/orders/{id}/safety-center")
    suspend fun getCustomerSafetyCenter(
        @Path("id") id: String
    ): Response<SafetyCenterResponse>

    @POST("api/v1/customer/orders/{id}/safety-incidents")
    suspend fun reportCustomerSafetyIncident(
        @Path("id") id: String,
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: SafetyIncidentRequest
    ): Response<SafetyActionResponse>

    @POST("api/v1/customer/orders/{id}/sos")
    suspend fun triggerCustomerSafetySos(
        @Path("id") id: String,
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: Map<String, String> = emptyMap()
    ): Response<SafetyActionResponse>

    @POST("api/v1/customer/orders/{id}/safety-share")
    suspend fun createCustomerSafetyShare(
        @Path("id") id: String,
        @Header("X-Idempotency-Key") idempotencyKey: String
    ): Response<SafetyShareResponse>

    @DELETE("api/v1/customer/safety-share/{tokenId}")
    suspend fun revokeCustomerSafetyShare(
        @Path("tokenId") tokenId: String,
        @Header("X-Idempotency-Key") idempotencyKey: String
    ): Response<SafetyShareRevokeResponse>

    @GET("api/v1/customer/delivery-services")
    suspend fun getCustomerDeliveryServices(): Response<DeliveryServicesResponse>

    @GET("api/v1/logistics/providers")
    suspend fun getCustomerLogisticsProviders(): Response<LogisticsProvidersResponse>

    @GET("api/v1/logistics/locations")
    suspend fun getCustomerLogisticsLocations(
        @Query("provider") provider: String
    ): Response<LogisticsLocationsResponse>

    @GET("api/v1/logistics/check-tariff")
    suspend fun checkCustomerLogisticsTariff(
        @Query("provider") provider: String,
        @Query("origin_code") originCode: String,
        @Query("destination_code") destinationCode: String,
        @Query("weight_kg") weightKg: Double,
        @Query("length_cm") lengthCm: Int,
        @Query("width_cm") widthCm: Int,
        @Query("height_cm") heightCm: Int,
        @Query("item_value_idr") itemValueIdr: Long,
        @Query("category") category: String,
        @Query("insurance") insurance: Boolean
    ): Response<AggregatorTariffResponse>

    @POST("api/v1/customer/orders/calculate")
    suspend fun calculateCustomerOrderPrice(
        @Body request: CustomerPriceEstimateRequest
    ): Response<PriceBreakdown>

    @POST("api/v1/customer/orders/calculate-all")
    suspend fun calculateCustomerOrderPrices(
        @Body request: CustomerPriceEstimateRequest
    ): Response<CustomerBulkPriceEstimateResponse>

    @POST("api/v1/customer/orders")
    suspend fun createCustomerOnDemandOrder(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: CustomerOrderCreateRequest
    ): Response<CustomerOrderCreateResponse>

    @POST("api/v1/customer/orders/{id}/cancel")
    suspend fun cancelCustomerOrder(
        @Path("id") id: String,
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: Map<String, String>
    ): Response<ApiResponse<Unit>>

    @POST("api/v1/customer/orders/{id}/retry-matching")
    suspend fun retryCustomerOrderMatching(
        @Path("id") id: String
    ): Response<ApiResponse<Unit>>

    // TIRE-2026-003: on-site price adjustment approval.
    @GET("api/v1/customer/service-adjustments")
    suspend fun getServiceAdjustments(
        @Query("order_id") orderId: String
    ): Response<ServiceAdjustmentListResponse>

    @POST("api/v1/customer/service-adjustments/decision")
    suspend fun decideServiceAdjustment(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: ServiceAdjustmentDecisionRequest
    ): Response<ServiceAdjustment>

    /**
     * Submit rating (1-5 bintang) dari customer ke kurir.
     * Hanya bisa dilakukan untuk order berstatus 'delivered' dan belum di-rating.
     * Backend memvalidasi ownership via JWT — tidak perlu kirim customer_id di body.
     */
    @POST("api/v1/customer/orders/{id}/rating")
    suspend fun submitCourierRating(
        @Path("id") id: String,
        @Body request: SubmitRatingRequest
    ): Response<RatingSubmitResponse>

    /**
     * Submit rating (1-5 bintang) untuk merchant (makanan) — FOOD-BIKE-060.
     * Terpisah dari rating driver. Backend memvalidasi ownership via JWT.
     */
    @POST("api/v1/customer/orders/{id}/merchant-rating")
    suspend fun submitMerchantRating(
        @Path("id") id: String,
        @Body request: SubmitRatingRequest
    ): Response<RatingSubmitResponse>

    /**
     * Ambil list order yang menunggu rating dari customer yang sedang login.
     * Dipakai untuk menampilkan reminder rating di NotificationCenter dan TrackingScreen.
     * Filter backend: status=delivered, courier_rating IS NULL, reminder_count < 4,
     * last_rating_reminder_at >= 12 jam lalu.
     */
    @GET("api/v1/customer/rating-reminders")
    suspend fun getRatingReminders(): Response<RatingReminderListResponse>

    // ============================================================
    // FB-077: TIPS DRIVER — semua service (parcel/tambal/towing/food)
    // ============================================================

    /**
     * Beri tip ke kurir (Rp1.000–Rp200.000, 1x per order).
     * Berjalan untuk order berstatus accepted → delivered.
     */
    @POST("api/v1/orders/{id}/tips")
    suspend fun createTip(
        @Path("id") id: String,
        @Body request: CreateTipRequest
    ): Response<ApiResponse<TipCreateResponse>>

    /**
     * Cek apakah order sudah di-tip (untuk menyembunyikan tombol saat sudah tip).
     */
    @GET("api/v1/orders/{id}/tip")
    suspend fun getTipStatus(
        @Path("id") id: String
    ): Response<ApiResponse<TipStatusResponse>>

    // ============================================================
    // FB-078: VOUCHER REDEEM — preview diskon sebelum checkout
    // ============================================================

    @POST("api/v1/vouchers/validate")
    suspend fun validateVoucher(
        @Body request: VoucherValidateRequest
    ): Response<VoucherValidateResponse>

    @GET("api/v1/customer/promos/eligible")
    suspend fun getCustomerEligiblePromos(
        @Query("service_code") serviceCode: String? = null,
        @Query("limit") limit: Int = 20,
    ): Response<CustomerEligiblePromosResponse>

    @GET("api/v1/customer/addresses")
    suspend fun getCustomerAddresses(
        @Query("kind") kind: String? = null
    ): Response<CustomerAddressListResponse>

    @POST("api/v1/customer/addresses")
    suspend fun createCustomerAddress(
        @Body request: CustomerAddressRequest
    ): Response<CustomerAddressResponse>

    @PATCH("api/v1/customer/addresses/{id}")
    suspend fun updateCustomerAddress(
        @Path("id") id: String,
        @Body request: CustomerAddressRequest
    ): Response<CustomerAddressResponse>

    @DELETE("api/v1/customer/addresses/{id}")
    suspend fun deleteCustomerAddress(
        @Path("id") id: String
    ): Response<CustomerAddressResponse>

    @POST("api/v1/customer/location-requests")
    suspend fun createReceiverLocationRequest(
        @Body request: ReceiverLocationCreateRequest
    ): Response<ReceiverLocationRequestResponse>

    @GET("api/v1/customer/location-requests/{id}")
    suspend fun getReceiverLocationRequest(
        @Path("id") id: String
    ): Response<ReceiverLocationRequestResponse>

    @DELETE("api/v1/customer/location-requests/{id}")
    suspend fun revokeReceiverLocationRequest(
        @Path("id") id: String
    ): Response<ReceiverLocationRequestResponse>

    // Payment Endpoints
    @POST("api/v1/customer/orders/{id}/payment")
    suspend fun createCustomerPaymentSession(
        @Path("id") id: String,
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: CustomerPaymentCreateRequest
    ): Response<CustomerPaymentSessionResponse>

    @GET("api/v1/customer/orders/{id}/payment/status")
    suspend fun getCustomerPaymentStatus(
        @Path("id") id: String
    ): Response<CustomerPaymentSessionResponse>

    @POST("api/v1/customer/orders/{id}/payment/check")
    suspend fun confirmCustomerPayment(
        @Path("id") id: String,
        @Header("X-Idempotency-Key") idempotencyKey: String
    ): Response<CustomerPaymentSessionResponse>

    // Profile Endpoints
    @GET("api/v1/customer/referral")
    suspend fun getReferralInfo(): Response<ReferralInfoResponse>

    @POST("api/v1/customer/referral/apply")
    suspend fun applyReferralCode(
        @Body request: ApplyReferralRequest
    ): Response<ApplyReferralResponse>

    @GET("api/v1/customer/loyalty")
    suspend fun getLoyaltyInfo(): Response<LoyaltyInfoResponse>

    @GET("api/v1/customer/profile")
    suspend fun getProfile(): Response<ApiResponse<ProfileResponse>>

    @PUT("api/v1/customer/profile")
    suspend fun updateProfile(
        @Body request: UpdateProfileRequest
    ): Response<ApiResponse<ProfileResponse>>

    @Multipart
    @POST("api/v1/customer/profile/photo")
    suspend fun uploadProfilePhoto(
        @Part photo: okhttp3.MultipartBody.Part
    ): Response<ApiResponse<ProfileResponse>>

    // Real-Time In-App Chat Sync (Mobile API Bridge)
    @GET("api/v1/mobile/chats/orders/{id}/chats")
    suspend fun getOrderChats(
        @Path("id") id: String
    ): Response<ChatResponse>

    @POST("api/v1/mobile/chats/orders/{id}/chats")
    suspend fun sendOrderChat(
        @Path("id") id: String,
        @Body request: SendMessageRequest
    ): Response<SendMessageResponse>

    @GET("api/v1/mobile/orders/{id}/conversation")
    suspend fun getOrderConversation(
        @Path("id") id: String
    ): Response<ChatResponse>

    @PATCH("api/v1/mobile/orders/{id}/conversation/read")
    suspend fun markOrderConversationRead(
        @Path("id") id: String,
        @Body request: ReadReceiptRequest
    ): Response<ReadReceiptResponse>

    @POST("api/v1/mobile/orders/{id}/calls")
    suspend fun createOrderCall(
        @Path("id") id: String,
        @Body request: CreateCallRequest
    ): Response<CallResponse>

    @POST("api/v1/mobile/orders/{id}/calls/{callId}/join")
    suspend fun joinOrderCall(
        @Path("id") id: String,
        @Path("callId") callId: String,
        @Body request: JoinCallRequest
    ): Response<CallResponse>

    @POST("api/v1/mobile/orders/{id}/calls/{callId}/end")
    suspend fun endOrderCall(
        @Path("id") id: String,
        @Path("callId") callId: String,
        @Body request: EndCallRequest
    ): Response<CallResponse>

    // Notification Endpoints
    @GET("api/v1/mobile/notifications")
    suspend fun getNotifications(
        @Query("category") category: String? = null,
        @Query("limit") limit: Int = 50
    ): Response<NotificationListResponse>

    @GET("api/v1/mobile/notifications/unread-count")
    suspend fun getNotificationUnreadCount(): Response<NotificationUnreadCountResponse>

    @PATCH("api/v1/mobile/notifications/{id}/read")
    suspend fun markNotificationRead(
        @Path("id") id: String
    ): Response<NotificationUpdateResponse>

    @PATCH("api/v1/mobile/notifications/read-all")
    suspend fun markAllNotificationsRead(
        @Body body: Map<String, String?> = emptyMap()
    ): Response<NotificationUpdateResponse>

    @PATCH("api/v1/mobile/notifications/{id}/archive")
    suspend fun archiveNotification(
        @Path("id") id: String
    ): Response<NotificationUpdateResponse>

    @POST("api/v1/device-tokens")
    suspend fun registerDeviceToken(
        @Body request: RegisterTokenRequest
    ): Response<Unit>

    @HTTP(method = "DELETE", path = "api/v1/device-tokens/unregister", hasBody = true)
    suspend fun unregisterDeviceToken(
        @Body request: Map<String, String>
    ): Response<NotificationUpdateResponse>

    // Dispute Endpoints
    @Multipart
    @POST("api/v1/customer/orders/{id}/upload")
    suspend fun uploadDisputeEvidence(
        @Path("id") orderId: String,
        @Part file: okhttp3.MultipartBody.Part
    ): Response<UploadResponse>

    @Multipart
    @POST("api/v1/customer/orders/{id}/roadside-photo")
    suspend fun uploadRoadsidePhoto(
        @Path("id") orderId: String,
        @Part("photo_role") photoRole: okhttp3.RequestBody,
        @Part file: okhttp3.MultipartBody.Part
    ): Response<UploadResponse>

    @Multipart
    @POST("api/v1/customer/orders/{id}/package-photo")
    suspend fun uploadPackagePhoto(
        @Path("id") orderId: String,
        @Part file: okhttp3.MultipartBody.Part
    ): Response<UploadResponse>

    @POST("api/v1/customer/disputes")
    suspend fun createCustomerDispute(
        @Body request: CreateDisputeRequest
    ): Response<CustomerDisputeResponse>

    @GET("api/v1/auth/presign")
    suspend fun getPresignUrl(
        @Query("filename") filename: String,
        @Query("contentType") contentType: String
    ): Response<PresignResponse>

    @POST("api/v1/payment-links")
    suspend fun createPaymentLink(
        @Header("X-User-ID") merchantId: String,
        @Body request: Map<String, @JvmSuppressWildcards Any>
    ): Response<com.tembus.customer.data.model.ApiResponse<com.tembus.customer.ui.screens.business.PaymentLinkResponse>>

    // ─── Wallet: Tarik Dana (Withdraw) ─────────────────────────────────────────
    /**
     * Endpoint tarik dana customer ke rekening bank.
     *
     * KEAMANAN:
     * - Header Idempotency-Key wajib diisi dengan UUID v4 (mencegah double-submit)
     * - Body menggunakan WithdrawRequest yang sudah divalidasi di client
     * - Backend melakukan validasi ulang (defense-in-depth / zero-trust)
     * - Response HTTP 202 Accepted (proses async) atau 4xx jika validasi gagal
     */
    @POST("api/v1/payment/wallet/withdraw")
    suspend fun requestWithdraw(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Body request: WithdrawRequest
    ): Response<ApiResponse<WithdrawResponse>>

    // Wallet: saldo and top-up are owned by payment-service. The app only
    // opens the provider URL returned by the server and never builds one.
    @GET("api/v1/wallet/balance")
    suspend fun getWalletBalance(): Response<WalletBalance>

    @POST("api/v1/wallet/topup")
    suspend fun createWalletTopUp(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: WalletTopUpRequest
    ): Response<WalletTopUpSession>

    // ============================================================
    // TAMBAL BAN & TOWING — Nearby Couriers
    // ============================================================
    
    @GET("api/v1/customer/nearby-couriers")
    suspend fun getNearbyCouriers(
        @Query("service_sub_type") serviceSubType: String,
        @Query("lat") lat: Double,
        @Query("lng") lng: Double
    ): Response<NearbyCouriersResponse>

    // ============================================================
    // TAMBAL BAN — Home + Detail Teknisi + Search (design Stitch UI/UX)
    // ============================================================

    @GET("api/v1/customer/tambal-ban/home")
    suspend fun getTambalBanHome(
        @Query("lat") lat: Double,
        @Query("lng") lng: Double
    ): Response<TambalBanHomeResponse>

    @GET("api/v1/customer/tambal-ban/materials")
    suspend fun getTambalBanMaterials(
        @Query("service_code") serviceCode: String
    ): Response<TambalBanMaterialsResponse>

    @GET("api/v1/customer/couriers/{id}")
    suspend fun getCourierDetail(
        @Path("id") courierId: String,
        @Query("service_sub_type") serviceSubType: String
    ): Response<CourierDetail>

    @GET("api/v1/customer/tambal-ban/search")
    suspend fun searchTambalBanCouriers(
        @Query("lat") lat: Double,
        @Query("lng") lng: Double,
        @Query("q") query: String,
        @Query("service_sub_type") serviceSubType: String
    ): Response<NearbyCouriersResponse>
    
    // ============================================================
    // TAMBAL BAN & TOWING — Service Reports
    // ============================================================
    
    @GET("api/v1/customer/service-report/tambal-ban")
    suspend fun getTambalBanReport(@Query("order_id") orderId: String): Response<TambalBanReport>
    
    @GET("api/v1/customer/service-report/towing")
    suspend fun getTowingReport(@Query("order_id") orderId: String): Response<TowingReport>
    
    // ============================================================
    // TAMBAL BAN & TOWING — Settlement
    // ============================================================
    
    @POST("api/v1/order/settlement")
    suspend fun calculateSettlement(@Body request: Map<String, Any>): Response<SettlementResult>

    // ============================================================
    // FOOD DELIVERY — Browse merchant, detail, cart, checkout (FOOD-BIKE-055/056/057/075)
    // ============================================================

    @GET("api/v1/food/merchants")
    suspend fun listFoodMerchants(
        @Query("lat") lat: Double,
        @Query("lng") lng: Double,
        @Query("search") search: String? = null,
        // ADR 003: filter halal — all (default) | halal_certified | non_halal
        @Query("halal") halal: String? = null,
        @Query("cuisine") cuisine: String? = null,
        @Query("sort") sort: String? = null,
        @Query("limit") limit: Int? = null,
        @Query("offset") offset: Int? = null,
    ): Response<FoodMerchantListResponse>

    @GET("api/v1/food/merchants/{id}")
    suspend fun getFoodMerchantDetail(
        @Path("id") id: String
    ): Response<FoodMerchantDetailResponse>

    // Commerce Ads delivery is a separate authority from Food ranking. The
    // server returns the opaque token; clients cannot select a sponsor or set
    // a price. Protected/ad-free placements are handled by Ads service policy.
    @GET("api/v1/ads/placements/{placement}")
    suspend fun getAdsPlacement(
        @Path("placement") placement: String,
        @Query("market") market: String,
        @Query("session_id") sessionId: String,
        @Query("intent") intent: String? = null,
    ): Response<AdsPlacementResponse>

    @POST("api/v1/ads/impressions")
    suspend fun recordAdsImpression(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: AdsEventRequest,
    ): Response<AdsEventResponse>

    @POST("api/v1/ads/clicks")
    suspend fun recordAdsClick(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: AdsEventRequest,
    ): Response<AdsEventResponse>

    @POST("api/v1/food/merchants/{merchantId}/sponsored-event")
    suspend fun recordFoodSponsoredEvent(
        @Path("merchantId") merchantId: String,
        @Body request: Map<String, String>
    ): Response<Map<String, Boolean>>

    @POST("api/v1/food/bundles")
    suspend fun createFoodBundle(@Body request: CreateFoodMultiStoreBundleRequest): Response<FoodMultiStoreBundle>

    @GET("api/v1/food/bundles/{bundleId}")
    suspend fun getFoodBundle(@Path("bundleId") bundleId: String): Response<FoodMultiStoreBundle>

    @POST("api/v1/food/bundles/{bundleId}/orders/{orderId}")
    suspend fun attachFoodBundleOrder(@Path("bundleId") bundleId: String, @Path("orderId") orderId: String): Response<Map<String, Boolean>>

    @POST("api/v1/orders/food")
    suspend fun createFoodOrder(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: CreateFoodOrderRequest
    ): Response<FoodOrderCreateResponse>

    @POST("api/v1/orders/food/quote")
    suspend fun quoteFoodOrder(
        @Body request: CreateFoodOrderRequest
    ): Response<FoodQuoteResponse>

    // FOOD-2026-020: shared cart and optional server allocation.
    @POST("api/v1/food/groups")
    suspend fun createFoodGroup(@Body request: CreateFoodGroupRequest): Response<FoodGroupOrder>

    @GET("api/v1/food/groups/{groupId}")
    suspend fun getFoodGroup(@Path("groupId") groupId: String): Response<FoodGroupOrder>

    @POST("api/v1/food/groups/{groupId}/members")
    suspend fun joinFoodGroup(@Path("groupId") groupId: String): Response<Map<String, Boolean>>

    @POST("api/v1/food/groups/{groupId}/cart")
    suspend fun addFoodGroupCartItem(@Path("groupId") groupId: String, @Body request: AddFoodGroupCartItemRequest): Response<FoodGroupCartItem>

    // FOOD-2026-021: membership is pending until payment-service confirms it.
    @GET("api/v1/food/membership/plans")
    suspend fun listFoodMembershipPlans(): Response<Map<String, List<FoodMembershipPlan>>>

    @GET("api/v1/food/membership")
    suspend fun getFoodMembership(): Response<FoodMembershipEntitlement>

    @POST("api/v1/food/membership")
    suspend fun subscribeFoodMembership(
        @Header("X-Idempotency-Key") idempotencyKey: String,
        @Body request: Map<String, String>
    ): Response<FoodMembershipEntitlement>

    // FB-084 REORDER: validasi ulang item order food lama (harga + availability)
    @GET("api/v1/orders/reorder-info")
    suspend fun getReorderInfo(
        @Query("id") orderId: String
    ): Response<ReorderInfoResponse>

    // ============================================================
    // FOOD-BIKE-070: Favorite Merchants (C3)
    // ============================================================

    @POST("api/v1/food/favorites/{id}")
    suspend fun addFavoriteMerchant(
        @Path("id") merchantId: String
    ): Response<FavoriteActionResponse>

    @DELETE("api/v1/food/favorites/{id}")
    suspend fun removeFavoriteMerchant(
        @Path("id") merchantId: String
    ): Response<FavoriteActionResponse>

    @GET("api/v1/food/favorites")
    suspend fun listFavoriteMerchants(): Response<FavoriteMerchantsResponse>

    @GET("api/v1/food/favorites/check/{id}")
    suspend fun checkIsFavoriteMerchant(
        @Path("id") merchantId: String
    ): Response<FavoriteCheckResponse>

    // A4: global banner (pengumuman in-app platform-wide).
    @GET("api/v1/customer/banners")
    suspend fun getBanners(): Response<GlobalBannerListResponse>

    // ============================================================
    // RIDE-HAILING (paket 06, RH-022..RH-025)
    // ============================================================

    /** RH-023: daftar kelas ride aktif beserta ketersediaan per zona. */
    @GET("api/v1/ride/service-classes")
    suspend fun getRideServiceClasses(
        @Query("pickup_lat") pickupLat: Double? = null,
        @Query("pickup_lng") pickupLng: Double? = null,
    ): Response<RideServiceClassesResponse>

    /** RH-023: quote server per kelas (klien tidak pernah menghitung harga). */
    // Server mengembalikan objek quote langsung (tanpa envelope success/data)
    // untuk POST /pricing/estimate. Membungkusnya dengan RideQuoteResponse
    // membuat data selalu null dan tarif tidak pernah tampil (2026-12-08).
    @POST("api/v1/pricing/estimate")
    suspend fun estimateRide(@Body request: RideQuoteRequest): Response<RideQuote>

    /** RH-023: buat order ride — Idempotency-Key dibuat sekali per percobaan. */
    @POST("api/v1/orders")
    suspend fun createRideOrder(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Body request: CreateRideOrderRequest,
    ): Response<RideOrderCreatedPayload>

    /**
     * L6 / Perpres 27/2026 Pasal 11 ayat (2): struk ride yang sudah final.
     *
     * Angkanya berasal dari settlement server yang sama dengan jurnalnya, jadi
     * klien tidak menghitung ulang apa pun di sini.
     */
    @GET("api/v1/ride/orders/{orderId}/receipt")
    suspend fun getRideReceipt(
        @Path("orderId") orderId: String,
    ): Response<com.tembus.customer.data.model.RideReceiptResponse>

    /** RH-025 (C20): kontak darurat — nomor hanya pernah dikirim sekali. */
    @GET("api/v1/customer/safety/emergency-contacts")
    suspend fun listEmergencyContacts(): Response<EmergencyContactsResponse>

    @POST("api/v1/customer/safety/emergency-contacts")
    suspend fun createEmergencyContact(
        @Header("Idempotency-Key") idempotencyKey: String,
        @Body request: CreateEmergencyContactRequest,
    ): Response<ApiResponse<EmergencyContact>>

    @DELETE("api/v1/customer/safety/emergency-contacts/{id}")
    suspend fun revokeEmergencyContact(
        @Path("id") contactId: String,
        @Header("Idempotency-Key") idempotencyKey: String,
    ): Response<ApiResponse<EmergencyContactRevocation>>

    // ============================================================
    // F8: PEREKAMAN AUDIO DUA PIHAK
    // ============================================================

    /**
     * Persetujuan customer untuk perekaman perjalanan ini. Server menyimpan
     * timestamp dan versi kebijakan; klien hanya mengirim niat.
     */
    @POST("api/v1/ride/orders/{orderId}/audio/consent")
    suspend fun submitRideAudioConsent(
        @Path("orderId") orderId: String,
        @Body request: RideAudioConsentRequest,
    ): Response<ApiResponse<RideAudioConsentResult>>

    /**
     * Status rekaman + persetujuan. `enabled` false berarti fitur mati di
     * server dan layar tidak boleh menampilkan kontrol apa pun.
     */
    @GET("api/v1/ride/orders/{orderId}/audio")
    suspend fun getRideAudioStatus(
        @Path("orderId") orderId: String,
    ): Response<ApiResponse<RideAudioStatusView>>
}
