package com.tembus.courier.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * F1: the client must accept exactly what the backend accepts, otherwise the
 * driver fills a valid form and the server answers 400 for a reason the screen
 * cannot explain.
 */
class RidePassengerRatingPolicyTest {

    @Test
    fun `comment is optional`() {
        assertNull(RidePassengerRatingPolicy.commentError(""))
        assertNull(RidePassengerRatingPolicy.commentError("   "))
        assertTrue(RidePassengerRatingPolicy.canSubmit(score = 5, comment = "", submitting = false, handled = false))
    }

    @Test
    fun `short comment is rejected after trim`() {
        assertEquals("Komentar minimal 10 karakter atau kosongkan.", RidePassengerRatingPolicy.commentError("  pendek  "))
        assertFalse(RidePassengerRatingPolicy.canSubmit(score = 5, comment = "pendek", submitting = false, handled = false))
    }

    @Test
    fun `comment length boundary is inclusive`() {
        val ten = "a".repeat(RidePassengerRatingPolicy.MIN_COMMENT_CHARS)
        val max = "a".repeat(RidePassengerRatingPolicy.MAX_COMMENT_CHARS)
        val over = "a".repeat(RidePassengerRatingPolicy.MAX_COMMENT_CHARS + 1)

        assertNull(RidePassengerRatingPolicy.commentError(ten))
        assertNull(RidePassengerRatingPolicy.commentError(max))
        assertEquals("Komentar maksimal 500 karakter.", RidePassengerRatingPolicy.commentError(over))
    }

    @Test
    fun `emoji counts per code point like the server rune count`() {
        // 10 emoji are 20 UTF-16 units but 10 code points, so the server accepts
        // them; String.length alone would have shown "minimal 10" forever.
        val emoji = "😀".repeat(10)
        assertEquals(20, emoji.length)
        assertEquals(10, RidePassengerRatingPolicy.commentLength(emoji))
        assertNull(RidePassengerRatingPolicy.commentError(emoji))
    }

    @Test
    fun `score must stay between 1 and 5`() {
        assertFalse(RidePassengerRatingPolicy.canSubmit(score = 0, comment = "", submitting = false, handled = false))
        assertFalse(RidePassengerRatingPolicy.canSubmit(score = 6, comment = "", submitting = false, handled = false))
        assertTrue(RidePassengerRatingPolicy.canSubmit(score = 1, comment = "", submitting = false, handled = false))
        assertTrue(RidePassengerRatingPolicy.canSubmit(score = 5, comment = "", submitting = false, handled = false))
    }

    @Test
    fun `in flight and handled ratings cannot be submitted again`() {
        assertFalse(RidePassengerRatingPolicy.canSubmit(score = 5, comment = "", submitting = true, handled = false))
        assertFalse(RidePassengerRatingPolicy.canSubmit(score = 5, comment = "", submitting = false, handled = true))
    }

    @Test
    fun `tag codes match the backend closed set`() {
        assertEquals(
            listOf("late_at_pickup", "rude", "safety_concern", "unclean", "no_show_risk"),
            RidePassengerRatingPolicy.TAGS.map { it.code }
        )
    }
}
