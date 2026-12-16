package com.httpsms.voice

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.httpsms.voice.shell.ShellLauncher
import timber.log.Timber

/** Restarts the call-audio helper after a reboot or app update (needs Wi-Fi; pairing is remembered). */
class VoiceBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED && intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        if (!VoiceStatus.supported() || !ShellLauncher.isPaired(context)) return
        val pending = goAsync()
        Thread {
            try {
                Timber.i("${intent.action}: call audio ${ShellLauncher.ensureRunning(context)}")
                VoiceStatus.report(context)
            } finally {
                pending.finish()
            }
        }.start()
    }
}
