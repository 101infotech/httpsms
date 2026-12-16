package com.httpsms.voice.shell

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioDeviceInfo
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioTrack
import android.os.Build
import android.util.Log

/**
 * Runs in the shell-UID helper process. Plays a recording (16 kHz mono 16-bit PCM) into the
 * TELEPHONY output, which is the call's uplink: the customer hears it, the phone's speaker stays
 * silent. Based on OpenLine's CallAudioEngine (MIT), playback only.
 */
class VoicePlayer(private val context: Context?) {
    private var session: Session? = null

    @Synchronized
    fun play(callId: String, pcm: ByteArray, repeat: Boolean) {
        if (session?.callId == callId) return
        session?.close()
        session = Session(callId, pcm, if (repeat) 2 else 1).also(Session::start)
    }

    @Synchronized
    fun stop(callId: String?) {
        val current = session ?: return
        if (callId != null && current.callId != callId) return
        current.close()
    }

    /** How much of the recording has played (ms), and whether playback finished. */
    @Synchronized
    fun status(callId: String): Pair<Long, Boolean>? {
        val s = session ?: return null
        if (s.callId != callId) return null
        return s.playedMs() to s.finished
    }

    @Synchronized
    fun activeCallId(): String? = session?.takeIf { !it.finished }?.callId

    private inner class Session(val callId: String, private val pcm: ByteArray, private val plays: Int) {
        private val track = buildTrack()

        @Volatile
        var finished = false
            private set

        @Volatile
        private var running = true
        private var writer: Thread? = null

        @Volatile
        private var lastHead = 0L

        fun start() {
            track.play()
            Log.i(TAG, "playing ${pcm.size} bytes x$plays for $callId on device type=${track.routedDevice?.type}")
            writer = Thread({
                runCatching {
                    repeat(plays) { round ->
                        if (!running) return@runCatching
                        if (round > 0) Thread.sleep(800)
                        var off = 0
                        while (off < pcm.size && running) {
                            val n = track.write(pcm, off, minOf(CHUNK, pcm.size - off))
                            if (n <= 0) break
                            off += n
                        }
                    }
                    // Wait until the buffered tail has actually played.
                    val totalFrames = pcm.size.toLong() / 2 * plays
                    val deadline = System.currentTimeMillis() + 3_000
                    while (running && track.playbackHeadPosition.toLong() < totalFrames && System.currentTimeMillis() < deadline) {
                        lastHead = track.playbackHeadPosition.toLong()
                        Thread.sleep(50)
                    }
                }.onFailure { Log.w(TAG, "playback ended for $callId", it) }
                lastHead = maxOf(lastHead, runCatching { track.playbackHeadPosition.toLong() }.getOrDefault(lastHead))
                finished = true
            }, "voice-playback").apply { start() }
        }

        /** Frames played → ms (16 frames per ms at 16 kHz), counting a repeat as extra time. */
        fun playedMs(): Long {
            val head = if (finished) lastHead else runCatching { track.playbackHeadPosition.toLong() }.getOrDefault(lastHead)
            return head / (SAMPLE_RATE / 1000)
        }

        fun close() {
            running = false
            writer?.interrupt()
            runCatching { lastHead = maxOf(lastHead, track.playbackHeadPosition.toLong()) }
            runCatching { track.pause(); track.flush(); track.stop() }
            writer?.join(500)
            track.release()
            finished = true
        }

        private fun buildTrack(): AudioTrack {
            val format = AudioFormat.Builder()
                .setSampleRate(SAMPLE_RATE)
                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                .build()
            val minBuf = AudioTrack.getMinBufferSize(SAMPLE_RATE, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT)
            val builder = AudioTrack.Builder()
                .setAudioAttributes(
                    AudioAttributes.Builder()
                        .setUsage(AudioAttributes.USAGE_MEDIA)
                        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
                        .build(),
                )
                .setAudioFormat(format)
                .setBufferSizeInBytes(maxOf(minBuf, CHUNK * 4))
                .setTransferMode(AudioTrack.MODE_STREAM)
            if (context != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) builder.setContext(context)
            val track = builder.build()
            val telephony = telephonyOutput() ?: run {
                track.release()
                throw IllegalStateException("TELEPHONY output device not found")
            }
            track.setPreferredDevice(telephony)
            return track
        }
    }

    companion object {
        private const val TAG = "VoicePlayer"
        const val SAMPLE_RATE = 16_000
        private const val CHUNK = 640 // 20 ms

        fun telephonyOutput(): AudioDeviceInfo? {
            val getDevices = AudioManager::class.java
                .getDeclaredMethod("getDevicesStatic", Int::class.javaPrimitiveType)
                .apply { isAccessible = true }
            @Suppress("UNCHECKED_CAST")
            val devices = getDevices.invoke(null, AudioManager.GET_DEVICES_OUTPUTS) as Array<AudioDeviceInfo>
            return devices.firstOrNull { it.type == AudioDeviceInfo.TYPE_TELEPHONY }
        }
    }
}
