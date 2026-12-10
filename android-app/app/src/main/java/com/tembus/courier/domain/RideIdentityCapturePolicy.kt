package com.tembus.courier.domain

/**
 * RH-026: what the driver must capture before a ride application can be sent.
 *
 * The capture step is where identity documents enter the system, so the rules
 * live in one pure object instead of being scattered across the screen. Two
 * properties matter and both are enforced here rather than in the UI:
 *
 * 1. Nothing is captured before consent is recorded. A screen that lets the
 *    driver photograph a KTP first and ask afterwards has already processed the
 *    data.
 * 2. A failed upload never leaves a half-submitted application behind. The
 *    driver can retry the failed document alone; the completed ones stay done.
 */
object RideIdentityCapturePolicy {

    /** Documents ride verification needs. Order is the order we ask for them. */
    enum class DocumentKind(val wireValue: String, val title: String, val guidance: String) {
        KTP(
            wireValue = "ktp",
            title = "Foto KTP",
            guidance = "Letakkan KTP di permukaan datar, pastikan NIK dan nama terbaca dan tidak terhalang pantulan."
        ),
        SELFIE(
            wireValue = "selfie",
            title = "Foto wajah",
            guidance = "Lepas helm dan masker, hadapkan wajah ke kamera dalam cahaya cukup."
        )
    }

    val requiredDocuments: List<DocumentKind> = listOf(DocumentKind.KTP, DocumentKind.SELFIE)

    /** 5 MB. Below the server's upload ceiling and above any phone camera JPEG. */
    const val MAX_BYTES: Int = 5 * 1024 * 1024

    /** Capture is blocked until the consent text has been accepted. */
    fun canStartCapture(consentRecorded: Boolean): Boolean = consentRecorded

    /** The next document the driver should capture, or null when all are done. */
    fun nextDocument(captured: Set<DocumentKind>): DocumentKind? =
        requiredDocuments.firstOrNull { it !in captured }

    fun isComplete(captured: Set<DocumentKind>): Boolean =
        requiredDocuments.all { it in captured }

    /**
     * Rejects an image before it reaches the network.
     *
     * Size is checked here because a rejected upload costs the driver a minute
     * on mobile data and returns an error the screen cannot explain.
     */
    fun validateImage(byteCount: Int, mimeType: String?): String? = when {
        byteCount <= 0 -> "Berkas foto kosong. Coba ambil ulang."
        byteCount > MAX_BYTES -> "Foto lebih dari 5 MB. Ambil ulang dengan resolusi lebih rendah."
        mimeType != null && !mimeType.startsWith("image/") -> "Berkas harus berupa foto."
        else -> null
    }

    /**
     * What the driver sees when the camera permission is refused.
     *
     * `permanentlyDenied` is a different situation from a single refusal: the
     * system will no longer show a dialog, so telling the driver to "try again"
     * would loop them forever. Only the settings path can recover it.
     */
    fun permissionDeniedCopy(permanentlyDenied: Boolean): PermissionCopy =
        if (permanentlyDenied) {
            PermissionCopy(
                headline = "Izin kamera diblokir",
                body = "Aplikasi tidak bisa meminta izin lagi. Buka Pengaturan, pilih Izin, lalu aktifkan Kamera.",
                actionLabel = "Buka Pengaturan"
            )
        } else {
            PermissionCopy(
                headline = "Izin kamera dibutuhkan",
                body = "Kami perlu kamera untuk memotret KTP dan wajah Anda. Foto hanya dikirim ke server kami untuk verifikasi.",
                actionLabel = "Izinkan kamera"
            )
        }

    data class PermissionCopy(
        val headline: String,
        val body: String,
        val actionLabel: String
    )

    /** The consent text shown before any camera opens. */
    fun consentLines(): List<String> = listOf(
        "Foto KTP dan wajah diproses untuk verifikasi driver ride.",
        "Foto disimpan terbatas dan hanya dibuka tim verifikasi.",
        "Anda bisa meminta penghapusan data sesuai kebijakan privasi."
    )

    /** Upload state for one document, kept separate so a retry is per document. */
    sealed interface UploadState {
        data object Pending : UploadState
        data object Uploading : UploadState
        data class Uploaded(val fileUrl: String) : UploadState
        data class Failed(val message: String) : UploadState
    }

    fun canSubmit(states: Map<DocumentKind, UploadState>): Boolean =
        requiredDocuments.all { states[it] is UploadState.Uploaded }

    /** Documents that still need attention, in asking order. */
    fun outstanding(states: Map<DocumentKind, UploadState>): List<DocumentKind> =
        requiredDocuments.filter { states[it] !is UploadState.Uploaded }

    /**
     * Turns a transport failure into something the driver can act on.
     *
     * The rule: an unreachable server is retryable and must say so; a server
     * rejection is not retryable by tapping again and must not pretend to be.
     */
    fun uploadFailureCopy(httpStatus: Int?): String = when {
        httpStatus == null -> "Koneksi terputus. Periksa jaringan lalu coba lagi."
        httpStatus == 401 || httpStatus == 403 -> "Sesi Anda berakhir. Masuk ulang untuk melanjutkan."
        httpStatus == 413 -> "Foto terlalu besar. Ambil ulang dengan resolusi lebih rendah."
        httpStatus == 415 -> "Format foto tidak didukung. Ambil ulang lewat kamera."
        httpStatus == 429 -> "Terlalu banyak percobaan. Tunggu sebentar lalu coba lagi."
        httpStatus >= 500 -> "Server sedang bermasalah. Coba lagi beberapa saat."
        else -> "Foto gagal diunggah. Coba lagi."
    }
}
