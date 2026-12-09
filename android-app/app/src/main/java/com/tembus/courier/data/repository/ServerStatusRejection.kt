package com.tembus.courier.data.repository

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

private fun fallbackMessage(httpStatus: Int): String = when (httpStatus) {
    400 -> "Permintaan belum lengkap. Periksa data lalu coba lagi."
    409 -> "Data sudah berubah di server. Muat ulang lalu coba lagi."
    422 -> "Data yang dikirim tidak diterima server."
    423 -> "Terkunci sementara karena percobaan berulang. Hubungi dukungan."
    in 500..599 -> "Server sedang bermasalah. Coba lagi sebentar lagi."
    else -> "Tahap layanan belum diterima server. Periksa koneksi lalu coba lagi."
}
