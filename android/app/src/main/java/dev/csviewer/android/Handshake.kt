package dev.csviewer.android

import org.json.JSONException
import org.json.JSONObject

data class Handshake(val port: Int, val version: String) {
    companion object {
        fun parse(line: String): Handshake {
            val json = try {
                JSONObject(line.trim())
            } catch (error: JSONException) {
                throw IllegalArgumentException("invalid backend handshake: $line", error)
            }
            val port = json.optInt("port", 0)
            require(port in 1..65535) { "invalid backend port in handshake: $line" }
            return Handshake(port, json.optString("version", "dev"))
        }
    }
}
