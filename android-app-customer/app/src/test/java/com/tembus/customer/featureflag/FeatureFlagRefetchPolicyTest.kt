package com.tembus.customer.featureflag

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-022/023: flag refetch throttling. The dashboard refreshes flags after
 * login, and the throttle keeps a resumed dashboard from hammering the
 * endpoint while still allowing the first post-login fetch.
 */
class FeatureFlagRefetchPolicyTest {

    private val manager = FeatureFlagManager

    @Test
    fun `first ever fetch is allowed`() {
        assertTrue(manager.shouldFetch(nowMs = 1_000_000L, lastAttemptMs = 0L))
    }

    @Test
    fun `second fetch is throttled inside the interval`() {
        val last = 1_000_000L
        assertFalse(manager.shouldFetch(nowMs = last + 59_999L, lastAttemptMs = last))
    }

    @Test
    fun `fetch is allowed once the interval has passed`() {
        val last = 1_000_000L
        assertTrue(manager.shouldFetch(nowMs = last + 60_000L, lastAttemptMs = last))
    }
}
