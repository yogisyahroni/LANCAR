package com.tembus.courier.domain

/**
 * RH-028: the boarding PIN the passenger reads out to the driver.
 *
 * The server is the gate (`boarding_pin.go`): it stores only HMAC(pin, pepper),
 * counts attempts and locks the edge after three failures. This file exists so the
 * driver can be told the difference between "wrong PIN" and "locked" from the HTTP
 * status alone — the backend returns 422 / 423 / 400 for those three cases.
 *
 * PIN digits never leave this object as a number. `GenerateBoardingPIN` in the
 * backend emits four ASCII bytes and leading zeros are significant, so parsing to
 * Int here would silently turn "0042" into 42 and fail every such passenger.
 */
enum class RideBoardingPinFailure {
    NONE,
    REQUIRED,
    INVALID,
    LOCKED,
    SERVER_ERROR
}

object RideBoardingPinPolicy {

    /** Matches `GenerateBoardingPIN`: exactly four digits. */
    const val PIN_LENGTH = 4

    /**
     * Attempts before the server locks the edge. Mirrors
     * `DefaultBoardingPINMaxAttempts` in the backend: five, because a four-digit PIN
     * read out loud in traffic is regularly misheard once, and three would leave an
     * honest passenger waiting on support after two typos.
     */
    const val MAX_ATTEMPTS = 5

    fun fromHttpStatus(status: Int): RideBoardingPinFailure = when (status) {
        400 -> RideBoardingPinFailure.REQUIRED
        422 -> RideBoardingPinFailure.INVALID
        423 -> RideBoardingPinFailure.LOCKED
        in 200..299 -> RideBoardingPinFailure.NONE
        else -> RideBoardingPinFailure.SERVER_ERROR
    }

    /**
     * Digits only, exactly four. Anything else stays on the keypad: sending a
     * three-digit PIN spends one of three attempts on a typo the driver already
     * knows about.
     */
    fun isValidPin(input: String?): Boolean =
        input != null && input.length == PIN_LENGTH && input.all { it in '0'..'9' }

    /**
     * Accepts what a driver actually types: pasted text, spaces from a clipboard,
     * or a PIN read aloud with a pause. Only digits survive, capped at four so the
     * field cannot grow past the real length.
     */
    fun normalizeInput(raw: String?): String =
        raw?.filter { it in '0'..'9' }?.take(PIN_LENGTH) ?: ""

    fun canSubmit(input: String?, submitting: Boolean, locked: Boolean): Boolean =
        !submitting && !locked && isValidPin(input)

    fun canRetry(failure: RideBoardingPinFailure): Boolean = when (failure) {
        RideBoardingPinFailure.INVALID, RideBoardingPinFailure.REQUIRED -> true
        // Locked is a wait, not a retry: the button goes away and support is offered.
        RideBoardingPinFailure.LOCKED, RideBoardingPinFailure.SERVER_ERROR, RideBoardingPinFailure.NONE -> false
    }

    /** True when the app should stop asking for a PIN and offer support instead. */
    fun isTerminal(failure: RideBoardingPinFailure): Boolean = failure == RideBoardingPinFailure.LOCKED

    fun message(failure: RideBoardingPinFailure, attemptsUsed: Int = 0, maxAttempts: Int = MAX_ATTEMPTS): String =
        when (failure) {
            RideBoardingPinFailure.NONE -> ""
            RideBoardingPinFailure.REQUIRED ->
                "Minta penumpang menyebutkan PIN $PIN_LENGTH angka, lalu masukkan."
            RideBoardingPinFailure.INVALID -> {
                val left = (maxAttempts - attemptsUsed).coerceAtLeast(0)
                if (left > 0) {
                    "PIN tidak cocok. Sisa kesempatan: $left."
                } else {
                    "PIN tidak cocok."
                }
            }
            RideBoardingPinFailure.LOCKED ->
                "PIN terkunci setelah $maxAttempts percobaan. Minta penumpang menghubungi dukungan; jangan mencoba lagi di aplikasi."
            RideBoardingPinFailure.SERVER_ERROR ->
                "Perjalanan belum bisa dimulai karena gangguan koneksi ke server. Coba lagi sebentar lagi."
        }

    /**
     * Lock expiry comes from the server clock at lock time. Counts down in whole
     * seconds and never goes negative, so a device clock that runs fast cannot
     * re-open the gate before the server would.
     */
    fun lockRemainingSeconds(lockedUntilMillis: Long?, nowMillis: Long): Int {
        val until = lockedUntilMillis ?: return 0
        val remaining = until - nowMillis
        if (remaining <= 0) return 0
        return ((remaining + 999) / 1000).toInt()
    }

    fun lockCountdownLabel(lockedUntilMillis: Long?, nowMillis: Long): String {
        val seconds = lockRemainingSeconds(lockedUntilMillis, nowMillis)
        if (seconds <= 0) return ""
        val minutes = seconds / 60
        val rest = seconds % 60
        return "Coba lagi dalam %d:%02d".format(minutes, rest)
    }

    /**
     * The PIN is shown on the passenger's screen; it is a shared secret for one
     * trip. It must never reach a log or a crash report.
     */
    fun redactForLog(input: String?): String = if (isValidPin(input)) "••••" else ""
}
