package com.httpsms.voice

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import androidx.core.app.NotificationCompat
import androidx.work.BackoffPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkInfo
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import com.httpsms.voice.shell.ShellLauncher
import timber.log.Timber
import java.util.concurrent.TimeUnit

/**
 * Brings the call-audio helper back after a reboot (or whenever it is found not running).
 *
 * A reboot ends the helper, turns Wireless debugging off and clears adbd's TCP mode, so starting it
 * again needs Wi-Fi. At BOOT_COMPLETED Wi-Fi is usually not connected yet, so a single attempt there
 * fails. Instead we ask Android to wake us each time a Wi-Fi network connects (a PendingIntent
 * network callback, which survives our process being killed) and try again then, until it runs.
 */
object VoiceAudioRestart {
    private const val WORK_NAME = "voice-audio-restart"
    private const val CHANNEL_ID = "voice_audio"
    private const val NOTIFICATION_ID = 7002
    private const val MAX_ATTEMPTS = 5

    /** Try now (if the network allows), and again whenever Wi-Fi connects, until the helper runs. */
    fun schedule(context: Context) {
        val app = context.applicationContext
        if (!VoiceStatus.supported() || !ShellLauncher.isPaired(app)) return
        watchWifi(app)
        enqueue(app)
    }

    /** Try now. Replaces an attempt still waiting out its backoff; never one that is running. */
    internal fun enqueue(context: Context) = Thread {
        runCatching {
            val wm = WorkManager.getInstance(context)
            val running = wm.getWorkInfosForUniqueWork(WORK_NAME).get().any { it.state == WorkInfo.State.RUNNING }
            val work = OneTimeWorkRequestBuilder<VoiceAudioRestartWorker>()
                .setBackoffCriteria(BackoffPolicy.LINEAR, 30, TimeUnit.SECONDS)
                .addTag(WORK_NAME)
                .build()
            // KEEP while running: a launch must not be cancelled half way (it restarts adbd).
            wm.enqueueUniqueWork(WORK_NAME, if (running) ExistingWorkPolicy.KEEP else ExistingWorkPolicy.REPLACE, work)
        }.onFailure { Timber.w(it, "could not schedule call audio restart") }
    }.start()

    private fun wifiIntent(context: Context, flags: Int): PendingIntent? = PendingIntent.getBroadcast(
        context, 0, Intent(context, VoiceWifiReceiver::class.java), flags or PendingIntent.FLAG_MUTABLE,
    )

    private fun watchWifi(context: Context) {
        val request = NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .build()
        runCatching {
            val pending = wifiIntent(context, PendingIntent.FLAG_UPDATE_CURRENT) ?: return
            val cm = context.getSystemService(ConnectivityManager::class.java)
            runCatching { cm.unregisterNetworkCallback(pending) } // registering twice would double the wake-ups
            cm.registerNetworkCallback(request, pending)
        }.onFailure { Timber.w(it, "could not watch for Wi-Fi") }
    }

    private fun stopWatchingWifi(context: Context) {
        val pending = wifiIntent(context, PendingIntent.FLAG_NO_CREATE) ?: return
        runCatching { context.getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(pending) }
        pending.cancel()
    }

    /** One attempt; returns whether WorkManager should retry soon. */
    internal fun attempt(context: Context, attempt: Int): Boolean {
        val result = ShellLauncher.ensureRunning(context)
        Timber.i("call audio restart (attempt ${attempt + 1}): $result")
        val retry = when (result) {
            ShellLauncher.Result.Running -> {
                stopWatchingWifi(context)
                clearNotice(context)
                false
            }
            ShellLauncher.Result.PairingRequired -> {
                stopWatchingWifi(context)
                notice(context, "Call audio needs setting up again", "Open SMS by Saubhagya › Calls › Voice messages and pair Wireless debugging again.")
                false
            }
            // The Wi-Fi watch wakes us when Wi-Fi connects; nothing to retry until then.
            ShellLauncher.Result.NeedsWifi -> {
                notice(context, "Call audio is off after the restart", "Connect this phone to Wi-Fi to turn voice-message calls back on.")
                false
            }
            // Wi-Fi just came up and Wireless debugging may not be listening yet: retry a few times.
            is ShellLauncher.Result.Failed -> {
                val again = attempt + 1 < MAX_ATTEMPTS
                when {
                    // Android switched Wireless debugging off at the reboot and we may not turn it back on
                    // (Xiaomi refuses the grant unless "USB debugging (Security settings)" is on).
                    !canEnableWirelessDebugging(context) && !wirelessDebuggingOn(context) -> {
                        notice(
                            context, "Call audio is off after the restart",
                            "Turn on Settings › Developer options › Wireless debugging, then open SMS by Saubhagya. " +
                                "On Xiaomi, also turn on \"USB debugging (Security settings)\" once so the app can do this itself after a restart.",
                        )
                        return false.also { VoiceStatus.report(context) }
                    }
                    !again -> notice(context, "Call audio could not start", "${result.reason}. It will try again when Wi-Fi reconnects, or open Calls › Voice messages.")
                }
                again
            }
        }
        VoiceStatus.report(context)
        return retry
    }

    private fun canEnableWirelessDebugging(context: Context): Boolean =
        context.checkSelfPermission(android.Manifest.permission.WRITE_SECURE_SETTINGS) == android.content.pm.PackageManager.PERMISSION_GRANTED

    private fun wirelessDebuggingOn(context: Context): Boolean =
        android.provider.Settings.Global.getInt(context.contentResolver, "adb_wifi_enabled", 0) == 1

    private fun notice(context: Context, title: String, text: String) = runCatching {
        val nm = context.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL_ID, "Call audio", NotificationManager.IMPORTANCE_DEFAULT))
        val open = PendingIntent.getActivity(
            context, 0,
            Intent(context, VoiceActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        nm.notify(
            NOTIFICATION_ID,
            NotificationCompat.Builder(context, CHANNEL_ID)
                .setSmallIcon(android.R.drawable.stat_sys_phone_call)
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(NotificationCompat.BigTextStyle().bigText(text))
                .setContentIntent(open)
                .setOnlyAlertOnce(true)
                .setAutoCancel(true)
                .build(),
        )
    }.onFailure { Timber.w(it, "call audio notice failed") }

    private fun clearNotice(context: Context) {
        context.getSystemService(NotificationManager::class.java).cancel(NOTIFICATION_ID)
    }
}

class VoiceAudioRestartWorker(appContext: Context, params: WorkerParameters) : Worker(appContext, params) {
    override fun doWork(): Result =
        if (VoiceAudioRestart.attempt(applicationContext, runAttemptCount)) Result.retry() else Result.success()
}

/** Woken by Android when a Wi-Fi network connects (registered by [VoiceAudioRestart.schedule]). */
class VoiceWifiReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (!ShellLauncher.isPaired(context)) return
        VoiceAudioRestart.enqueue(context)
    }
}
