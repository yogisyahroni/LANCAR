package com.tembus.customer.ui.screens.auth

/**
 * UX-AUTH-1: logika input OTP 6 digit dipusatkan di satu helper murni agar
 * kedua layar OTP (OtpScreen — phone login, OtpVerifyScreen — google step-up)
 * tidak punya dua implementasi yang bisa drift.
 *
 * Aturan standar industri:
 * - Paste (multi-digit) didistribusikan mulai dari index aktif, dipotong
 *   ke panjang OTP.
 * - Digit non-numeric diabaikan.
 * - Backspace: menghapus digit di kotak aktif; bila kosong, menghapus kotak
 *   sebelumnya (pemindahan fokus tetap di UI).
 */
object OtpDigitInputLogic {

    fun onDigitChange(values: List<String>, index: Int, input: String, otpLength: Int = 6): List<String> {
        val digits = input.filter { it.isDigit() }
        if (digits.isEmpty()) return values
        if (digits.length > 1) {
            // Paste: isi mulai index aktif, potong ke panjang OTP.
            val result = values.toMutableList()
            for ((offset, char) in digits.withIndex()) {
                val target = index + offset
                if (target >= otpLength) break
                result[target] = char.toString()
            }
            return result
        }
        val result = values.toMutableList()
        result[index] = digits
        return result
    }

    fun onBackspace(values: List<String>, index: Int): List<String> {
        val result = values.toMutableList()
        if (result.getOrNull(index)?.isNotEmpty() == true) {
            result[index] = ""
            return result
        }
        val previous = index - 1
        if (previous >= 0) {
            result[previous] = ""
        }
        return result
    }
}
