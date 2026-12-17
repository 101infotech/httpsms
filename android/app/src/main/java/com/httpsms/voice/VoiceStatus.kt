package com.httpsms.voice

import android.app.role.RoleManager
import android.content.Context
import android.os.Build
import com.httpsms.Settings
import com.httpsms.voice.shell.ShellClient
import com.httpsms.voice.shell.ShellLauncher
import timber.log.Timber

/** Whether this phone can place voice-message calls, and telling the server. */
object VoiceStatus {
    data class State(val supported: Boolean, val dialer: Boolean, val paired: Boolean, val audio: Boolean, val reason: String?)

    /** Wireless debugging (needed for the call-audio helper) exists from Android 11. */
    fun supported(): Boolean = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R

    fun isDefaultDialer(context: Context): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return false
        val roles = context.getSystemService(RoleManager::class.java) ?: return false
        return roles.isRoleAvailable(RoleManager.ROLE_DIALER) && roles.isRoleHeld(RoleManager.ROLE_DIALER)
    }

    /** Blocking (local socket); call off the main thread. */
    fun read(context: Context): State {
        if (!supported()) return State(false, false, false, false, "Voice calls need Android 11 or newer")
        val dialer = isDefaultDialer(context)
        val paired = ShellLauncher.isPaired(context)
        val audio = paired && ShellClient(context).isRunning()
        val reason = when {
            !dialer -> "Make SMS by Saubhagya the default phone app"
            !paired -> "Set up call audio (one-time Wireless debugging pairing)"
            !audio -> "Call audio is paired but not running: connect to Wi-Fi and open Voice calls in the app"
            else -> null
        }
        return State(true, dialer, paired, audio, reason)
    }

    /** Read the state and send it to the server (background thread). */
    fun report(context: Context) {
        val app = context.applicationContext
        if (!Settings.isLoggedIn(app)) return
        Thread {
            runCatching {
                val s = read(app)
                VoiceApi.create(app).status(s.dialer, s.audio, s.reason)
            }.onFailure { Timber.w(it, "voice status report failed") }
        }.start()
    }
}
