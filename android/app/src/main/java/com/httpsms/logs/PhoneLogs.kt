package com.httpsms.logs

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.provider.CallLog
import android.provider.Telephony
import android.text.format.DateUtils
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale

/** One SMS from the phone's own message store. */
data class Sms(val id: Long, val threadId: Long, val address: String, val body: String, val date: Long, val type: Int, val read: Boolean) {
    val incoming get() = type == Telephony.Sms.MESSAGE_TYPE_INBOX
    val failed get() = type == Telephony.Sms.MESSAGE_TYPE_FAILED
    val pending get() = type == Telephony.Sms.MESSAGE_TYPE_OUTBOX || type == Telephony.Sms.MESSAGE_TYPE_QUEUED
}

/** A conversation: everything exchanged with one number, newest message first in the list. */
data class SmsThread(val threadId: Long, val address: String, val last: Sms, val count: Int, val unread: Int)

/** One entry from the phone's call history. */
/** [sim]: SIM1/SIM2 the call was on, when the phone can tell. */
data class CallEntry(val id: Long, val number: String, val name: String?, val type: Int, val date: Long, val durationSec: Long, val sim: String? = null) {
    val missed get() = type == CallLog.Calls.MISSED_TYPE || type == CallLog.Calls.REJECTED_TYPE || type == CallLog.Calls.BLOCKED_TYPE
    val incoming get() = type == CallLog.Calls.INCOMING_TYPE || type == CallLog.Calls.ANSWERED_EXTERNALLY_TYPE
    val outgoing get() = type == CallLog.Calls.OUTGOING_TYPE
}

/**
 * Reads the phone's own SMS and call history (the gateway's sends and the voice-message calls are
 * in there too). Blocking: call off the main thread. Needs READ_SMS / READ_CALL_LOG.
 */
object PhoneLogs {
    fun canReadSms(c: Context) = c.checkSelfPermission(Manifest.permission.READ_SMS) == PackageManager.PERMISSION_GRANTED
    fun canReadCalls(c: Context) = c.checkSelfPermission(Manifest.permission.READ_CALL_LOG) == PackageManager.PERMISSION_GRANTED

    private val SMS_COLUMNS = arrayOf(
        Telephony.Sms._ID, Telephony.Sms.THREAD_ID, Telephony.Sms.ADDRESS, Telephony.Sms.BODY,
        Telephony.Sms.DATE, Telephony.Sms.TYPE, Telephony.Sms.READ,
    )

    // No "LIMIT n" in the sort order: newer Android (14+, HyperOS) rejects it ("Invalid token LIMIT") and the
    // screen crashed. Sort only, and stop reading after [limit] rows. A phone that still refuses gets an empty list.
    private fun querySms(c: Context, selection: String?, args: Array<String>?, order: String, limit: Int): List<Sms> {
        val out = ArrayList<Sms>()
        runCatching { c.contentResolver.query(Telephony.Sms.CONTENT_URI, SMS_COLUMNS, selection, args, order) }.getOrNull()?.use { cur ->
            while (out.size < limit && cur.moveToNext()) {
                out += Sms(
                    id = cur.getLong(0),
                    threadId = cur.getLong(1),
                    address = cur.getString(2).orEmpty(),
                    body = cur.getString(3).orEmpty(),
                    date = cur.getLong(4),
                    type = cur.getInt(5),
                    read = cur.getInt(6) == 1,
                )
            }
        }
        return out
    }

    /** Conversations, newest first, from the latest [limit] messages. */
    fun threads(c: Context, limit: Int = 3000): List<SmsThread> {
        if (!canReadSms(c)) return emptyList()
        val all = querySms(c, null, null, "${Telephony.Sms.DATE} DESC", limit)
        return all.groupBy { it.threadId }.map { (id, msgs) ->
            SmsThread(id, msgs.first().address, msgs.first(), msgs.size, msgs.count { it.incoming && !it.read })
        }.sortedByDescending { it.last.date }
    }

    /** One conversation, oldest first (chat order). */
    fun thread(c: Context, threadId: Long, limit: Int = 500): List<Sms> {
        if (!canReadSms(c)) return emptyList()
        return querySms(c, "${Telephony.Sms.THREAD_ID} = ?", arrayOf(threadId.toString()), "${Telephony.Sms.DATE} DESC", limit).reversed()
    }

    fun calls(c: Context, limit: Int = 500): List<CallEntry> {
        if (!canReadCalls(c)) return emptyList()
        val out = ArrayList<CallEntry>()
        val cols = arrayOf(CallLog.Calls._ID, CallLog.Calls.NUMBER, CallLog.Calls.CACHED_NAME, CallLog.Calls.TYPE, CallLog.Calls.DATE, CallLog.Calls.DURATION, CallLog.Calls.PHONE_ACCOUNT_ID)
        val simOf = HashMap<String, String?>()
        runCatching { c.contentResolver.query(CallLog.Calls.CONTENT_URI, cols, null, null, "${CallLog.Calls.DATE} DESC") }.getOrNull()?.use { cur ->
            while (out.size < limit && cur.moveToNext()) {
                val account = cur.getString(6)
                val sim = account?.let { simOf.getOrPut(it) { com.httpsms.voice.telecom.PhoneCalls.simOfAccount(c, it) } }
                out += CallEntry(cur.getLong(0), cur.getString(1).orEmpty(), cur.getString(2), cur.getInt(3), cur.getLong(4), cur.getLong(5), sim)
            }
        }
        return out
    }
}

/** "11:52", "Yesterday", "Mon", "16 Dec" or "16 Dec 2025". */
fun shortTime(ms: Long): String {
    val now = Calendar.getInstance()
    val then = Calendar.getInstance().apply { timeInMillis = ms }
    val sameYear = now.get(Calendar.YEAR) == then.get(Calendar.YEAR)
    return when {
        DateUtils.isToday(ms) -> SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(ms))
        DateUtils.isToday(ms + DateUtils.DAY_IN_MILLIS) -> "Yesterday"
        System.currentTimeMillis() - ms < 6 * DateUtils.DAY_IN_MILLIS -> SimpleDateFormat("EEE", Locale.getDefault()).format(Date(ms))
        sameYear -> SimpleDateFormat("d MMM", Locale.getDefault()).format(Date(ms))
        else -> SimpleDateFormat("d MMM yyyy", Locale.getDefault()).format(Date(ms))
    }
}

/** Day heading for grouped lists: "Today", "Yesterday", "Monday, 14 Dec". */
fun dayHeading(ms: Long): String = when {
    DateUtils.isToday(ms) -> "Today"
    DateUtils.isToday(ms + DateUtils.DAY_IN_MILLIS) -> "Yesterday"
    else -> SimpleDateFormat("EEEE, d MMM", Locale.getDefault()).format(Date(ms))
}

fun clockTime(ms: Long): String = SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(ms))

fun dayKey(ms: Long): String = SimpleDateFormat("yyyyMMdd", Locale.getDefault()).format(Date(ms))

fun duration(sec: Long): String = when {
    sec <= 0 -> ""
    sec < 60 -> "${sec}s"
    else -> "${sec / 60}m ${sec % 60}s"
}

/** Initials or a digit for the avatar circle. */
fun avatarText(name: String?, number: String): String {
    val n = name?.trim().orEmpty()
    if (n.isNotEmpty() && n.first().isLetter()) return n.split(" ").filter { it.isNotEmpty() }.take(2).joinToString("") { it.first().uppercase() }
    return number.firstOrNull { it.isLetter() }?.uppercase() ?: ""
}

/** "+977 980-1111111": the same readable format Home uses for SIM numbers. */
fun displayNumber(raw: String): String {
    if (raw.isBlank()) return raw
    return runCatching { android.telephony.PhoneNumberUtils.formatNumber(raw, "NP") }.getOrNull() ?: raw
}

/** "Just now", "5 min ago", "Today, 14:05", "Yesterday, 23:58", "16 Dec, 09:12". */
fun relativeTime(ms: Long): String {
    val diff = System.currentTimeMillis() - ms
    return when {
        diff < 60_000 -> "Just now"
        diff < 60 * 60_000 -> "${diff / 60_000} min ago"
        DateUtils.isToday(ms) -> "Today, ${clockTime(ms)}"
        DateUtils.isToday(ms + DateUtils.DAY_IN_MILLIS) -> "Yesterday, ${clockTime(ms)}"
        else -> SimpleDateFormat("d MMM, HH:mm", Locale.getDefault()).format(Date(ms))
    }
}
