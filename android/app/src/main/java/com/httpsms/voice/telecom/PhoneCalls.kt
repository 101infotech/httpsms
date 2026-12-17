package com.httpsms.voice.telecom

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Bundle
import android.provider.ContactsContract
import android.telecom.PhoneAccountHandle
import android.telecom.TelecomManager
import android.telephony.SubscriptionManager
import androidx.preference.PreferenceManager
import com.httpsms.Constants
import com.httpsms.Settings
import timber.log.Timber

/**
 * The owner's own calls: which SIM to call on, placing the call, and contact names.
 * Voice-message calls pick their SIM in [com.httpsms.voice.VoiceCallWorker].
 */
object PhoneCalls {
    private const val PREF_CALL_SIM = "SETTINGS_CALL_SIM"

    /** A SIM calls can go out on, labelled with the company it sends SMS for. */
    data class SimChoice(val sim: String, val label: String, val company: String?)

    fun canCall(c: Context) = c.checkSelfPermission(Manifest.permission.CALL_PHONE) == PackageManager.PERMISSION_GRANTED
    fun canReadContacts(c: Context) = c.checkSelfPermission(Manifest.permission.READ_CONTACTS) == PackageManager.PERMISSION_GRANTED

    /** Both SIMs when the phone has two, else none (nothing to choose). */
    fun simChoices(c: Context): List<SimChoice> {
        if (!Settings.isDualSIM(c)) return emptyList()
        return listOf(Constants.SIM1, Constants.SIM2).map { sim ->
            val slot = if (sim == Constants.SIM2) 2 else 1
            SimChoice(sim, "SIM $slot", Settings.getCompany(c, sim))
        }
    }

    /** The SIM saved with "Always use this SIM", or null to ask each time. */
    fun rememberedSim(c: Context): String? =
        PreferenceManager.getDefaultSharedPreferences(c).getString(PREF_CALL_SIM, null)?.takeIf { it == Constants.SIM1 || it == Constants.SIM2 }

    fun rememberSim(c: Context, sim: String?) {
        PreferenceManager.getDefaultSharedPreferences(c).edit().putString(PREF_CALL_SIM, sim).apply()
    }

    /** SIM1/SIM2 as Android's phone account (null: let Android pick). */
    fun accountFor(c: Context, sim: String): PhoneAccountHandle? = runCatching {
        if (c.checkSelfPermission(Manifest.permission.READ_PHONE_STATE) != PackageManager.PERMISSION_GRANTED) return null
        val telecom = c.getSystemService(TelecomManager::class.java)
        val accounts = telecom.callCapablePhoneAccounts
        if (accounts.size < 2) return accounts.firstOrNull()
        val slot = if (sim == Constants.SIM2) 1 else 0
        val subId = c.getSystemService(SubscriptionManager::class.java)?.getActiveSubscriptionInfoForSimSlotIndex(slot)?.subscriptionId
        accounts.firstOrNull { it.id == subId?.toString() } ?: accounts.getOrNull(slot)
    }.getOrNull()

    /** Which SIM (SIM1/SIM2) a phone account id from the call log or a call belongs to; null if unknown. */
    fun simOfAccount(c: Context, accountId: String?): String? = runCatching {
        if (accountId.isNullOrBlank() || c.checkSelfPermission(Manifest.permission.READ_PHONE_STATE) != PackageManager.PERMISSION_GRANTED) return null
        val subs = c.getSystemService(SubscriptionManager::class.java)?.activeSubscriptionInfoList.orEmpty()
        val info = subs.firstOrNull { it.subscriptionId.toString() == accountId || it.iccId == accountId } ?: return null
        if (info.simSlotIndex == 1) Constants.SIM2 else Constants.SIM1
    }.getOrNull()

    /** Calls [number] on [sim] (null: Android's default SIM). Returns an error to show, or null. */
    fun place(c: Context, number: String, sim: String?): String? {
        if (!canCall(c)) return "Allow phone calls first"
        val clean = number.trim()
        if (clean.isEmpty()) return "Type a number"
        val extras = Bundle()
        sim?.let { accountFor(c, it) }?.let { extras.putParcelable(TelecomManager.EXTRA_PHONE_ACCOUNT_HANDLE, it) }
        return runCatching { c.getSystemService(TelecomManager::class.java).placeCall(Uri.fromParts("tel", clean, null), extras) }
            .onFailure { Timber.e(it, "placeCall failed") }
            .exceptionOrNull()?.let { "Could not call: ${it.message}" }
    }

    // ---- contacts

    data class Contact(val name: String, val number: String, val digits: String, val t9: String)

    @Volatile private var cache: Pair<Long, List<Contact>>? = null

    /** Everyone in the phone's contacts with a number (cached for a minute). Blocking: call off the main thread. */
    fun contacts(c: Context): List<Contact> {
        if (!canReadContacts(c)) return emptyList()
        cache?.let { (at, list) -> if (System.currentTimeMillis() - at < 60_000) return list }
        val out = ArrayList<Contact>()
        val seen = HashSet<String>()
        val cols = arrayOf(ContactsContract.CommonDataKinds.Phone.DISPLAY_NAME, ContactsContract.CommonDataKinds.Phone.NUMBER)
        runCatching {
            c.contentResolver.query(ContactsContract.CommonDataKinds.Phone.CONTENT_URI, cols, null, null, "${ContactsContract.CommonDataKinds.Phone.DISPLAY_NAME} ASC")
        }.getOrNull()?.use { cur ->
            while (cur.moveToNext()) {
                val name = cur.getString(0)?.trim().orEmpty()
                val number = cur.getString(1)?.trim().orEmpty()
                val digits = number.filter { it.isDigit() }
                if (digits.isEmpty() || !seen.add("$name|${digits.takeLast(10)}")) continue
                out += Contact(name.ifEmpty { number }, number, digits, t9Of(name))
            }
        }
        cache = System.currentTimeMillis() to out
        return out
    }

    /** Contacts whose number contains the typed digits, or whose name spells them on the keypad (T9). */
    fun search(all: List<Contact>, typed: String, limit: Int = 4): List<Contact> {
        val q = typed.filter { it.isDigit() }
        if (q.isEmpty()) return emptyList()
        val byNumber = all.filter { it.digits.contains(q) || (q.startsWith("0") && it.digits.contains(q.drop(1))) }
        val byName = if (q.length >= 2) all.filter { c -> c.t9.split(' ').any { it.startsWith(q) } || c.t9.replace(" ", "").startsWith(q) } else emptyList()
        return (byNumber + byName).distinctBy { it.digits.takeLast(10) + it.name }.take(limit)
    }

    /** The contact name for a number, or null. Blocking. */
    fun nameFor(c: Context, number: String): String? {
        if (number.isBlank() || !canReadContacts(c)) return null
        val uri = Uri.withAppendedPath(ContactsContract.PhoneLookup.CONTENT_FILTER_URI, Uri.encode(number))
        return runCatching {
            c.contentResolver.query(uri, arrayOf(ContactsContract.PhoneLookup.DISPLAY_NAME), null, null, null)?.use { cur ->
                if (cur.moveToFirst()) cur.getString(0)?.takeIf { it.isNotBlank() } else null
            }
        }.getOrNull()
    }

    private val T9 = mapOf(
        'a' to '2', 'b' to '2', 'c' to '2', 'd' to '3', 'e' to '3', 'f' to '3', 'g' to '4', 'h' to '4', 'i' to '4',
        'j' to '5', 'k' to '5', 'l' to '5', 'm' to '6', 'n' to '6', 'o' to '6', 'p' to '7', 'q' to '7', 'r' to '7', 's' to '7',
        't' to '8', 'u' to '8', 'v' to '8', 'w' to '9', 'x' to '9', 'y' to '9', 'z' to '9',
    )

    /** "Ram Bahadur" → "726 2242387": each word as keypad digits. */
    fun t9Of(name: String) = name.lowercase().split(Regex("\\s+")).filter { it.isNotEmpty() }
        .joinToString(" ") { w -> w.mapNotNull { ch -> T9[ch] ?: ch.takeIf { it.isDigit() } }.joinToString("") }
}
