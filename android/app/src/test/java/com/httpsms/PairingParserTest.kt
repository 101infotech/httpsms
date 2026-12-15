package com.httpsms

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PairingParserTest {
    @Test
    fun saubhagyaPairingLink() {
        val p = PairingParser.parse("saubhagyasms://pair?server=https%3A%2F%2Fapi.saubhagya.ai%2Fsms&key=pk_abc123XYZ")
        assertEquals(Pairing("pk_abc123XYZ", "https://api.saubhagya.ai/sms"), p)
    }

    @Test
    fun plainKeyFromOlderDashboards() {
        assertEquals(Pairing("pk_abc123XYZ", null), PairingParser.parse("  pk_abc123XYZ  "))
    }

    @Test
    fun httpsPairPathAlsoWorks() {
        assertEquals(Pairing("pk_k", "http://10.0.2.2:4000/sms"), PairingParser.parse("https://app.saubhagya.ai/pair?key=pk_k&server=http://10.0.2.2:4000/sms/"))
    }

    @Test
    fun rejectsOtherCodes() {
        assertNull(PairingParser.parse("https://example.com/menu"))
        assertNull(PairingParser.parse("hello world, not a key"))
        assertNull(PairingParser.parse("saubhagyasms://pair?server=ftp://x"))
        assertNull(PairingParser.parse(""))
        assertNull(PairingParser.parse(null))
    }
}
