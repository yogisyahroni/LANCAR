package com.tembus.courier.domain

/**
 * F1: aturan rating driver ke penumpang, cermin dari
 * backend/order-service/internal/domain/ride_rating.go.
 *
 * Dipisah dari ViewModel supaya batasnya bisa diuji tanpa server: skor 1..5,
 * komentar kosong atau 10 sampai 500 rune, dan himpunan tag tertutup yang harus
 * sama dengan yang diterima backend. Kalau salah satu berbeda, server menolak
 * dengan 400 dan pengemudi melihat kegagalan yang tidak bisa ia perbaiki.
 */
object RidePassengerRatingPolicy {

    const val MIN_COMMENT_CHARS = 10
    const val MAX_COMMENT_CHARS = 500

    data class Tag(val code: String, val label: String)

    /** Kode harus sama persis dengan RidePassengerRatingTag di backend. */
    val TAGS: List<Tag> = listOf(
        Tag("late_at_pickup", "Terlambat di titik jemput"),
        Tag("rude", "Tidak sopan"),
        Tag("safety_concern", "Masalah keselamatan"),
        Tag("unclean", "Kotor"),
        Tag("no_show_risk", "Berisiko tidak muncul")
    )

    /**
     * Backend menghitung rune, bukan unit UTF-16 seperti [String.length], jadi
     * emoji dihitung satu karakter di sini juga. Tanpa ini komentar 10 emoji
     * lolos di klien lalu ditolak server.
     */
    fun commentLength(comment: String): Int {
        val trimmed = comment.trim()
        return trimmed.codePointCount(0, trimmed.length)
    }

    fun commentError(comment: String): String? {
        val length = commentLength(comment)
        return when {
            length == 0 -> null
            length < MIN_COMMENT_CHARS -> "Komentar minimal $MIN_COMMENT_CHARS karakter atau kosongkan."
            length > MAX_COMMENT_CHARS -> "Komentar maksimal $MAX_COMMENT_CHARS karakter."
            else -> null
        }
    }

    fun canSubmit(score: Int, comment: String, submitting: Boolean, handled: Boolean): Boolean =
        !submitting && !handled && score in 1..5 && commentError(comment) == null
}
