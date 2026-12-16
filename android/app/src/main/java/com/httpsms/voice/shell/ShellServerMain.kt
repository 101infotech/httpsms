package com.httpsms.voice.shell

import android.os.Process
import android.util.Base64
import android.util.Log
import org.json.JSONObject
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import kotlin.system.exitProcess

/**
 * Entry point of the shell-UID call-audio helper, launched by [ShellLauncher] through wireless ADB:
 *   app_process /system/bin --nice-name=saubhagya_voice ...ShellServerMain <port> <token> <version>
 *
 * Control protocol: one JSON object per line on 127.0.0.1:<port>, each carrying the token.
 *   {"op":"ping"} -> {"ok":true,"uid":2000,"version":N,"callId":...}
 *   {"op":"play","callId","pcm":base64,"repeat"} / {"op":"status","callId"} -> {"playedMs","finished"}
 *   {"op":"stop","callId"} / {"op":"exit"}
 *
 * Based on OpenLine's ShellServerMain (MIT).
 */
object ShellServerMain {
    private const val TAG = "SaubhagyaVoiceShell"

    @JvmStatic
    fun main(args: Array<String>) {
        val port = args.getOrNull(0)?.toIntOrNull() ?: exitWith("missing port")
        val token = args.getOrNull(1) ?: exitWith("missing token")
        val version = args.getOrNull(2)?.toLongOrNull() ?: 0L

        val context = runCatching { ShellRuntime.install() }
            .onFailure { Log.e(TAG, "shell context unavailable", it) }
            .getOrNull()
        val player = VoicePlayer(context)
        val server = try {
            ServerSocket(port, 8, InetAddress.getByName("127.0.0.1"))
        } catch (e: Exception) {
            exitWith("cannot bind 127.0.0.1:$port: $e")
        }
        Log.i(TAG, "listening on 127.0.0.1:$port uid=${Process.myUid()} version=$version")

        while (true) {
            val socket = server.accept()
            Thread({ serve(socket, token, version, player) }, "voice-shell-control").start()
        }
    }

    private fun serve(socket: Socket, token: String, version: Long, player: VoicePlayer) {
        socket.use {
            socket.soTimeout = 15_000
            val reader = socket.getInputStream().bufferedReader()
            val writer = socket.getOutputStream().bufferedWriter()
            val reply = runCatching {
                val request = JSONObject(reader.readLine() ?: return)
                if (request.optString("token") != token) return
                handle(request, version, player)
            }.getOrElse { JSONObject().put("ok", false).put("error", it.message ?: it.toString()) }
            writer.write(reply.toString())
            writer.newLine()
            writer.flush()
        }
    }

    private fun handle(request: JSONObject, version: Long, player: VoicePlayer): JSONObject {
        val ok = JSONObject().put("ok", true)
        when (request.getString("op")) {
            "ping" -> ok.put("uid", Process.myUid()).put("version", version).put("callId", player.activeCallId())
            "play" -> player.play(
                callId = request.getString("callId"),
                pcm = Base64.decode(request.getString("pcm"), Base64.NO_WRAP),
                repeat = request.optBoolean("repeat", false),
            )
            "status" -> {
                val s = player.status(request.getString("callId")) ?: return JSONObject().put("ok", false).put("error", "no such call")
                ok.put("playedMs", s.first).put("finished", s.second)
            }
            "stop" -> player.stop(request.optString("callId").takeIf { it.isNotEmpty() })
            "exit" -> Thread {
                player.stop(null)
                Thread.sleep(200)
                exitProcess(0)
            }.start()
            else -> return JSONObject().put("ok", false).put("error", "unknown op")
        }
        return ok
    }

    private fun exitWith(message: String): Nothing {
        Log.e(TAG, message)
        System.err.println(message)
        exitProcess(1)
    }
}
