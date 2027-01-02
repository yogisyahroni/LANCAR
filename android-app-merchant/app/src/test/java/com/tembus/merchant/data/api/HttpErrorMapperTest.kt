package com.tembus.merchant.data.api

import java.io.IOException
import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.time.Instant
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import retrofit2.HttpException
import retrofit2.Response

class HttpErrorMapperTest {
    private val now = Instant.parse("2015-10-21T07:28:00Z").epochSecond

    @Test
    fun `401 maps to unauthorized and requires login`() {
        val error = HttpErrorMapper.fromHttp(401)
        assertEquals(HttpErrorCategory.UNAUTHORIZED, error?.category)
        assertEquals(401, error?.statusCode)
        assertTrue(error?.requiresLogin == true)
        assertFalse(error?.retryable == true)
        assertEquals("Sesi Anda sudah berakhir. Silakan masuk kembali.", error?.userMessage)
    }

    @Test
    fun `403 maps to forbidden without login flag`() {
        val error = HttpErrorMapper.fromHttp(403)
        assertEquals(HttpErrorCategory.FORBIDDEN, error?.category)
        assertEquals("Anda tidak memiliki izin untuk melakukan tindakan ini.", error?.userMessage)
        assertFalse(error?.requiresLogin == true)
        assertFalse(error?.retryable == true)
    }

    @Test
    fun `409 maps to conflict`() {
        val error = HttpErrorMapper.fromHttp(409)
        assertEquals(HttpErrorCategory.CONFLICT, error?.category)
        assertEquals("Data sudah berubah di server. Muat ulang lalu coba lagi.", error?.userMessage)
        assertFalse(error?.retryable == true)
    }

    @Test
    fun `429 parses delta seconds and includes countdown`() {
        val error = HttpErrorMapper.fromHttp(429, " 120 ", now)
        assertEquals(HttpErrorCategory.RATE_LIMITED, error?.category)
        assertEquals(120L, error?.retryAfterSeconds)
        assertTrue(error?.retryable == true)
        assertEquals("Terlalu banyak permintaan. Coba lagi dalam 120 detik.", error?.userMessage)
    }

    @Test
    fun `429 parses HTTP-date and rounds up remaining seconds`() {
        val error = HttpErrorMapper.fromHttp(429, "Wed, 21 Oct 2015 07:28:30 GMT", now)
        assertEquals(30L, error?.retryAfterSeconds)
        assertEquals("Terlalu banyak permintaan. Coba lagi dalam 30 detik.", error?.userMessage)
    }

    @Test
    fun `429 parses obsolete HTTP-date formats`() {
        val rfc850 = HttpErrorMapper.fromHttp(429, "Wednesday, 21-Oct-15 07:29:00 GMT", now)
        assertEquals(60L, rfc850?.retryAfterSeconds)
        val asctime = HttpErrorMapper.fromHttp(429, "Wed Oct 21 07:28:10 2015", now)
        assertEquals(10L, asctime?.retryAfterSeconds)
    }

    @Test
    fun `429 clamps negative and huge values and falls back when invalid`() {
        assertEquals(0L, HttpErrorMapper.fromHttp(429, "-15", now)?.retryAfterSeconds)
        assertEquals(
            HttpErrorMapper.MAX_RETRY_AFTER_SECONDS,
            HttpErrorMapper.fromHttp(429, "999999", now)?.retryAfterSeconds,
        )
        val past = HttpErrorMapper.fromHttp(429, "Wed, 21 Oct 2015 07:27:00 GMT", now)
        assertEquals(0L, past?.retryAfterSeconds)
        val missing = HttpErrorMapper.fromHttp(429, null, now)
        assertNull(missing?.retryAfterSeconds)
        assertEquals("Terlalu banyak permintaan. Coba lagi beberapa saat lagi.", missing?.userMessage)
        val invalid = HttpErrorMapper.fromHttp(429, "later please", now)
        assertNull(invalid?.retryAfterSeconds)
        assertEquals("Terlalu banyak permintaan. Coba lagi beberapa saat lagi.", invalid?.userMessage)
    }

    @Test
    fun `5xx maps to retryable server error`() {
        val error500 = HttpErrorMapper.fromHttp(500)
        val error503 = HttpErrorMapper.fromHttp(503)
        assertEquals(HttpErrorCategory.SERVER, error500?.category)
        assertEquals(HttpErrorCategory.SERVER, error503?.category)
        assertTrue(error500?.retryable == true)
        assertTrue(error503?.retryable == true)
        assertEquals("Server sedang bermasalah. Coba lagi beberapa saat lagi.", error503?.userMessage)
    }

    @Test
    fun `offline and transport exceptions map to retryable network error`() {
        val errors = listOf(
            IOException("socket closed"),
            UnknownHostException("api.tembus.test"),
            ConnectException("connection refused"),
            SocketTimeoutException("timeout"),
        )
        errors.forEach { throwable ->
            val mapped = HttpErrorMapper.fromThrowable(throwable)
            assertEquals(HttpErrorCategory.NETWORK, mapped?.category)
            assertTrue(mapped?.retryable == true)
            assertEquals("Koneksi bermasalah. Periksa internet lalu coba lagi.", mapped?.userMessage)
        }
    }

    @Test
    fun `retrofit HttpException maps by status code`() {
        val unauthorized = HttpException(
            Response.error<Any>(401, "{}".toResponseBody("application/json".toMediaType()))
        )
        val unavailable = HttpException(
            Response.error<Any>(503, "{}".toResponseBody("application/json".toMediaType()))
        )
        assertEquals(HttpErrorCategory.UNAUTHORIZED, HttpErrorMapper.fromThrowable(unauthorized)?.category)
        assertEquals(HttpErrorCategory.SERVER, HttpErrorMapper.fromThrowable(unavailable)?.category)
    }

    @Test
    fun `typed HttpErrorException preserves mapped error`() {
        val original = HttpError(HttpErrorCategory.RATE_LIMITED, 429, 45L)
        val mapped = HttpErrorMapper.fromThrowable(HttpErrorException(original))
        assertEquals(original, mapped)
    }

    @Test
    fun `success and unmapped statuses return null`() {
        assertNull(HttpErrorMapper.fromHttp(200))
        assertNull(HttpErrorMapper.fromHttp(204))
        assertNull(HttpErrorMapper.fromHttp(400))
        assertNull(HttpErrorMapper.fromHttp(404))
        assertNull(HttpErrorMapper.fromThrowable(null))
        assertNull(HttpErrorMapper.fromThrowable(IllegalStateException("boom")))
    }
}
