package com.tembus.customer.ui.navigation

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-022 acceptance criteria (paket 06): deep link ke alur ride lewat
 * kebijakan deep link yang ada; kode lain tidak berubah hasilnya.
 */
class CustomerDeepLinkRideTest {

    @Test
    fun rideDeepLinksResolveToTheRideHomeTarget() {
        assertEquals(
            CustomerDeepLinkTarget.RideHome,
            resolveCustomerDeepLink("tembus", "ride", emptyList()),
        )
        assertEquals(
            CustomerDeepLinkTarget.RideHome,
            resolveCustomerDeepLink("tembus", "ride", listOf("home")),
        )
    }

    @Test
    fun nonRideSchemesAndHostsAreStillRejected() {
        assertNull(resolveCustomerDeepLink("https", "ride", emptyList()))
        assertNull(resolveCustomerDeepLink("tembus", "rides", emptyList()))
        assertNull(resolveCustomerDeepLink("tembus", "ride", listOf("other")))
    }

    @Test
    fun existingDeepLinkBehaviourIsUnchanged() {
        // Regresi: target lama tetap persis.
        assertEquals(
            CustomerDeepLinkTarget.Booking(null),
            resolveCustomerDeepLink("tembus", "booking", emptyList()),
        )
        assertEquals(
            CustomerDeepLinkTarget.Tracking("o1"),
            resolveCustomerDeepLink("tembus", "orders", listOf("o1", "tracking")),
        )
        assertEquals(
            CustomerDeepLinkTarget.OrderDetail("o2"),
            resolveCustomerDeepLink("tembus", "orders", listOf("o2")),
        )
        assertNull(resolveCustomerDeepLink("tembus", "orders", listOf("o1", "unknown")))
    }
}
