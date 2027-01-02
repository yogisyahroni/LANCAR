package com.tembus.customer.data.api

import java.io.IOException
import java.time.LocalDateTime
import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.util.Locale
import retrofit2.HttpException

/**
 * Uniform HTTP/transport error categories shared by all Android apps.
 */
enum class HttpErrorCategory {
    UNAUTHORIZED,
    FORBIDDEN,
    CONFLICT,
    RATE_LIMITED,
    SERVER,
    NETWORK,
}

data class HttpError(
    val category: HttpErrorCategory,
    val statusCode: Int? = null,
    val retryAfterSeconds: Long? = null,
) {
    val retryable: Boolean
        get() = category == HttpErrorCategory.RATE_LIMITED ||
            category == HttpErrorCategory.SERVER ||
            category == HttpErrorCategory.NETWORK

    val requiresLogin: Boolean
        get() = category == HttpErrorCategory.UNAUTHORIZED

    val userMessage: String
        get() = when (category) {
            HttpErrorCategory.UNAUTHORIZED ->
                "Sesi Anda sudah berakhir. Silakan masuk kembali."
            HttpErrorCategory.FORBIDDEN ->
                "Anda tidak memiliki izin untuk melakukan tindakan ini."
            HttpErrorCategory.CONFLICT ->
                "Data sudah berubah di server. Muat ulang lalu coba lagi."
            HttpErrorCategory.RATE_LIMITED -> if (retryAfterSeconds != null) {
                "Terlalu banyak permintaan. Coba lagi dalam $retryAfterSeconds detik."
            } else {
                "Terlalu banyak permintaan. Coba lagi beberapa saat lagi."
            }
            HttpErrorCategory.SERVER ->
                "Server sedang bermasalah. Coba lagi beberapa saat lagi."
            HttpErrorCategory.NETWORK ->
                "Koneksi bermasalah. Periksa internet lalu coba lagi."
        }
}

class HttpErrorException(val httpError: HttpError) : Exception(httpError.userMessage)

object HttpErrorMapper {
    const val MAX_RETRY_AFTER_SECONDS = 86_400L

    private val HTTP_DATE_FORMATTER: DateTimeFormatter = DateTimeFormatter.RFC_1123_DATE_TIME
    private val RFC850_FORMATTER: DateTimeFormatter =
        DateTimeFormatter.ofPattern("EEEE, dd-MMM-yy HH:mm:ss zzz", Locale.US)
    private val ASCTIME_FORMATTER: DateTimeFormatter =
        DateTimeFormatter.ofPattern("EEE MMM d HH:mm:ss yyyy", Locale.US)

    fun fromHttp(
        statusCode: Int,
        retryAfterHeader: String? = null,
        nowEpochSeconds: Long = System.currentTimeMillis() / 1000L,
    ): HttpError? = when (statusCode) {
        401 -> HttpError(HttpErrorCategory.UNAUTHORIZED, statusCode)
        403 -> HttpError(HttpErrorCategory.FORBIDDEN, statusCode)
        409 -> HttpError(HttpErrorCategory.CONFLICT, statusCode)
        429 -> HttpError(
            HttpErrorCategory.RATE_LIMITED,
            statusCode,
            parseRetryAfterSeconds(retryAfterHeader, nowEpochSeconds),
        )
        in 500..599 -> HttpError(HttpErrorCategory.SERVER, statusCode)
        else -> null
    }

    fun fromThrowable(error: Throwable?): HttpError? = when (error) {
        null -> null
        is HttpErrorException -> error.httpError
        is HttpException -> fromHttp(
            statusCode = error.code(),
            retryAfterHeader = error.response()?.headers()?.get("Retry-After"),
        )
        is IOException -> HttpError(HttpErrorCategory.NETWORK)
        else -> null
    }

    /**
     * Parses Retry-After as delta-seconds or HTTP-date (RFC 1123, RFC 850, asctime).
     * Negative or past values clamp to 0. Values above MAX_RETRY_AFTER_SECONDS clamp
     * to the cap. Missing or unparseable values return null, and the UI falls back
     * to the generic 429 message without a countdown.
     */
    fun parseRetryAfterSeconds(header: String?, nowEpochSeconds: Long): Long? {
        val raw = header?.trim().orEmpty()
        if (raw.isEmpty()) return null
        raw.toLongOrNull()?.let { seconds ->
            return seconds.coerceIn(0L, MAX_RETRY_AFTER_SECONDS)
        }
        val targetEpochSeconds = parseHttpDate(raw) ?: return null
        return (targetEpochSeconds - nowEpochSeconds).coerceIn(0L, MAX_RETRY_AFTER_SECONDS)
    }

    private fun parseHttpDate(raw: String): Long? {
        tryParseZoned(raw, HTTP_DATE_FORMATTER)?.let { return it.toInstant().epochSecond }
        tryParseZoned(raw, RFC850_FORMATTER)?.let { return it.toInstant().epochSecond }
        return try {
            LocalDateTime.parse(raw, ASCTIME_FORMATTER).toInstant(ZoneOffset.UTC).epochSecond
        } catch (_: DateTimeParseException) {
            null
        }
    }

    private fun tryParseZoned(raw: String, formatter: DateTimeFormatter): ZonedDateTime? {
        return try {
            ZonedDateTime.parse(raw, formatter.withLocale(Locale.US))
        } catch (_: DateTimeParseException) {
            null
        }
    }
}
