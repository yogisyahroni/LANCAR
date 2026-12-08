package com.tembus.customer.ui.screens.auth

import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * UX-AUTH-1: satu logika digit OTP untuk kedua layar — paste terdistribusi,
 * digit non-numeric diabaikan, backspace menghapus kotak sebelumnya bila aktif kosong.
 */
class OtpDigitInputLogicTest {

    private fun empty() = List(6) { "" }

    @Test
    fun singleDigitReplacesActiveBox() {
        val values = OtpDigitInputLogic.onDigitChange(empty(), 2, "7")
        assertEquals("", values[0])
        assertEquals("7", values[2])
    }

    @Test
    fun pasteDistributesFromActiveIndex() {
        val values = OtpDigitInputLogic.onDigitChange(empty(), 0, "123456")
        assertEquals(listOf("1", "2", "3", "4", "5", "6"), values)
    }

    @Test
    fun pasteTruncatesToOtpLength() {
        val values = OtpDigitInputLogic.onDigitChange(empty(), 4, "998877")
        assertEquals(listOf("", "", "", "", "9", "9"), values)
    }

    @Test
    fun nonDigitInputIsIgnored() {
        val values = OtpDigitInputLogic.onDigitChange(empty(), 0, "a")
        assertEquals(empty(), values)
    }

    @Test
    fun backspaceClearsActiveBox() {
        val filled = listOf("1", "2", "3", "", "", "")
        val values = OtpDigitInputLogic.onBackspace(filled, 2)
        assertEquals(listOf("1", "2", "", "", "", ""), values)
    }

    @Test
    fun backspaceOnEmptyBoxClearsPrevious() {
        val filled = listOf("1", "2", "", "", "", "")
        val values = OtpDigitInputLogic.onBackspace(filled, 2)
        assertEquals(listOf("1", "", "", "", "", ""), values)
    }

    @Test
    fun backspaceOnFirstBoxIsNoop() {
        val values = OtpDigitInputLogic.onBackspace(empty(), 0)
        assertEquals(empty(), values)
    }
}
