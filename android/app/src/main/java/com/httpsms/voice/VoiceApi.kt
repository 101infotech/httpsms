package com.httpsms.voice

import android.content.Context
import com.httpsms.BuildConfig
import com.httpsms.Settings
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import timber.log.Timber
import java.net.URI
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

/** A voice-message call the server asked this phone to place. */
data class VoiceJob(
    val id: String,
    val to: String,
    val sim: String,
    val audioPath: String,
    val audioBytes: Int,
    val audioSha256: String,
    val durationMs: Long,
    val ringSeconds: Int,
    val repeat: Boolean,
)

/** Saubhagya AI's voice endpoints (/sms/v1/calls/…, /sms/v1/voice/status), with the same device key as SMS. */
class VoiceApi(private val apiKey: String, private val baseURL: URI, private val context: Context? = null) {
    private val client = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .retryOnConnectionFailure(true)
        .build()
    private val json = "application/json; charset=utf-8".toMediaType()

    companion object {
        fun create(context: Context) = VoiceApi(Settings.getApiKeyOrDefault(context), Settings.getServerUrlOrDefault(context), context.applicationContext)

        fun sha256(bytes: ByteArray): String =
            MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
    }

    private fun url(path: String) = baseURL.resolve(baseURL.path + path).toURL()

    private fun request(path: String) = Request.Builder()
        .url(url(path))
        .header("x-api-key", apiKey)
        .header("X-Client-Version", BuildConfig.VERSION_NAME)

    fun outstanding(callId: String): VoiceJob? = runCatching {
        client.newCall(request("/v1/calls/outstanding?call_id=$callId").build()).execute().use { res ->
            if (!res.isSuccessful) {
                Timber.w("voice job $callId not available: HTTP ${res.code}")
                return null
            }
            val d = JSONObject(res.body.string()).getJSONObject("data")
            VoiceJob(
                id = d.getString("id"),
                to = d.getString("to"),
                sim = d.optString("sim", "SIM1"),
                audioPath = d.getString("audio_path"),
                audioBytes = d.optInt("audio_bytes"),
                audioSha256 = d.optString("audio_sha256"),
                durationMs = d.optLong("duration_ms"),
                ringSeconds = d.optInt("ring_seconds", 30),
                repeat = d.optBoolean("repeat", false),
            )
        }
    }.onFailure { Timber.e(it, "cannot fetch voice job $callId") }.getOrNull()

    /** The recording's PCM, checked against the hash the server gave. */
    fun audio(job: VoiceJob): ByteArray? = runCatching {
        client.newCall(request(job.audioPath).build()).execute().use { res ->
            if (!res.isSuccessful) return null
            val bytes = res.body.bytes()
            if (job.audioSha256.isNotEmpty() && sha256(bytes) != job.audioSha256) {
                Timber.e("voice audio for ${job.id} failed its checksum")
                return null
            }
            bytes
        }
    }.onFailure { Timber.e(it, "cannot download voice audio for ${job.id}") }.getOrNull()

    fun event(
        callId: String,
        event: String,
        playedMs: Long? = null,
        ringMs: Long? = null,
        disconnectCause: Int? = null,
        reason: String? = null,
    ): Boolean {
        // Local copy for the Calls tab, kept even when the server can't be reached.
        context?.let { runCatching { VoiceHistory.event(it, callId, event, playedMs, reason) } }
        return postEvent(callId, event, playedMs, ringMs, disconnectCause, reason)
    }

    private fun postEvent(callId: String, event: String, playedMs: Long?, ringMs: Long?, disconnectCause: Int?, reason: String?): Boolean = post("/v1/calls/$callId/events", JSONObject().apply {
        put("event", event)
        playedMs?.let { put("played_ms", it) }
        ringMs?.let { put("ring_ms", it) }
        disconnectCause?.let { put("disconnect_cause", it) }
        reason?.let { put("reason", it.take(300)) }
    })

    fun status(dialer: Boolean, audio: Boolean, reason: String?): Boolean =
        post("/v1/voice/status", JSONObject().put("dialer", dialer).put("audio", audio).apply { reason?.let { put("reason", it.take(300)) } })

    private fun post(path: String, body: JSONObject): Boolean = runCatching {
        client.newCall(request(path).post(body.toString().toRequestBody(json)).build()).execute().use { res ->
            if (!res.isSuccessful) Timber.w("POST $path failed: HTTP ${res.code} ${res.body.string()}")
            res.isSuccessful
        }
    }.onFailure { Timber.e(it, "POST $path failed") }.getOrDefault(false)
}
