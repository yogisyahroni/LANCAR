import java.net.URI

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("com.google.gms.google-services")
    id("com.google.devtools.ksp") version "1.9.20-1.0.14"
    id("com.google.dagger.hilt.android")
    id("org.jetbrains.kotlin.plugin.serialization")
    id("com.google.firebase.crashlytics")
}


fun getConfigValue(key: String): String {
    val envValue = System.getenv(key)
    if (!envValue.isNullOrBlank()) return envValue

    val envFile = rootProject.file("../.env")
    if (!envFile.exists()) return ""
    
    val lines = try { envFile.readLines() } catch (e: Exception) { return "" }
    lines.forEach { line ->
        val trimmed = line.trim()
        if (trimmed.startsWith("$key=")) {
            var value = trimmed.substringAfter("=").trim()
            if (value.startsWith("\"") && value.endsWith("\"")) {
                value = value.substring(1, value.length - 1)
            }
            return value
        }
    }
    return ""
}

fun getFirstConfigValue(vararg keys: String): String {
    keys.forEach { key ->
        val value = getConfigValue(key)
        if (value.isNotBlank()) return value
    }
    return ""
}

fun getVersionCode(): Int {
    val prop = (project.findProperty("versionCode") as String?)?.toIntOrNull()
    if (prop != null) return prop
    return try {
        val proc = ProcessBuilder("git", "rev-list", "--count", "HEAD").start()
        proc.inputStream.bufferedReader().readText().trim().toInt()
    } catch (e: Exception) { 1 }
}

fun getVersionName(): String {
    val prop = (project.findProperty("versionName") as String?)?.takeIf { it.isNotBlank() }
    if (prop != null) return prop
    return try {
        val proc = ProcessBuilder("git", "describe", "--tags", "--always").start()
        val rawName = proc.inputStream.bufferedReader().readText().trim()
        val name = rawName.split("-").firstOrNull()?.removePrefix("v")
        if (name != null && Regex("^\\d+\\.\\d+\\.\\d+(?:-[0-9A-Za-z.-]+)?(?:\\+[0-9A-Za-z.-]+)?$").matches(name)) {
            name
        } else {
            // Untagged checkouts often resolve to a short commit hash. Keep
            // BuildConfig.VERSION_NAME compatible with the server telemetry
            // contract instead of emitting an invalid release dimension.
            "0.0.0-dev"
        }
    } catch (e: Exception) { "1.0.0" }
}

fun normalizedBaseUrl(value: String): String {
    // Retrofit service paths already include `api/v1`. Accept both a host-root
    // value and a legacy `/api/v1` value from local/CI configuration, but emit
    // one canonical root URL so requests never become `/api/v1/api/v1/...`.
    val trimmed = value.trim().replace(Regex("(?i)/api/v1/?$"), "/")
    return if (trimmed.endsWith("/")) trimmed else "$trimmed/"
}

fun quoteBuildConfigString(value: String): String {
    return "\"" + value.replace("\\", "\\\\").replace("\"", "\\\"") + "\""
}

fun validateReleaseBaseUrl(value: String) {
    if (value.isBlank()) {
        throw GradleException("BASE_URL is required for release builds. Set MOBILE_API_BASE_URL in GitHub Actions variables.")
    }

    val uri = runCatching { URI(value) }.getOrElse {
        throw GradleException("BASE_URL must be a valid absolute HTTPS URL.")
    }

    if (uri.scheme != "https" || uri.host.isNullOrBlank()) {
        throw GradleException("BASE_URL for release builds must use HTTPS and include a host.")
    }
}

fun isEnabledFlag(value: String): Boolean {
    return value.trim().lowercase() in setOf("1", "true", "yes", "on", "required")
}

fun isValidTomTomApiKey(value: String): Boolean {
    return Regex("^[A-Za-z0-9_-]{16,128}$").matches(value.trim())
}

fun isValidSha256CertificatePin(value: String): Boolean {
    return Regex("^sha256/[A-Za-z0-9+/]{43}=$").matches(value.trim())
}

fun validateReleaseTomTomKeyConfig(
    appLabel: String,
    specificKey: String,
    requiredEnvDescription: String
) {
    if (specificKey.isBlank()) {
        throw GradleException(
            "Release $appLabel build requires a platform-specific TomTom Android key. " +
                "Set $requiredEnvDescription."
        )
    }

    if (!isValidTomTomApiKey(specificKey)) {
        throw GradleException(
            "Release $appLabel TomTom Android key must use a valid TomTom Maps API key format."
        )
    }
}

fun validateReleaseCertificatePinConfig(
    pinningRequired: Boolean,
    primaryPin: String,
    backupPin: String
) {
    if (!pinningRequired) return

    if (!isValidSha256CertificatePin(primaryPin)) {
        throw GradleException(
            "API_CERT_SHA256_PIN_PRIMARY must be set to a valid sha256/<base64> pin " +
                "when API_CERT_PINNING_REQUIRED=true."
        )
    }

    if (!isValidSha256CertificatePin(backupPin)) {
        throw GradleException(
            "API_CERT_SHA256_PIN_BACKUP must be set to a valid sha256/<base64> backup pin " +
                "when API_CERT_PINNING_REQUIRED=true."
        )
    }

    if (primaryPin.trim() == backupPin.trim()) {
        throw GradleException("API_CERT_SHA256_PIN_BACKUP must be different from the primary pin.")
    }
}

val releaseKeystorePath = System.getenv("RELEASE_KEYSTORE_PATH").orEmpty()
val releaseKeystorePassword = System.getenv("RELEASE_KEYSTORE_PASSWORD").orEmpty()
val releaseKeyAlias = System.getenv("RELEASE_KEY_ALIAS").orEmpty()
val releaseKeyPassword = System.getenv("RELEASE_KEY_PASSWORD").orEmpty()
val releaseBaseUrl = getConfigValue("BASE_URL")
val releaseBuildConfigBaseUrl = normalizedBaseUrl(releaseBaseUrl.ifBlank { "https://missing-release-base-url.invalid/" })
// -PdebugBaseUrl=<url> overrides everything: Gradle daemons keep the
// environment they were started with, so an exported DEBUG_BASE_URL is silently
// ignored once a daemon is warm (found 2026-12-09 while pointing the debug build
// at the local stack for emulator evidence). A Gradle property is always read
// fresh and participates in the buildConfigField inputs, so the task reruns.
val debugBaseUrlOverride = (project.findProperty("debugBaseUrl") as String?)?.trim().orEmpty()
val debugBaseUrl = debugBaseUrlOverride.ifBlank { getConfigValue("DEBUG_BASE_URL") }
    .ifBlank { getConfigValue("MOBILE_API_BASE_URL") }
    .ifBlank { "https://api.bawain.my.id/api/v1/" }  // SECURITY: Always HTTPS, never cleartext
val debugBuildConfigBaseUrl = normalizedBaseUrl(debugBaseUrl)
// UAT credentials are injected only by the local/CI environment for debug
// harnesses. Never keep staging passwords in source or release BuildConfig.
val debugUatEmail = getConfigValue("MOBILE_UAT_EMAIL")
val debugUatPassword = getConfigValue("MOBILE_UAT_PASSWORD")
val githubReleasesApiUrl = getConfigValue("GITHUB_RELEASES_API_URL")
    .ifBlank { "https://api.github.com/repos/yogisyahroni/LANCAR/releases" }
val releaseCertificatePinPrimary = getConfigValue("API_CERT_SHA256_PIN_PRIMARY").trim()
val releaseCertificatePinBackup = getConfigValue("API_CERT_SHA256_PIN_BACKUP").trim()
val releaseCertificatePinningRequired = isEnabledFlag(getConfigValue("API_CERT_PINNING_REQUIRED"))
val githubReleaseUpdatesEnabled = isEnabledFlag(getConfigValue("GITHUB_RELEASE_UPDATES_ENABLED").ifBlank { "true" })
val customerTomTomAndroidApiKey = getFirstConfigValue(
    "TOMTOM_ANDROID_CUSTOMER_API_KEY",
    "CUSTOMER_TOMTOM_ANDROID_API_KEY"
)
val effectiveTomTomAndroidApiKey = customerTomTomAndroidApiKey
val googleCustomerWebClientId = getFirstConfigValue(
    "GOOGLE_CUSTOMER_WEB_CLIENT_ID",
    "GOOGLE_SERVER_CLIENT_ID"
)
val hasReleaseSigning = listOf(
    releaseKeystorePath,
    releaseKeystorePassword,
    releaseKeyAlias,
    releaseKeyPassword
).all { it.isNotBlank() }

gradle.taskGraph.whenReady {
    val requiresReleaseSigning = listOf(
        ":app:assembleRelease",
        ":app:bundleRelease",
        "assembleRelease",
        "bundleRelease"
    ).any { taskPath -> hasTask(taskPath) }

    if (requiresReleaseSigning && !hasReleaseSigning) {
        throw GradleException(
            "Release signing requires RELEASE_KEYSTORE_PATH, RELEASE_KEYSTORE_PASSWORD, " +
                "RELEASE_KEY_ALIAS, and RELEASE_KEY_PASSWORD."
        )
    }

    if (requiresReleaseSigning) {
        validateReleaseBaseUrl(releaseBaseUrl)
        validateReleaseCertificatePinConfig(
            releaseCertificatePinningRequired,
            releaseCertificatePinPrimary,
            releaseCertificatePinBackup
        )
        validateReleaseTomTomKeyConfig(
            "customer",
            customerTomTomAndroidApiKey,
            "TOMTOM_ANDROID_CUSTOMER_API_KEY or CUSTOMER_TOMTOM_ANDROID_API_KEY"
        )
    }
}

android {
    namespace = "com.tembus.customer"
    compileSdk = 36

    defaultConfig {
        applicationId = "com.tembus.customer"
        minSdk = 26
        targetSdk = 36
        versionCode = getVersionCode()
        versionName = getVersionName()

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
        vectorDrawables { useSupportLibrary = true }

        ndk {
            abiFilters += listOf("armeabi-v7a", "arm64-v8a")
        }

        buildConfigField("String", "TOMTOM_API_KEY", quoteBuildConfigString(effectiveTomTomAndroidApiKey))
        buildConfigField("String", "GOOGLE_SERVER_CLIENT_ID", quoteBuildConfigString(googleCustomerWebClientId))
        buildConfigField("String", "API_CERT_SHA256_PIN_PRIMARY", quoteBuildConfigString(releaseCertificatePinPrimary))
        buildConfigField("String", "API_CERT_SHA256_PIN_BACKUP", quoteBuildConfigString(releaseCertificatePinBackup))
        buildConfigField("boolean", "API_CERT_PINNING_REQUIRED", releaseCertificatePinningRequired.toString())
        buildConfigField("String", "UAT_EMAIL", quoteBuildConfigString(""))
        buildConfigField("String", "UAT_PASSWORD", quoteBuildConfigString(""))
    }

    signingConfigs {
        create("release") {
            if (hasReleaseSigning) {
                storeFile = file(releaseKeystorePath)
                storePassword = releaseKeystorePassword
                keyAlias = releaseKeyAlias
                keyPassword = releaseKeyPassword
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            if (hasReleaseSigning) {
                signingConfig = signingConfigs.getByName("release")
            }
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            buildConfigField("String", "BASE_URL", quoteBuildConfigString(releaseBuildConfigBaseUrl))
            // Signed release artifacts use the same controlled GitHub Release asset
            // as staging, with package/signature validation before installation.
            buildConfigField("boolean", "GITHUB_RELEASE_UPDATES_ENABLED", githubReleaseUpdatesEnabled.toString())
            buildConfigField("String", "GITHUB_RELEASES_API_URL", quoteBuildConfigString(githubReleasesApiUrl))
            buildConfigField("String", "GITHUB_RELEASE_ASSET_NAME", quoteBuildConfigString("tembus-customer-release.apk"))
        }
        debug { 
            isMinifyEnabled = false 
            buildConfigField("String", "BASE_URL", quoteBuildConfigString(debugBuildConfigBaseUrl))
            buildConfigField("String", "UAT_EMAIL", quoteBuildConfigString(debugUatEmail))
            buildConfigField("String", "UAT_PASSWORD", quoteBuildConfigString(debugUatPassword))
            buildConfigField("boolean", "GITHUB_RELEASE_UPDATES_ENABLED", "true")
            buildConfigField("String", "GITHUB_RELEASES_API_URL", quoteBuildConfigString(githubReleasesApiUrl))
            buildConfigField("String", "GITHUB_RELEASE_ASSET_NAME", quoteBuildConfigString("tembus-customer-release.apk"))
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    kotlinOptions { jvmTarget = "17" }

    buildFeatures { 
        compose = true 
        buildConfig = true
    }

    composeOptions { kotlinCompilerExtensionVersion = "1.5.5" }

    bundle {
        language { enableSplit = true }
        density { enableSplit = true }
        abi { enableSplit = true }
    }

    packaging {
        resources { excludes += "/META-INF/{AL2.0,LGPL2.1}" }
    }
}

kotlin {
    jvmToolchain(17)
}

dependencies {
    implementation("androidx.core:core-ktx:1.12.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.3")
    implementation("androidx.activity:activity-compose:1.8.1")

    val composeBom = platform("androidx.compose:compose-bom:2024.09.02")
    implementation(composeBom)
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.compose.ui:ui-tooling-preview")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")

    implementation("androidx.navigation:navigation-compose:2.8.3")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.8.3")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.8.3")

    // Firebase
    implementation(platform("com.google.firebase:firebase-bom:32.7.0"))
    implementation("com.google.firebase:firebase-messaging-ktx")
    implementation("com.google.firebase:firebase-analytics-ktx")
    implementation("com.google.firebase:firebase-crashlytics-ktx")

    // WorkManager for background handling
    implementation("androidx.work:work-runtime-ktx:2.9.0")

    // Google Auth Credential Manager
    implementation("androidx.credentials:credentials:1.2.2")
    implementation("androidx.credentials:credentials-play-services-auth:1.2.2")
    implementation("com.google.android.libraries.identity.googleid:googleid:1.1.1")

    // DataStore & Security
    implementation("androidx.datastore:datastore-preferences:1.0.0")
    implementation("androidx.security:security-crypto:1.1.0-alpha06")
    implementation("androidx.biometric:biometric:1.1.0")
    implementation("androidx.fragment:fragment-ktx:1.6.2")

    // Room Database for offline order queue (PTLAAA-45)
    val roomVersion = "2.6.1"
    implementation("androidx.room:room-runtime:$roomVersion")
    implementation("androidx.room:room-ktx:$roomVersion")
    ksp("androidx.room:room-compiler:$roomVersion")
    // Security Enhancement: SQLCipher for on-disk Room DB encryption.
    // Use the modern artifact because the legacy android-database-sqlcipher package
    // ships native libraries that are not compatible with Android 15+ 16 KB pages.
    implementation("androidx.sqlite:sqlite-ktx:2.4.0")
    implementation("net.zetetic:sqlcipher-android:4.10.0")
    implementation("com.getkeepsafe.relinker:relinker:1.4.5")

    // Networking
    implementation("com.squareup.retrofit2:retrofit:2.9.0")
    implementation("com.jakewharton.retrofit:retrofit2-kotlinx-serialization-converter:1.0.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.6.2")
    implementation("com.squareup.okhttp3:logging-interceptor:4.12.0")

    // Real-time Duplex Engine (Socket.IO) for In-App Chat sync
    implementation("io.socket:socket.io-client:2.1.2") {
        exclude(group = "org.json", module = "json")
    }

    // Coroutines
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-core:1.7.3")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.7.3")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-play-services:1.7.3")

    // ExifInterface for image rotation correction
    implementation("androidx.exifinterface:exifinterface:1.3.6")

    // Coil for image loading in Compose
    implementation("io.coil-kt:coil-compose:2.5.0")
    
    // Accompanist for runtime permissions in Compose
    implementation("com.google.accompanist:accompanist-permissions:0.32.0")

    // TomTom native map rendering for booking and live tracking surfaces.
    val tomTomMapsSdkVersion = "1.26.6"
    implementation("com.tomtom.sdk.maps:map-display:$tomTomMapsSdkVersion")
    implementation("com.google.android.gms:play-services-location:21.1.0")

    // WebRTC audio for secure in-app customer-courier calls.
    val streamWebRtcVersion = "1.3.9"
    implementation("io.getstream:stream-webrtc-android:$streamWebRtcVersion")

    // Testing
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.jetbrains.kotlinx:kotlinx-coroutines-test:1.7.3")
    testImplementation("io.mockk:mockk:1.13.8")
    testImplementation("androidx.arch.core:core-testing:2.2.0")
    testImplementation("app.cash.turbine:turbine:1.0.0") // Great for testing Flows!
    // RH-023/RH-024/RH-025 (paket 06): instrumented Compose tests run on the
    // API 37 emulator; espresso 3.5.1 cannot reflect InputManager.getInstance
    // there, so keep the tooling at a version that supports current platforms.
    androidTestImplementation("androidx.test.ext:junit:1.2.1")
    androidTestImplementation("androidx.test.espresso:espresso-core:3.7.0")
    androidTestImplementation(composeBom)
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    debugImplementation("androidx.compose.ui:ui-tooling")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
    // Development-only retained-object detection; never shipped in release APKs.
    debugImplementation("com.squareup.leakcanary:leakcanary-android:2.14")

    // Hilt
    implementation("com.google.dagger:hilt-android:2.48")
    ksp("com.google.dagger:hilt-android-compiler:2.48")
    implementation("androidx.hilt:hilt-navigation-compose:1.1.0")
    implementation("androidx.hilt:hilt-work:1.1.0")
    ksp("androidx.hilt:hilt-compiler:1.1.0")

    // AndroidX Core Splashscreen
    implementation("androidx.core:core-splashscreen:1.0.1")

    // Baseline Profile: runtime installation so debug/side-loaded APKs also get
    // pre-compiled hot methods (faster cold start / shorter splash).
    implementation("androidx.profileinstaller:profileinstaller:1.3.1")
}
