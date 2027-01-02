package com.tembus.courier.data.repository

import com.tembus.courier.data.api.HttpErrorMapper

/**
 * A status transition the server refused, carrying the HTTP status so the UI can
 * tell a user mistake from an outage.
 *
 * Extends [IllegalStateException] on purpose: every existing `catch` block and
 * every existing test that expected `IllegalStateException` from a server-first
 * transition keeps working unchanged.
 */
class ServerStatusRejection(
    val httpStatus: Int,
    serverMessage: String? = null
) : IllegalStateException(serverMessage?.takeIf { it.isNotBlank() } ?: fallbackMessage(httpStatus))

private fun fallbackMessage(httpStatus: Int): String =
    HttpErrorMapper.fromHttp(httpStatus)?.userMessage ?: when (httpStatus) {
        400 -> "Permintaan belum lengkap. Periksa data lalu coba lagi."
        422 -> "Data yang dikirim tidak diterima server."
        423 -> "Terkunci sementara karena percobaan berulang. Hubungi dukungan."
        else -> "Tahap layanan belum diterima server. Periksa koneksi lalu coba lagi."
    }
