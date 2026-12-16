package com.httpsms.voice.telecom

import android.telecom.Call
import com.httpsms.voice.VoiceJob
import java.util.IdentityHashMap

/**
 * Links Android's Call objects to voice-message jobs. The worker reserves a job before dialing;
 * the InCallService claims it when the outgoing call to that number appears. Calls nobody
 * reserved are the owner's own calls and get the normal in-call screen.
 */
object VoiceCallRegistry {
    class Active(val job: VoiceJob, val pcm: ByteArray) {
        val addedAt = System.currentTimeMillis()
        @Volatile var answeredAt: Long? = null
        @Volatile var playing = false
        @Volatile var playedMs = 0L
        @Volatile var reported = false
    }

    private val reserved = LinkedHashMap<String, Pair<VoiceJob, ByteArray>>()
    private val byCall = IdentityHashMap<Call, Active>()
    private val humanCalls = mutableListOf<Call>()
    private val listeners = mutableSetOf<() -> Unit>()

    @Synchronized
    fun reserve(job: VoiceJob, pcm: ByteArray) {
        reserved[job.id] = job to pcm
    }

    @Synchronized
    fun cancel(callId: String) {
        reserved.remove(callId)
    }

    @Synchronized
    fun hasActiveCall(): Boolean = byCall.isNotEmpty() || humanCalls.isNotEmpty()

    /** An outgoing call to a reserved number becomes that voice job. */
    @Synchronized
    fun claim(call: Call, number: String, outgoing: Boolean): Active? {
        if (!outgoing || reserved.isEmpty()) return null
        val digits = number.filter(Char::isDigit)
        val match = reserved.entries.firstOrNull { (_, v) ->
            val d = v.first.to.filter(Char::isDigit)
            d == digits || (d.length >= 10 && digits.length >= 10 && d.takeLast(10) == digits.takeLast(10))
        } ?: return null
        reserved.remove(match.key)
        return Active(match.value.first, match.value.second).also { byCall[call] = it }
    }

    @Synchronized
    fun voice(call: Call): Active? = byCall[call]

    @Synchronized
    fun remove(call: Call): Active? {
        humanCalls.remove(call)
        notifyListeners()
        return byCall.remove(call)
    }

    // ---- the owner's own calls (shown in InCallActivity)
    @Synchronized
    fun addHuman(call: Call) {
        humanCalls.add(call)
        notifyListeners()
    }

    @Synchronized
    fun humanCalls(): List<Call> = humanCalls.toList()

    @Synchronized
    fun addListener(l: () -> Unit) { listeners.add(l) }

    @Synchronized
    fun removeListener(l: () -> Unit) { listeners.remove(l) }

    fun notifyListeners() {
        val copy = synchronized(this) { listeners.toList() }
        copy.forEach { runCatching(it) }
    }
}
