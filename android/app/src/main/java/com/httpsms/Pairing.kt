package com.httpsms

import java.net.URI
import java.net.URLDecoder

/**
 * What a pairing QR (or link) from the web dashboard carries.
 * Saubhagya AI shows `saubhagyasms://pair?server=<https://…/sms>&key=<pk_…>`; older dashboards show only the key.
 */
/** [sim]: "SIM2" when the code is for SIM 2 only (a second company on a shared phone). */
data class Pairing(val apiKey: String?, val serverUrl: String?, val sim: String? = null)

object PairingParser {
    fun parse(contents: String?): Pairing? {
        val text = contents?.trim().orEmpty()
        if (text.isEmpty()) return null
        if (!text.contains("://")) return if (text.length >= 10 && !text.contains(' ')) Pairing(text, null) else null
        return try {
            val uri = URI(text)
            val isPair = (uri.scheme == "saubhagyasms" && uri.host == "pair") || uri.path?.trimEnd('/')?.endsWith("/pair") == true
            if (!isPair) return null
            val query = (uri.rawQuery ?: "").split('&').filter { it.contains('=') }.associate {
                val (k, v) = it.split('=', limit = 2)
                URLDecoder.decode(k, "UTF-8") to URLDecoder.decode(v, "UTF-8")
            }
            val key = query["key"]?.trim()?.takeIf { it.isNotEmpty() }
            val server = query["server"]?.trim()?.trimEnd('/')?.takeIf { it.startsWith("http://") || it.startsWith("https://") }
            val sim = query["sim"]?.trim()?.uppercase()?.takeIf { it == "SIM1" || it == "SIM2" }
            if (key == null && server == null) null else Pairing(key, server, sim)
        } catch (e: Exception) {
            null
        }
    }
}
