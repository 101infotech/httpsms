package com.httpsms.voice

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import timber.log.Timber

/**
 * Restarts the call-audio helper after a reboot or app update. Wi-Fi is often not connected yet at
 * boot, so [VoiceAudioRestart] keeps trying each time Wi-Fi connects until the helper runs.
 */
class VoiceBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED && intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        Timber.i("${intent.action}: scheduling call audio restart")
        VoiceAudioRestart.schedule(context)
    }
}
