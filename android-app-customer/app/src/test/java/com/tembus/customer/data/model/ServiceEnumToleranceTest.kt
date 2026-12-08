package com.tembus.customer.data.model

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * RH-022 acceptance criteria: respons server berisi nilai enum baru tidak
 * boleh membuat aplikasi crash. Server bisa menambah kategori/subtype kapan
 * pun; klien versi lama harus tetap parse (nilai cadangan UNKNOWN) dan
 * memakai konfigurasi Json yang sama dengan NetworkModule.
 */
class ServiceEnumToleranceTest {

    // Konfigurasi identik dengan di.NetworkModule.provideJson.
    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = false
        encodeDefaults = true
        coerceInputValues = true
    }

    @Serializable
    data class Wrapper(
        val category: ServiceCategory = ServiceCategory.UNKNOWN,
        val subType: ServiceSubType = ServiceSubType.UNKNOWN,
    )

    @Test
    fun unknownCategoryValueDoesNotCrashAndFallsBackToUnknown() {
        val parsed = json.decodeFromString<Wrapper>(
            """{"category":"ride_hailing_new_class","subType":"future_subtype"}""",
        )
        assertEquals(ServiceCategory.UNKNOWN, parsed.category)
        assertEquals(ServiceSubType.UNKNOWN, parsed.subType)
    }

    @Test
    fun knownValuesStillParseExactly() {
        val parsed = json.decodeFromString<Wrapper>(
            """{"category":"on_demand","subType":"towing_motor"}""",
        )
        assertEquals(ServiceCategory.ON_DEMAND, parsed.category)
        assertEquals(ServiceSubType.TOWING_MOTOR, parsed.subType)
    }

    @Test
    fun missingFieldsFallBackToUnknownDefault() {
        val parsed = json.decodeFromString<Wrapper>("{}")
        assertEquals(ServiceCategory.UNKNOWN, parsed.category)
        assertEquals(ServiceSubType.UNKNOWN, parsed.subType)
    }

    @Test
    fun malformedJsonIsStillRejectedByTheStrictConfig() {
        // isLenient=false tetap wajib: toleran terhadap nilai enum baru bukan
        // berarti toleran terhadap JSON rusak.
        val result = runCatching {
            json.decodeFromString<Wrapper>("{category: on_demand}")
        }
        assertEquals(true, result.isFailure)
    }
}
