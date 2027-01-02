package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tembus/auth-service/internal/domain"
	"tembus/auth-service/internal/handler"
	"tembus/auth-service/internal/middleware"
	"tembus/auth-service/internal/observability"
	"tembus/auth-service/internal/repository"
	"tembus/auth-service/internal/service"
	"tembus/pkg/logger"
	"tembus/pkg/sentry"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger"
	_ "tembus/auth-service/internal/handler/docs"
)

// @title TEMBUS Identity Service API
// @version 1.0
// @description API for Authentication, Courier Onboarding, and User Management.
// @termsOfService http://swagger.io/terms/

// @contact.name API Support
// @contact.url http://www.tembus.id/support
// @contact.email support@tembus.id

// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html

// @host localhost:8081
// @BasePath /api/v1
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization

func isProductionRuntime() bool {
	return strings.EqualFold(os.Getenv("ENVIRONMENT"), "production") ||
		strings.EqualFold(os.Getenv("NODE_ENV"), "production")
}

func containsWeakMarker(value string, markers []string) bool {
	normalizedValue := strings.ToLower(value)
	for _, marker := range markers {
		if strings.Contains(normalizedValue, marker) {
			return true
		}
	}
	return false
}

func requireStrongSecret(name string, minLength int) {
	value := strings.TrimSpace(os.Getenv(name))
	weakMarkers := []string{
		"changeme",
		"change_me",
		"placeholder",
		"example",
		"your-secret-key",
		"your_secret",
		"tembus_secret_key_change_me",
	}

	if value == "" {
		log.Fatalf("%s is required in production", name)
	}
	if len(value) < minLength {
		log.Fatalf("%s must be at least %d characters in production", name, minLength)
	}
	if containsWeakMarker(value, weakMarkers) {
		log.Fatalf("%s contains a weak placeholder marker", name)
	}
}

func requireProductionURL(name string) {
	value := strings.TrimSpace(os.Getenv(name))
	weakMarkers := []string{
		"localhost",
		"127.0.0.1",
		"0.0.0.0",
		"guest:guest",
		"password_url_encoded",
		"password_raw",
		"redis_password_url_encoded",
		"rabbitmq_password_url_encoded",
		"changeme",
		"change_me",
		"placeholder",
		"example",
	}

	if value == "" {
		log.Fatalf("%s is required in production", name)
	}
	if containsWeakMarker(value, weakMarkers) {
		log.Fatalf("%s must not point to localhost, guest credentials, or placeholder values in production", name)
	}
}

func validateProductionSecrets() {
	if !isProductionRuntime() {
		return
	}

	requireProductionURL("DATABASE_URL")
	requireProductionURL("READ_DATABASE_URL")
	requireProductionURL("REDIS_URL")
	requireStrongSecret("JWT_SECRET", 32)
	requireStrongSecret("OTP_HASH_PEPPER", 32)
	// RH-010: NIK dedupe hash is HMAC-SHA256 keyed by this pepper. Without it
	// the stored hash would be brute-forceable over the 16-digit NIK space.
	requireStrongSecret("NIK_HASH_PEPPER", 32)

	// SECURITY 2026 \u2014 Wajibkan TRUSTED_PROXY_IP di production:
	// Tanpa ini, rate limiter menerima X-Forwarded-For yang di-forge penyerang
	// \u2192 brute force login/OTP tidak bisa diblokir per-IP.
	// Referensi: XFF spoofing bypass di fintech 2024 \u2014 login massal tak terdeteksi.
	if strings.TrimSpace(os.Getenv("TRUSTED_PROXY_IP")) == "" {
		log.Fatalf(
			"[SECURITY] TRUSTED_PROXY_IP harus dikonfigurasi di production. " +
				"Tanpa ini, X-Forwarded-For rate limiting rentan dispoofing. " +
				"Set ke IP nginx/load balancer Anda (contoh: TRUSTED_PROXY_IP=10.0.0.1)",
		)
	}
}

func main() {
	// Load environment variables
	err := godotenv.Load("../../.env")
	if err != nil {
		log.Println("No .env file found, using system environment variables")
	}
	validateProductionSecrets()

	// LAUNCH-1+2: Logger & Sentry (both no-op if not configured)
	logger.Info("Starting auth-service", "environment", os.Getenv("ENVIRONMENT"))
	sentry.Init()
	defer sentry.Flush()

	shutdownTracing, err := observability.InitTracing(context.Background(), "auth-service")
	if err != nil {
		log.Fatalf("[auth-service] failed to initialize tracing: %v", err)
	}
	defer observability.ShutdownWithTimeout(shutdownTracing)

	// ─────────────────────────────────────────────
	// Database Connection (Read/Write Split)
	// ─────────────────────────────────────────────
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	readDBURL := os.Getenv("READ_DATABASE_URL")
	if readDBURL == "" {
		readDBURL = dbURL
		log.Println("[auth-service] READ_DATABASE_URL not set, falling back to primary DB")
	}

	// Writer DB
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("Could not connect to writer database:", err)
	}
	defer func() { _ = db.Close() }()

	// Reader DB
	readDB, err := sql.Open("postgres", readDBURL)
	if err != nil {
		log.Fatal("Could not connect to reader database:", err)
	}
	defer func() { _ = readDB.Close() }()

	// Configure connection pools
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	readDB.SetMaxOpenConns(25)
	readDB.SetMaxIdleConns(5)

	if err := db.Ping(); err != nil {
		log.Fatal("Writer database is unreachable:", err)
	}
	if err := readDB.Ping(); err != nil {
		log.Fatal("Reader database is unreachable:", err)
	}
	log.Println("[auth-service] Database connections (R/W split) established")

	// ─────────────────────────────────────────────
	// Redis Connection (for rate limiting + OTP store)
	// ─────────────────────────────────────────────
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		if isProductionRuntime() {
			log.Fatal("REDIS_URL is required in production")
		}
		redisURL = "redis://localhost:6379"
		log.Println("[auth-service] REDIS_URL not set, defaulting to localhost:6379")
	}

	redisOpts, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatalf("[auth-service] Failed to parse REDIS_URL: %v", err)
	}

	rdb := redis.NewClient(redisOpts)
	defer func() { _ = rdb.Close() }()

	log.Println("[auth-service] Redis connection established")

	// ─────────────────────────────────────────────
	// Storage Service (Local vs S3)
	// ─────────────────────────────────────────────
	var storageSvc service.StorageService
	storageDriver := os.Getenv("STORAGE_DRIVER")
	uploadPath := os.Getenv("UPLOAD_PATH")
	if uploadPath == "" {
		uploadPath = "./uploads"
	}

	if storageDriver == "s3" {
		region := os.Getenv("AWS_REGION")
		bucket := os.Getenv("S3_BUCKET")
		var s3Err error
		storageSvc, s3Err = service.NewS3Storage(region, bucket)
		if s3Err != nil {
			log.Fatalf("[auth-service] Failed to initialize S3 storage: %v", s3Err)
		}
		log.Println("[auth-service] Using S3 storage")
	} else {
		uploadURL := os.Getenv("UPLOAD_URL")
		if uploadURL == "" {
			uploadURL = "http://localhost:8081/uploads"
		}
		var localErr error
		storageSvc, localErr = service.NewLocalStorage(uploadPath, uploadURL)
		if localErr != nil {
			log.Fatalf("[auth-service] Failed to initialize local storage: %v", localErr)
		}
		log.Println("[auth-service] Using local storage")
	}

	// ─────────────────────────────────────────────
	// Liveness Service (Mock vs Verihubs)
	// ─────────────────────────────────────────────
	var livenessSvc service.LivenessService
	livenessDriver := os.Getenv("LIVENESS_DRIVER")

	if livenessDriver == "verihubs" {
		appID := os.Getenv("VERIHUBS_APP_ID")
		apiKey := os.Getenv("VERIHUBS_API_KEY")
		livenessSvc = service.NewVerihubsLiveness(appID, apiKey)
		log.Println("[auth-service] Using Verihubs liveness detection")
	} else {
		livenessSvc = service.NewLivenessService()
		log.Println("[auth-service] Using mock liveness detection")
	}

	// ─────────────────────────────────────────────
	// KTP Verification Service (Mock vs Verihubs)
	// ─────────────────────────────────────────────
	var ktpSvc service.KTPVerificationService
	if os.Getenv("KTP_DRIVER") == "verihubs" {
		appID := os.Getenv("VERIHUBS_APP_ID")
		apiKey := os.Getenv("VERIHUBS_API_KEY")
		if appID == "" || apiKey == "" {
			log.Fatal("[auth-service] KTP_DRIVER=verihubs requires VERIHUBS_APP_ID and VERIHUBS_API_KEY")
		}
		ktpSvc = service.NewVerihubsKTP(appID, apiKey)
		log.Println("[auth-service] Using Verihubs KTP verification")
	} else {
		ktpSvc = service.NewKTPVerificationService()
		log.Println("[auth-service] Using mock KTP verification")
	}

	repo := repository.NewPostgresRepository(db, readDB)
	// Batas rate limit (termasuk OTP) dibaca dari system_configs supaya operator
	// dapat mengubahnya tanpa membangun ulang layanan. Tanpa pemasangan ini,
	// limiter memakai default yang tertulis di kebijakan.
	middleware.SetConfigSource(repo)
	deviceFpRepo := repository.NewDeviceFingerprintRepository(db)
	emailSvc := service.NewEmailService()
	svc := service.NewAuthService(repo, repo, repo, repo, repo, deviceFpRepo, livenessSvc, ktpSvc, storageSvc, emailSvc)

	// RH-010: face match shares the KTP provider switch. Without Verihubs
	// credentials it stays on the deterministic mock so local and staging
	// flows work; production credentials are enforced by the KTP branch above.
	var faceSvc service.FaceMatchService
	if os.Getenv("KTP_DRIVER") == "verihubs" {
		faceSvc = service.NewVerihubsFaceMatch(os.Getenv("VERIHUBS_APP_ID"), os.Getenv("VERIHUBS_API_KEY"))
	} else {
		faceSvc = service.NewFaceMatchService()
	}
	nikHashPepper := os.Getenv("NIK_HASH_PEPPER")
	if nikHashPepper == "" && !isProductionRuntime() {
		nikHashPepper = "dev-nik-hash-pepper-not-for-production"
		log.Println("[auth-service] NIK_HASH_PEPPER is unset; using the development pepper")
	}
	svc.SetIdentityVerification(faceSvc, nikHashPepper)

	authAbuseProtector := middleware.NewAuthAbuseProtector(rdb)
	h := handler.NewAuthHandler(svc, authAbuseProtector)
	s3PresignHandler := handler.NewS3PresignHandler(storageSvc)

	// ── Agreement Service & Handler ────────────────────────────
	agreementRepo := repository.NewPostgresAgreementRepository(db, readDB)
	baseURL := os.Getenv("API_BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8081"
	}
	agreementSvc := service.NewAgreementService(agreementRepo, storageSvc, baseURL)
	agreementSvc.SetRedisClient(rdb)
	h.SetAgreementService(agreementSvc)
	adminAgreementHandler := handler.NewAdminAgreementHandler(agreementSvc)

	// ─────────────────────────────────────────────
	// Google Auth + Zenziva OTP Service
	// ─────────────────────────────────────────────
	googleWebClientID := os.Getenv("GOOGLE_CUSTOMER_WEB_CLIENT_ID")
	googleAndroidClientID := os.Getenv("GOOGLE_CUSTOMER_ANDROID_CLIENT_ID")
	googleAuthSvc := service.NewGoogleAuthService(repo, deviceFpRepo, googleWebClientID, googleAndroidClientID)
	appleWebClientID := os.Getenv("APPLE_CUSTOMER_WEB_CLIENT_ID")
	appleAndroidClientID := os.Getenv("APPLE_CUSTOMER_ANDROID_CLIENT_ID")
	appleAuthSvc := service.NewAppleAuthService(repo, deviceFpRepo, appleWebClientID, appleAndroidClientID)

	// Select OTP provider: live Zenziva or dry-run
	otpProviderName := strings.ToLower(strings.TrimSpace(os.Getenv("OTP_PROVIDER")))
	if otpProviderName == "zenziva" {
		zenvProvider, zenvErr := service.NewZenzivaOTPProvider()
		if zenvErr != nil {
			if isProductionRuntime() {
				log.Fatalf("[auth-service] Zenziva provider init failed in production: %v", zenvErr)
			}
			log.Printf("[auth-service] WARNING: Zenziva provider init failed (%v), falling back to dry-run", zenvErr)
		} else {
			googleAuthSvc.SetOTPProvider(zenvProvider)
			appleAuthSvc.SetOTPProvider(zenvProvider)
			svc.SetOTPProvider(zenvProvider)
			log.Println("[auth-service] OTP provider: Zenziva (live)")
		}
	} else {
		// The customer OTP path (/api/v1/auth/otp/send) still has to deliver
		// something in local/UAT. DryRunOTPProvider prints the code to stdout, so it
		// is wired explicitly here rather than defaulted inside AuthService - the
		// choice stays visible at the place that configures the environment.
		svc.SetOTPProvider(service.NewDryRunOTPProvider())
		log.Println("[auth-service] OTP provider: dry-run (set OTP_PROVIDER=zenziva for live)")
	}

	gh := handler.NewGoogleAuthHandler(googleAuthSvc, authAbuseProtector)
	ah := handler.NewAppleAuthHandler(appleAuthSvc, authAbuseProtector)

	mux := http.NewServeMux()

	// ─────────────────────────────────────────────
	// Infrastructure Endpoints (no auth, no rate limit)
	// ─────────────────────────────────────────────
	mux.HandleFunc("/health", handler.HealthHandler)
	mux.HandleFunc("/ready", handler.ReadinessHandlerFunc(db)) // Check writer for readiness

	// Swagger Documentation (Secure in Production)
	mux.Handle("/swagger/", httpSwagger.WrapHandler)

	// ─────────────────────────────────────────────
	// API v1 — OTP Endpoints (public + rate limited)
	// OTP send:   3 req / 5 min per IP
	// OTP verify: 5 attempts / 10 min per IP
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/auth/otp/send",
		middleware.OTPSendChain(rdb, h.RequestOTP))

	mux.HandleFunc("/api/v1/auth/otp/verify",
		middleware.OTPVerifyChain(rdb, middleware.DeviceIntegrityMiddleware(repo, repo, h.VerifyOTP)))

	mux.HandleFunc("/api/v1/auth/customer/login/start",
		middleware.AuthRateLimitedChain(rdb, h.StartCustomerPasswordLogin))

	mux.HandleFunc("/api/v1/auth/merchant-portal/login/start",
		middleware.AuthRateLimitedChain(rdb, h.StartMerchantPasswordLogin))

	mux.HandleFunc("/api/v1/auth/customer/register/start",
		middleware.AuthRateLimitedChain(rdb, h.StartCustomerPasswordRegistration))

	mux.HandleFunc("/api/v1/auth/password-reset/request",
		middleware.AuthRateLimitedChain(rdb, h.RequestCustomerPasswordReset))

	mux.HandleFunc("/api/v1/auth/password-reset/confirm",
		middleware.AuthRateLimitedChain(rdb, h.ConfirmCustomerPasswordReset))

	mux.HandleFunc("/api/v1/auth/check-sender-name",
		middleware.AuthRateLimitedChain(rdb, h.CheckSenderName))

	// ─────────────────────────────────────────────
	// API v1 — Customer Google Auth (public + rate limited)
	// Enforces AuthAbuseProtector inside GoogleAuthHandler itself.
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/auth/customer/google/start",
		middleware.AuthRateLimitedChain(rdb, gh.StartGoogleAuth))

	mux.HandleFunc("/api/v1/auth/customer/google/complete",
		middleware.AuthRateLimitedChain(rdb, gh.CompleteGoogleAuth))

	mux.HandleFunc("/api/v1/auth/customer/google/link",
		middleware.AuthChain(gh.LinkGoogleAccount))

	// API v1 — Customer Apple Auth (public + rate limited)
	mux.HandleFunc("/api/v1/auth/customer/apple/start",
		middleware.AuthRateLimitedChain(rdb, ah.StartAppleAuth))

	mux.HandleFunc("/api/v1/auth/customer/apple/complete",
		middleware.AuthRateLimitedChain(rdb, ah.CompleteAppleAuth))

	// ─────────────────────────────────────────────
	// API v1 — Customer OTP (new Zenziva-backed flow)
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/auth/customer/otp/send",
		middleware.AuthRateLimitedChain(rdb, gh.SendCustomerOTP))

	mux.HandleFunc("/api/v1/auth/customer/otp/verify",
		middleware.AuthRateLimitedChain(rdb, gh.VerifyCustomerOTP))

	// Zenziva delivery status webhook (public, HMAC signature verified inside handler)
	mux.HandleFunc("/api/v1/auth/providers/zenziva/webhook", gh.HandleZenzivaWebhook)

	// ─────────────────────────────────────────────
	// API v1 — Auth Endpoints (public + rate limited)
	// 20 req / 60s per IP
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/auth/refresh",
		middleware.AuthRateLimitedChain(rdb, handler.RequireMethod(http.MethodPost, h.RefreshToken)))

	mux.HandleFunc("/api/v1/auth/logout",
		middleware.AuthRateLimitedChain(rdb, handler.RequireMethod(http.MethodPost, h.Logout)))

	mux.HandleFunc("/api/v1/auth/2fa/complete",
		middleware.AuthRateLimitedChain(rdb, handler.RequireMethod(http.MethodPost, h.Complete2FALogin)))

	// ─────────────────────────────────────────────
	// API v1 — User Endpoints (requires JWT auth)
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/auth/register", middleware.AuthChain(handler.RequireMethod(http.MethodPost, h.Register)))
	mux.HandleFunc("/api/v1/auth/pin/set", middleware.AuthChain(handler.RequireMethod(http.MethodPost, h.SetPIN)))
	mux.HandleFunc("/api/v1/auth/2fa/setup", middleware.AuthChain(h.Setup2FA))
	mux.HandleFunc("/api/v1/auth/2fa/verify", middleware.AuthChain(h.Verify2FA))
	mux.HandleFunc("/api/v1/users/me", middleware.AuthChain(h.GetMe))
	mux.HandleFunc("/api/v1/users/me/photo", middleware.AuthChain(h.UpdatePhoto))
	mux.HandleFunc("PATCH /api/v1/profile/bank", middleware.AuthChain(h.UpdateBankProfile))

	// ─────────────────────────────────────────────
	// API v1 — Storage Endpoints (requires JWT auth)
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/auth/presign", middleware.AuthChain(handler.RequireMethod(http.MethodGet, s3PresignHandler.GeneratePresignedURL)))

	// ─────────────────────────────────────────────
	// API v1 — Courier Endpoints (requires JWT auth)
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/couriers/register", middleware.MobileAuthIntegrityChain(repo, repo, handler.RequireMethod(http.MethodPost, h.RegisterCourier)))
	mux.HandleFunc("/api/v1/couriers/documents", middleware.MobileAuthIntegrityChain(repo, repo, middleware.LimitKTPUpload(rdb)(handler.RequireMethod(http.MethodPost, h.UploadCourierDocument))))
	mux.HandleFunc("/api/v1/couriers/me", middleware.MobileAuthIntegrityChain(repo, repo, h.GetCourierProfile))
	mux.HandleFunc("/api/v1/couriers/verify-liveness", middleware.MobileAuthIntegrityChain(repo, repo, handler.RequireMethod(http.MethodPost, h.VerifyLiveness)))
	mux.HandleFunc("/api/v1/couriers/verify-ktp", middleware.MobileAuthIntegrityChain(repo, repo, middleware.LimitKTPUpload(rdb)(handler.RequireMethod(http.MethodPost, h.VerifyKTP))))
	mux.HandleFunc("/api/v1/couriers/local-security-log", middleware.MobileAuthIntegrityChain(repo, repo, h.LogLocalSecurity))

	// ─────────────────────────────────────────────
	// API v1 — Admin Endpoints (requires JWT + role + 2FA for sensitive)
	// ─────────────────────────────────────────────
	mux.HandleFunc("/api/v1/admin/users", middleware.Permission2FAChain(domain.PermManageUsers, h.CreateAdminUser))
	mux.HandleFunc("/api/v1/admin/users/role", middleware.Permission2FAChain(domain.PermManageUsers, h.UpdateUserRole))
	mux.HandleFunc("/api/v1/admin/audit-logs", middleware.Permission2FAChain(domain.PermViewAuditLogs, handler.RequireMethod(http.MethodGet, h.GetAuditLogs)))
	mux.HandleFunc("/api/v1/admin/couriers", middleware.PermissionChain(domain.PermManageCouriers, handler.RequireMethod(http.MethodGet, h.ListCouriers)))
	mux.HandleFunc("/api/v1/admin/couriers/verify", middleware.Permission2FAChain(domain.PermManageCouriers, h.VerifyCourier))
	mux.HandleFunc("/api/v1/admin/couriers/suspend", middleware.Permission2FAChain(domain.PermManageCouriers, h.SuspendCourier))
	mux.HandleFunc("/api/v1/admin/couriers/zones", middleware.Permission2FAChain(domain.PermManageCouriers, h.AssignCourierZone))
	mux.HandleFunc("PATCH /api/v1/admin/couriers/{id}/profile-photo", middleware.Permission2FAChain(domain.PermManageCouriers, h.HandleAdminSetCourierProfilePhoto))

	// ── Agreement Routes ────────────────────────────────────────
	// Admin: list all agreements
	mux.HandleFunc("GET /api/v1/admin/agreements", middleware.PermissionChain(domain.PermManageCouriers, adminAgreementHandler.ListAgreements))
	// Admin: get single agreement
	mux.HandleFunc("GET /api/v1/admin/agreements/", middleware.PermissionChain(domain.PermManageCouriers, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasSuffix(path, "/pdf") {
			adminAgreementHandler.DownloadAgreementPDF(w, r)
		} else {
			adminAgreementHandler.GetAgreement(w, r)
		}
	}))
	// User: accept agreement (called from mobile app)
	mux.HandleFunc("POST /api/v1/auth/agreements/accept", middleware.AuthChain(adminAgreementHandler.AcceptAgreement))
	// User: list my agreements
	mux.HandleFunc("GET /api/v1/auth/agreements/mine", middleware.AuthChain(adminAgreementHandler.UserAgreements))

	// ─────────────────────────────────────────────
	// Static Files (only if not using S3)
	if storageDriver != "s3" {
		uploadFileServer := http.StripPrefix("/uploads/", http.FileServer(http.Dir(uploadPath)))
		mux.HandleFunc("/uploads/", middleware.AuthChain(handler.RequireUploadMethod(func(w http.ResponseWriter, r *http.Request) {
			storageKey := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/uploads/"), "/")
			if strings.HasPrefix(storageKey, "courier-documents/") {
				userID := middleware.GetUserIDFromContext(r.Context())
				allowed, accessErr := repo.CanAccessPrivateCourierDocument(r.Context(), userID, storageKey)
				if accessErr != nil {
					log.Printf("[auth-service] private courier document access check failed: %v", accessErr)
					http.Error(w, "private document unavailable", http.StatusNotFound)
					return
				}
				if !allowed {
					http.Error(w, "private document unavailable", http.StatusNotFound)
					return
				}
			}
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			uploadFileServer.ServeHTTP(w, r)
		})))
	}

	// ─────────────────────────────────────────────
	// Legacy routes (backward-compat: 301 redirect to v1)
	// ─────────────────────────────────────────────
	legacyRoutes := map[string]string{
		"/auth/otp/send":               "/api/v1/auth/otp/send",
		"/auth/otp/verify":             "/api/v1/auth/otp/verify",
		"/auth/password-reset/request": "/api/v1/auth/password-reset/request",
		"/auth/password-reset/confirm": "/api/v1/auth/password-reset/confirm",
		"/auth/refresh":                "/api/v1/auth/refresh",
		"/auth/logout":                 "/api/v1/auth/logout",
		"/auth/register":               "/api/v1/auth/register",
		"/auth/pin/set":                "/api/v1/auth/pin/set",
		"/users/me":                    "/api/v1/users/me",
		"/couriers/register":           "/api/v1/couriers/register",
		"/couriers/documents":          "/api/v1/couriers/documents",
		"/couriers/me":                 "/api/v1/couriers/me",
	}
	for legacy, target := range legacyRoutes {
		targetPath := target // capture for closure
		mux.HandleFunc(legacy, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, targetPath, http.StatusMovedPermanently)
		})
	}

	// ─────────────────────────────────────────────
	// Prometheus Metrics
	// ─────────────────────────────────────────────
	mux.Handle("/metrics", promhttp.Handler())

	// ─────────────────────────────────────────────
	// Start Server
	// ─────────────────────────────────────────────
	port := os.Getenv("AUTH_PORT")
	if port == "" {
		port = "8081"
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      observability.HTTPHandler(mux, "auth-service"),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	fmt.Printf("[auth-service] Starting on :%s (API v1 + Redis rate limiting ready)\n", port)
	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	shutdownSignals := make(chan os.Signal, 1)
	signal.Notify(shutdownSignals, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("[auth-service] server failed: %v", err)
		}
	case signalValue := <-shutdownSignals:
		log.Printf("[auth-service] shutdown requested: %s", signalValue.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("[auth-service] graceful shutdown failed: %v", err)
			_ = server.Close()
		}
	}
}
