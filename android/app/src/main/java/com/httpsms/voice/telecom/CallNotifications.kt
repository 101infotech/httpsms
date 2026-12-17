package com.httpsms.voice.telecom

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.telecom.Call
import android.telecom.VideoProfile
import androidx.core.app.NotificationCompat
import androidx.core.app.Person
import timber.log.Timber

/**
 * As the default phone app we must show calls ourselves: a full-screen incoming-call notification (it opens
 * [InCallActivity] over the lock screen, with Answer / Decline), and an "On call" notification to get back
 * to a call (with Hang up). Telecom plays the ringtone and vibrates; the channel stays silent.
 */
object CallNotifications {
    private const val CHANNEL_INCOMING = "calls_incoming"
    private const val CHANNEL_ONGOING = "calls_ongoing"
    private const val ID = 4711

    const val ACTION_ANSWER = "com.httpsms.call.ANSWER"
    const val ACTION_DECLINE = "com.httpsms.call.DECLINE"
    const val ACTION_HANG_UP = "com.httpsms.call.HANG_UP"

    private fun channels(c: Context) {
        val nm = c.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CHANNEL_INCOMING, "Incoming calls", NotificationManager.IMPORTANCE_HIGH).apply {
            setSound(null, null)
            enableVibration(false)
            lockscreenVisibility = android.app.Notification.VISIBILITY_PUBLIC
        })
        nm.createNotificationChannel(NotificationChannel(CHANNEL_ONGOING, "Ongoing calls", NotificationManager.IMPORTANCE_LOW).apply {
            setSound(null, null)
        })
    }

    private fun action(c: Context, action: String, code: Int) = PendingIntent.getBroadcast(
        c, code, Intent(c, CallActionReceiver::class.java).setAction(action),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )

    private fun screen(c: Context) = PendingIntent.getActivity(
        c, 0, Intent(c, InCallActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP),
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
    )

    /** Show what the owner's calls need now (blocking: looks up the contact name). */
    fun update(c: Context) {
        val nm = c.getSystemService(NotificationManager::class.java)
        val calls = VoiceCallRegistry.humanCalls().filter { stateOf(it) != Call.STATE_DISCONNECTED }
        val call = primaryCall(calls)
        if (call == null) {
            nm.cancel(ID)
            return
        }
        runCatching {
            channels(c)
            val number = numberOf(call)
            val who = PhoneCalls.nameFor(c, number) ?: com.httpsms.logs.displayNumber(number).ifEmpty { "Unknown number" }
            val sim = simLineOf(c, call)
            val ringing = stateOf(call) == Call.STATE_RINGING
            val n = if (ringing) {
                NotificationCompat.Builder(c, CHANNEL_INCOMING)
                    .setSmallIcon(android.R.drawable.stat_sys_phone_call)
                    .setStyle(NotificationCompat.CallStyle.forIncomingCall(Person.Builder().setName(who).build(), action(c, ACTION_DECLINE, 2), action(c, ACTION_ANSWER, 1)))
                    .setContentText(listOfNotNull("Incoming call", sim).joinToString(" · "))
                    .setCategory(NotificationCompat.CATEGORY_CALL)
                    .setPriority(NotificationCompat.PRIORITY_MAX)
                    .setFullScreenIntent(screen(c), true)
                    .setContentIntent(screen(c))
                    .setOngoing(true)
                    .build()
            } else {
                NotificationCompat.Builder(c, CHANNEL_ONGOING)
                    .setSmallIcon(android.R.drawable.stat_sys_phone_call)
                    .setContentTitle(who)
                    .setContentText(listOfNotNull(if (stateOf(call) == Call.STATE_HOLDING) "On hold" else "On call", sim).joinToString(" · "))
                    .setCategory(NotificationCompat.CATEGORY_CALL)
                    .setUsesChronometer(call.details.connectTimeMillis > 0)
                    .setWhen(call.details.connectTimeMillis.takeIf { it > 0 } ?: System.currentTimeMillis())
                    .setContentIntent(screen(c))
                    .addAction(0, "Hang up", action(c, ACTION_HANG_UP, 3))
                    .setOngoing(true)
                    .setSilent(true)
                    .build()
            }
            nm.notify(ID, n)
        }.onFailure { Timber.e(it, "call notification failed") }
    }
}

/** Answer / Decline / Hang up from the call notification. */
class CallActionReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val calls = VoiceCallRegistry.humanCalls()
        val call = primaryCall(calls) ?: return
        when (intent.action) {
            CallNotifications.ACTION_ANSWER -> {
                calls.firstOrNull { it !== call && stateOf(it) == Call.STATE_ACTIVE }?.hold()
                call.answer(VideoProfile.STATE_AUDIO_ONLY)
                context.startActivity(Intent(context, InCallActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP))
            }
            CallNotifications.ACTION_DECLINE -> call.reject(false, null)
            CallNotifications.ACTION_HANG_UP -> call.disconnect()
        }
    }
}
