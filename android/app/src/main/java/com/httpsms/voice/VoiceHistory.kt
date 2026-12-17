package com.httpsms.voice

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

/**
 * The last voice-message calls on this phone, for the Calls tab. The server keeps the full record;
 * this is a small local copy (newest first, at most [MAX]) updated as each call reports its events.
 */
object VoiceHistory {
    private const val PREFS = "voice_history"
    private const val KEY = "calls"
    private const val MAX = 50

    enum class Outcome { CALLING, PLAYED, NO_ANSWER, FAILED }

    data class Entry(val id: String, val number: String, val at: Long, val outcome: Outcome, val playedMs: Long, val reason: String?)

    @Synchronized
    fun all(context: Context): List<Entry> {
        val raw = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY, "[]")
        val arr = runCatching { JSONArray(raw) }.getOrDefault(JSONArray())
        return (0 until arr.length()).mapNotNull { i ->
            runCatching {
                val o = arr.getJSONObject(i)
                Entry(
                    o.getString("id"), o.optString("number"), o.getLong("at"),
                    Outcome.valueOf(o.getString("outcome")), o.optLong("playedMs"), o.optString("reason").ifEmpty { null },
                )
            }.getOrNull()
        }
    }

    /** The worker fetched the job: remember the number. */
    fun start(context: Context, id: String, number: String) = upsert(context, id) { it?.copy(number = number) ?: Entry(id, number, System.currentTimeMillis(), Outcome.CALLING, 0, null) }

    /** Mirror an event sent to the server ("dialing", "answered", "ended", "failed"). */
    fun event(context: Context, id: String, event: String, playedMs: Long?, reason: String?) = upsert(context, id) { prev ->
        val base = prev ?: Entry(id, "", System.currentTimeMillis(), Outcome.CALLING, 0, null)
        when (event) {
            "failed" -> base.copy(outcome = Outcome.FAILED, reason = reason)
            "ended" -> if ((playedMs ?: 0) > 0) base.copy(outcome = Outcome.PLAYED, playedMs = playedMs ?: 0) else base.copy(outcome = Outcome.NO_ANSWER)
            else -> base.copy(outcome = Outcome.CALLING)
        }
    }

    @Synchronized
    private fun upsert(context: Context, id: String, change: (Entry?) -> Entry) {
        val list = all(context).toMutableList()
        val i = list.indexOfFirst { it.id == id }
        val next = change(list.getOrNull(i))
        if (i >= 0) list[i] = next else list.add(0, next)
        val arr = JSONArray()
        list.take(MAX).forEach { e ->
            arr.put(JSONObject().apply {
                put("id", e.id); put("number", e.number); put("at", e.at); put("outcome", e.outcome.name)
                put("playedMs", e.playedMs); e.reason?.let { put("reason", it) }
            })
        }
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(KEY, arr.toString()).apply()
    }
}
