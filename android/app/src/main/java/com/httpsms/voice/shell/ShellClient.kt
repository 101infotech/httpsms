package com.httpsms.voice.shell

import android.content.Context
import android.util.Base64
import org.json.JSONObject
import java.net.InetSocketAddress
import java.net.Socket
import java.security.SecureRandom

/** App-side client for the call-audio helper's local control channel. Call off the main thread. */
class ShellClient(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences("voice_shell", Context.MODE_PRIVATE)

    /** Changes on every APK install/update, so a helper running stale code gets replaced. */
    val version: Long = context.packageManager.getPackageInfo(context.packageName, 0).lastUpdateTime

    val port: Int = DEFAULT_PORT

    /** Shared secret passed on the launch command line; app-private, not visible to other apps. */
    val token: String
        get() = prefs.getString(KEY_TOKEN, null) ?: newToken().also {
            prefs.edit().putString(KEY_TOKEN, it).apply()
        }

    /** Helper reply, or null when no compatible helper is running. */
    fun ping(): JSONObject? = request(JSONObject().put("op", "ping"))
        ?.takeIf { it.optBoolean("ok") && it.optLong("version") == version }

    fun isRunning(): Boolean = ping() != null

    fun play(callId: String, pcm: ByteArray, repeat: Boolean): Boolean =
        request(
            JSONObject()
                .put("op", "play")
                .put("callId", callId)
                .put("pcm", Base64.encodeToString(pcm, Base64.NO_WRAP))
                .put("repeat", repeat),
        )?.optBoolean("ok") == true

    /** (played ms, finished) for the call being played, or null. */
    fun status(callId: String): Pair<Long, Boolean>? =
        request(JSONObject().put("op", "status").put("callId", callId))
            ?.takeIf { it.optBoolean("ok") }
            ?.let { it.optLong("playedMs") to it.optBoolean("finished") }

    fun stop(callId: String): JSONObject? = request(JSONObject().put("op", "stop").put("callId", callId))

    fun exit(): JSONObject? = request(JSONObject().put("op", "exit"))

    private fun request(body: JSONObject): JSONObject? = runCatching {
        Socket().use { socket ->
            socket.connect(InetSocketAddress("127.0.0.1", port), 1_000)
            socket.soTimeout = 15_000
            val writer = socket.getOutputStream().bufferedWriter()
            writer.write(body.put("token", token).toString())
            writer.newLine()
            writer.flush()
            socket.getInputStream().bufferedReader().readLine()?.let(::JSONObject)
        }
    }.getOrNull()

    private fun newToken(): String = ByteArray(24).also(SecureRandom()::nextBytes)
        .let { Base64.encodeToString(it, Base64.URL_SAFE or Base64.NO_WRAP or Base64.NO_PADDING) }

    private companion object {
        const val DEFAULT_PORT = 47_821
        const val KEY_TOKEN = "token"
    }
}
