package com.tembus.courier.ui.screens

import com.tembus.courier.data.model.CourierEarningsTransaction
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WalletHeldTransactionTest {
    private fun transaction(
        direction: String = "credit",
        settlementStatus: String = "available",
        withdrawable: Boolean = true,
        occurredAtLocal: String? = null,
        amountIdr: Int = 0
    ) = CourierEarningsTransaction(
        id = "ledger-1",
        direction = direction,
        settlementStatus = settlementStatus,
        withdrawable = withdrawable,
        occurredAtLocal = occurredAtLocal,
        amountIdr = amountIdr
    )

    @Test
    fun heldIncentiveCreditIsHeldEvenWithoutNormalizedStatus() {
        assertTrue(isHeldWalletTransaction(transaction(settlementStatus = "held", withdrawable = false)))
        assertTrue(isHeldWalletTransaction(transaction(settlementStatus = "available", withdrawable = false)))
    }

    @Test
    fun availableCreditDebitAndCancelledCreditAreNotHeld() {
        assertFalse(isHeldWalletTransaction(transaction()))
        assertFalse(isHeldWalletTransaction(transaction(direction = "debit", withdrawable = false)))
        assertFalse(isHeldWalletTransaction(transaction(settlementStatus = "cancelled", withdrawable = false)))
    }

    @Test
    fun heldRowReadsAsDitahanAndNeverAsEarnedCredit() {
        val held = transaction(settlementStatus = "held", withdrawable = false)
        assertEquals("Ditahan", walletTransactionSubtitle(held))
        assertEquals("", walletTransactionAmountPrefix(held))

        val heldWithDate = transaction(settlementStatus = "held", withdrawable = false, occurredAtLocal = "13 Des 2026")
        assertEquals("13 Des 2026 · Ditahan", walletTransactionSubtitle(heldWithDate))
    }

    @Test
    fun availableCreditKeepsNormalSignAndSubtitle() {
        val available = transaction(occurredAtLocal = "13 Des 2026")
        assertEquals("+", walletTransactionAmountPrefix(available))
        assertEquals("13 Des 2026", walletTransactionSubtitle(available))
        assertEquals("-", walletTransactionAmountPrefix(transaction(direction = "debit")))
    }

    @Test
    fun displayedAmountIsTheLedgerAmountOnlyGainingASign() {
        // 28800 is the held fixture payout the backend asserts equals the journal courier_payable credit.
        assertEquals("+Rp28.800", walletTransactionAmount(transaction(amountIdr = 28800)))
        assertEquals("Rp1.500", walletTransactionAmount(transaction(settlementStatus = "held", withdrawable = false, amountIdr = 1500)))
    }
}
