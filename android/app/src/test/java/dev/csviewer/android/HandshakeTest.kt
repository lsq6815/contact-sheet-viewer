package dev.csviewer.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class HandshakeTest {
    @Test
    fun parsesAHandshake() {
        val handshake = Handshake.parse("""{"port":54321,"token":"secret","version":"1.2.3"}""")

        assertEquals(54321, handshake.port)
        assertEquals("1.2.3", handshake.version)
    }

    @Test
    fun ignoresSurroundingWhitespace() {
        val handshake = Handshake.parse("  {\"port\":8787,\"version\":\"dev\"}\r\n")

        assertEquals(8787, handshake.port)
        assertEquals("dev", handshake.version)
    }

    @Test
    fun rejectsMissingOrInvalidPorts() {
        assertThrows(IllegalArgumentException::class.java) {
            Handshake.parse("""{"version":"dev"}""")
        }
        assertThrows(IllegalArgumentException::class.java) {
            Handshake.parse("""{"port":0,"version":"dev"}""")
        }
        assertThrows(IllegalArgumentException::class.java) {
            Handshake.parse("not-json")
        }
    }
}
