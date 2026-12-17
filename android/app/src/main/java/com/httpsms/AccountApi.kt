package com.httpsms

import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject
import java.net.URI

/**
 * Sign in to Saubhagya AI from the phone app, so the owner can pick which business each SIM works for.
 * Talks to the normal API (the phone API's server URL without its "/sms" path). The session is used only to
 * create the device keys and is signed out right after; the password is never stored.
 */
class AccountApi(smsServerUrl: String) {
    data class Business(val id: String, val name: String, val role: String)

    private val base = smsServerUrl.trimEnd('/').removeSuffix("/sms")
    private val client = OkHttpClient.Builder().build()
    private val json = "application/json; charset=utf-8".toMediaType()

    private fun call(method: String, path: String, token: String? = null, tenantId: String? = null, body: JSONObject? = null): Pair<Int, String> {
        val b = Request.Builder().url(URI("$base$path").toURL()).header("X-Client-Version", BuildConfig.VERSION_NAME)
        if (token != null) b.header("Authorization", "Bearer $token")
        if (tenantId != null) b.header("X-Tenant-Id", tenantId)
        when (method) {
            "POST" -> b.post((body ?: JSONObject()).toString().toRequestBody(json))
            else -> b.get()
        }
        client.newCall(b.build()).execute().use { r -> return Pair(r.code, r.body?.string() ?: "") }
    }

    private fun message(text: String, fallback: String) = try { JSONObject(text).optString("message").ifBlank { fallback } } catch (e: Exception) { fallback }

    /** Returns the session token, or throws with a message to show. */
    fun signIn(email: String, password: String): String {
        val (code, text) = call("POST", "/v1/auth/login", body = JSONObject().put("email", email.trim()).put("password", password))
        if (code != 200) throw IllegalStateException(if (code == 401) "Wrong email or password" else message(text, "Could not sign in ($code)"))
        return JSONObject(text).getString("token")
    }

    /** Businesses this person can connect phones for (owners and admins). */
    fun businesses(token: String): List<Business> {
        val (code, text) = call("GET", "/v1/businesses", token)
        if (code != 200) throw IllegalStateException(message(text, "Could not load your businesses ($code)"))
        val arr = JSONArray(text)
        return (0 until arr.length()).map { arr.getJSONObject(it) }
            .map { Business(it.getString("id"), it.getString("name"), it.optString("role")) }
            .filter { it.role == "owner" || it.role == "admin" }
    }

    /** A device key for this business: sim is "both", "SIM1" or "SIM2". Reuses the business's line for this number. */
    fun deviceKey(token: String, tenantId: String, phoneName: String, sim: String, phoneNumber: String?): String {
        val body = JSONObject().put("name", phoneName).put("sim", sim)
        if (!phoneNumber.isNullOrBlank()) body.put("phoneNumber", phoneNumber)
        val (code, text) = call("POST", "/v1/channels/sms-device", token, tenantId, body)
        if (code != 201) throw IllegalStateException(message(text, "Could not connect this SIM ($code)"))
        return JSONObject(text).getString("deviceKey")
    }

    fun signOut(token: String) {
        try { call("POST", "/v1/auth/logout", token) } catch (e: Exception) { /* the session expires anyway */ }
    }
}
