package com.httpsms.voice.telecom

import android.content.Intent
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.telecom.Call
import android.telecom.InCallService
import com.httpsms.voice.VoiceApi
import com.httpsms.voice.shell.ShellClient
import org.lsposed.hiddenapibypass.HiddenApiBypass
import timber.log.Timber
import java.util.concurrent.Executors

/**
 * SMS by Saubhagya as the default phone app.
 *  - Voice-message calls: hang up if nobody answers in time; when the customer answers, move the call
 *    into background audio processing (the phone's own speaker and mic go quiet) and have the
 *    call-audio helper play the recording into the call; hang up when it has played; report the end.
 *  - Any other call (the owner's own): shown in [InCallActivity] as a normal phone call.
 *
 * The background-audio approach is OpenLine's (MIT).
 */
class VoiceInCallService : InCallService() {
    private val main = Handler(Looper.getMainLooper())
    private val io = Executors.newSingleThreadExecutor { Thread(it, "voice-call-io") }
    private val callbacks = mutableMapOf<Call, Call.Callback>()

    override fun onCallAdded(call: Call) {
        super.onCallAdded(call)
        val number = call.details.handle?.schemeSpecificPart.orEmpty()
        val outgoing = Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q && call.details.callDirection == Call.Details.DIRECTION_OUTGOING
        val voice = VoiceCallRegistry.claim(call, number, outgoing)
        val callback = object : Call.Callback() {
            override fun onStateChanged(call: Call, state: Int) {
                if (voice != null) onVoiceState(call, voice) else {
                    VoiceCallRegistry.notifyListeners()
                    refreshNotification()
                }
            }
        }
        callbacks[call] = callback
        call.registerCallback(callback)
        if (voice == null) {
            VoiceCallRegistry.addHuman(call)
            // The notification's full-screen intent shows a ringing call over the lock screen; opening the
            // screen directly covers the cases where Android lets us (app in front, outgoing calls).
            refreshNotification()
            runCatching { startActivity(Intent(this, InCallActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)) }
            return
        }
        Timber.i("voice call ${voice.job.id} to ${voice.job.to} added")
        // No answer in time: hang up (reported as no answer).
        main.postDelayed({ if (voice.answeredAt == null && VoiceCallRegistry.voice(call) != null) call.disconnect() }, voice.job.ringSeconds * 1000L)
        onVoiceState(call, voice)
    }

    private fun stateOf(call: Call): Int = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) call.details.state else @Suppress("DEPRECATION") call.state

    private fun onVoiceState(call: Call, voice: VoiceCallRegistry.Active) {
        when (stateOf(call)) {
            Call.STATE_ACTIVE -> {
                if (voice.answeredAt == null) {
                    voice.answeredAt = System.currentTimeMillis()
                    io.execute { VoiceApi.create(this).event(voice.job.id, "answered") }
                }
                val routed = runCatching { enterBackgroundAudioProcessing(call) }
                    .onFailure { Timber.w(it, "background audio processing refused for ${voice.job.id}") }
                    .isSuccess
                if (!routed) startPlayback(call, voice)
            }
            Call.STATE_AUDIO_PROCESSING -> startPlayback(call, voice)
        }
    }

    private fun startPlayback(call: Call, voice: VoiceCallRegistry.Active) {
        if (voice.playing) return
        voice.playing = true
        io.execute {
            val shell = ShellClient(this)
            // A short pause so the first words aren't lost while the line settles.
            Thread.sleep(600)
            if (!shell.play(voice.job.id, voice.pcm, voice.job.repeat)) {
                Timber.e("call-audio helper refused to play ${voice.job.id}")
                main.post { call.disconnect() }
                return@execute
            }
            // Watch playback; hang up shortly after it finishes.
            while (VoiceCallRegistry.voice(call) != null) {
                val s = shell.status(voice.job.id)
                if (s != null) voice.playedMs = s.first
                if (s == null || s.second) break
                Thread.sleep(300)
            }
            Thread.sleep(700)
            main.post { if (VoiceCallRegistry.voice(call) != null) call.disconnect() }
        }
    }

    override fun onCallRemoved(call: Call) {
        callbacks.remove(call)?.let(call::unregisterCallback)
        val voice = VoiceCallRegistry.remove(call)
        if (voice == null) refreshNotification()
        if (voice != null && !voice.reported) {
            voice.reported = true
            val cause = call.details.disconnectCause?.code
            val now = System.currentTimeMillis()
            val ringMs = (voice.answeredAt ?: now) - voice.addedAt
            io.execute {
                val shell = ShellClient(this)
                shell.status(voice.job.id)?.let { voice.playedMs = maxOf(voice.playedMs, it.first) }
                shell.stop(voice.job.id)
                VoiceApi.create(this).event(
                    callId = voice.job.id,
                    event = "ended",
                    playedMs = if (voice.answeredAt != null) voice.playedMs else 0,
                    ringMs = ringMs,
                    disconnectCause = cause,
                )
            }
        }
        super.onCallRemoved(call)
    }

    private fun refreshNotification() {
        val app = applicationContext
        if (!io.isShutdown) io.execute { CallNotifications.update(app) }
    }

    override fun onDestroy() {
        CallNotifications.update(applicationContext)
        io.shutdown()
        super.onDestroy()
    }

    /** `Call.enterBackgroundAudioProcessing()` is @SystemApi; Telecom only requires the default dialer. */
    private fun enterBackgroundAudioProcessing(call: Call) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) HiddenApiBypass.addHiddenApiExemptions("Landroid/telecom/Call;")
        Call::class.java.getMethod("enterBackgroundAudioProcessing").invoke(call)
    }

    companion object {
        @Volatile
        var instance: VoiceInCallService? = null
            private set
    }

    override fun onCreate() {
        super.onCreate()
        instance = this
    }

    override fun onUnbind(intent: Intent?): Boolean {
        instance = null
        return super.onUnbind(intent)
    }
}
