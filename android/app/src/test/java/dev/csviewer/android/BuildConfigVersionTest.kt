package dev.csviewer.android

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Test

class BuildConfigVersionTest {
    private val versionParts = File("../../VERSION").readText().trim().split(".").map(String::toInt)

    @Test
    fun versionNameMatchesAuthoritativeVersionFile() {
        assertEquals(versionParts.joinToString("."), BuildConfig.VERSION_NAME)
    }

    @Test
    fun versionCodeDerivesFromVersionFile() {
        val expected = versionParts[0] * 10_000 + versionParts[1] * 100 + versionParts[2]

        assertEquals(expected, BuildConfig.VERSION_CODE)
    }
}
