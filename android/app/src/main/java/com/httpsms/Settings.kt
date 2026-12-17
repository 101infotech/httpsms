package com.httpsms

import android.content.Context
import android.os.BatteryManager
import androidx.preference.PreferenceManager
import timber.log.Timber
import java.net.URI
import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter

object Settings {
    private const val SETTINGS_SIM1_PHONE_NUMBER = "SETTINGS_SIM1_PHONE_NUMBER"
    private const val SETTINGS_SIM1_COMPANY = "SETTINGS_SIM1_COMPANY"
    private const val SETTINGS_SIM2_COMPANY = "SETTINGS_SIM2_COMPANY"
    private const val SETTINGS_SIM2_PHONE_NUMBER = "SETTINGS_SIM2_PHONE_NUMBER"
    private const val SETTINGS_SIM1_ACTIVE = "SETTINGS_SIM1_ACTIVE_STATUS"
    private const val SETTINGS_SIM2_ACTIVE = "SETTINGS_SIM2_ACTIVE_STATUS"
    private const val SETTINGS_SIM1_INCOMING_ACTIVE = "SETTINGS_SIM1_INCOMING_ACTIVE"
    private const val SETTINGS_SIM2_INCOMING_ACTIVE = "SETTINGS_SIM2_INCOMING_ACTIVE"
    private const val SETTINGS_SIM1_INCOMING_CALL_ACTIVE = "SETTINGS_SIM1_INCOMING_CALL_ACTIVE"
    private const val SETTINGS_SIM2_INCOMING_CALL_ACTIVE = "SETTINGS_SIM2_INCOMING_CALL_ACTIVE"
    private const val SETTINGS_DEBUG_LOG_ENABLED = "SETTINGS_DEBUG_LOG_ENABLED"
    private const val SETTINGS_API_KEY = "SETTINGS_API_KEY"
    private const val SETTINGS_SIM2_API_KEY = "SETTINGS_SIM2_API_KEY"
    private const val SETTINGS_SERVER_URL = "SETTINGS_SERVER_URL"
    private const val SETTINGS_FCM_TOKEN = "SETTINGS_FCM_TOKEN"
    private const val SETTINGS_USER_ID = "SETTINGS_USER_ID"
    private const val SETTINGS_FCM_TOKEN_UPDATE_TIMESTAMP = "SETTINGS_FCM_TOKEN_UPDATE_TIMESTAMP"
    private const val SETTINGS_HEARTBEAT_TIMESTAMP = "SETTINGS_HEARTBEAT_TIMESTAMP"
    private const val SETTINGS_ENCRYPTION_KEY = "SETTINGS_ENCRYPTION_KEY"
    private const val SETTINGS_ENCRYPT_RECEIVED_MESSAGES = "SETTINGS_ENCRYPT_RECEIVED_MESSAGES"

    fun getPhoneNumber(context:Context, sim: String): String {
        if (sim == Constants.SIM2) {
            return getSIM2PhoneNumber(context)
        }
        return getSIM1PhoneNumber(context)
    }

    fun getSIM1PhoneNumber(context: Context): String {
        Timber.d(Settings::getSIM1PhoneNumber.name)

        val owner = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_SIM1_PHONE_NUMBER, null)

        if (owner == null) {
            Timber.i("cannot get owner from preference [${this.SETTINGS_SIM1_PHONE_NUMBER}]")
            return ""
        }

        Timber.d("SETTINGS_SIM1_PHONE_NUMBER: [$owner]")
        return owner
    }

    fun getSIM2PhoneNumber(context: Context): String {
        Timber.d(Settings::getSIM2PhoneNumber.name)

        val owner = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_SIM2_PHONE_NUMBER, null)

        if (owner == null) {
            Timber.i("cannot get owner from preference [${this.SETTINGS_SIM2_PHONE_NUMBER}]")
            return ""
        }

        Timber.d("SETTINGS_SIM2_PHONE_NUMBER: [$owner]")
        return owner
    }

    fun hasOwner(context: Context): Boolean {
        return getSIM1PhoneNumber(context) != ""
    }

    fun getFcmTokenLastUpdateTimestamp(context: Context): Long {
        Timber.d(Settings::getFcmTokenLastUpdateTimestamp.name)

        val timestamp = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getLong(this.SETTINGS_FCM_TOKEN_UPDATE_TIMESTAMP,0)

        Timber.d("SETTINGS_FCM_TOKEN_UPDATE_TIMESTAMP: [$timestamp]")
        return timestamp
    }


    fun setFcmTokenLastUpdateTimestampAsync(context: Context, timestamp: Long) {
        Timber.d(Settings::setFcmTokenLastUpdateTimestampAsync.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putLong(this.SETTINGS_FCM_TOKEN_UPDATE_TIMESTAMP, timestamp)
            .apply()
    }

    fun setSIM1PhoneNumber(context: Context, owner: String?) {
        Timber.d(Settings::setSIM1PhoneNumber.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_SIM1_PHONE_NUMBER, owner)
            .apply()
    }

    fun setSIM2PhoneNumber(context: Context, owner: String?) {
        Timber.d(Settings::setSIM2PhoneNumber.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_SIM2_PHONE_NUMBER, owner)
            .apply()
    }

    fun isIncomingMessageEnabled(context: Context, sim: String): Boolean {
        var setting = this.SETTINGS_SIM1_INCOMING_ACTIVE
        if (sim == Constants.SIM2) {
            setting = this.SETTINGS_SIM2_INCOMING_ACTIVE
        }
        val activeStatus = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getBoolean(setting,true)

        Timber.d("SETTINGS_${sim}_INCOMING_ACTIVE: [$activeStatus]")
        return activeStatus
    }

    fun isIncomingCallEventsEnabled(context: Context, sim: String): Boolean {
        var setting = this.SETTINGS_SIM1_INCOMING_CALL_ACTIVE
        if (sim == Constants.SIM2) {
            setting = this.SETTINGS_SIM2_INCOMING_CALL_ACTIVE
        }
        val activeStatus = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getBoolean(setting,false)

        Timber.d("SETTINGS_${sim}_INCOMING_CALL_ACTIVE: [$activeStatus]")
        return activeStatus
    }

    fun setIncomingCallEventsEnabled(context: Context, sim: String, enabled: Boolean) {
        var setting = this.SETTINGS_SIM1_INCOMING_CALL_ACTIVE
        if (sim == Constants.SIM2) {
            setting = this.SETTINGS_SIM2_INCOMING_CALL_ACTIVE
        }

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putBoolean(setting, enabled)
            .apply()
    }


    fun isDebugLogEnabled(context: Context) : Boolean {
        Timber.d(Settings::isDebugLogEnabled.name)

        return PreferenceManager
            .getDefaultSharedPreferences(context)
            .getBoolean(this.SETTINGS_DEBUG_LOG_ENABLED, false)
    }

    fun setDebugLogEnabled(context: Context, status: Boolean) {
        Timber.d(Settings::setDebugLogEnabled.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putBoolean(this.SETTINGS_DEBUG_LOG_ENABLED, status)
            .apply()
    }

    fun setIncomingActiveSIM1(context: Context, status: Boolean) {
        Timber.d(Settings::setIncomingActiveSIM1.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putBoolean(this.SETTINGS_SIM1_INCOMING_ACTIVE, status)
            .apply()
    }

    fun setEncryptReceivedMessages(context: Context, status: Boolean) {
        Timber.d(Settings::setEncryptReceivedMessages.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putBoolean(this.SETTINGS_ENCRYPT_RECEIVED_MESSAGES, status)
            .apply()
    }

    fun encryptReceivedMessages(context: Context): Boolean {
        Timber.d(Settings::encryptReceivedMessages.name)

        val encryptReceivedMessages = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getBoolean(this.SETTINGS_ENCRYPT_RECEIVED_MESSAGES,false)

        Timber.d("SETTINGS_ENCRYPT_RECEIVED_MESSAGES: [$encryptReceivedMessages]")
        return encryptReceivedMessages && !getEncryptionKey(context).isNullOrEmpty()
    }

    fun setEncryptionKey(context: Context, key: String?) {
        Timber.d(Settings::setEncryptionKey.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_ENCRYPTION_KEY, key)
            .apply()
    }

    fun getEncryptionKey(context: Context): String? {
        Timber.d(Settings::getEncryptionKey.name)

        return PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_ENCRYPTION_KEY, "")
    }

    fun setIncomingActiveSIM2(context: Context, status: Boolean) {
        Timber.d(Settings::setIncomingActiveSIM2.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putBoolean(this.SETTINGS_SIM2_INCOMING_ACTIVE, status)
            .apply()
    }


    fun getActiveStatus(context: Context, sim: String): Boolean {
        var setting = this.SETTINGS_SIM1_ACTIVE
        if (sim == Constants.SIM2) {
            setting = this.SETTINGS_SIM2_ACTIVE
        }
        var activeStatus = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getBoolean(setting,true)

        if (sim == Constants.SIM2) {
            activeStatus = activeStatus && isDualSIM(context)
        }

        Timber.d("SETTINGS_${sim}_ACTIVE: [$activeStatus]")
        return activeStatus
    }

    fun setActiveStatusAsync(context: Context, status: Boolean, sim: String) {
        Timber.d(Settings::setActiveStatusAsync.name)

        var setting = this.SETTINGS_SIM1_ACTIVE
        if (sim == Constants.SIM2) {
            setting = this.SETTINGS_SIM2_ACTIVE
        }

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putBoolean(setting, status)
            .apply()
    }

    fun isLoggedIn(context: Context): Boolean {
       return getApiKey(context) != null && hasOwner(context)
    }

    fun isDualSIM(context: Context): Boolean {
        return getSIM1PhoneNumber(context) != "" && getSIM2PhoneNumber(context) != ""
    }

    private fun getApiKey(context: Context): String?{
        Timber.d(Settings::getApiKey.name)

        val apiKey = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_API_KEY,null)

        Timber.d("SETTINGS_API_KEY: [$apiKey]")
        return apiKey
    }

    fun getApiKeyOrDefault(context:Context): String {
        return getApiKey(context) ?: ""
    }

    /**
     * A dual-SIM phone can serve two companies: SIM 2 then has its own device key, from the other company's
     * "SIM 2 only" pairing code. Null means SIM 2 belongs to the same company as SIM 1.
     */
    fun getSim2ApiKey(context: Context): String? {
        return PreferenceManager.getDefaultSharedPreferences(context).getString(this.SETTINGS_SIM2_API_KEY, null)?.takeIf { it.isNotBlank() }
    }

    fun setSim2ApiKey(context: Context, apiKey: String?) {
        Timber.d(Settings::setSim2ApiKey.name)
        PreferenceManager.getDefaultSharedPreferences(context).edit().putString(this.SETTINGS_SIM2_API_KEY, apiKey).remove(SETTINGS_SIM2_COMPANY).apply()
    }

    /** The key for this SIM's company. */
    fun getApiKeyForSim(context: Context, sim: String): String {
        if (sim == Constants.SIM2) {
            getSim2ApiKey(context)?.let { return it }
        }
        return getApiKeyOrDefault(context)
    }

    fun isCharging(context: Context): Boolean {
        val myBatteryManager = context.getSystemService(Context.BATTERY_SERVICE) as BatteryManager
        return myBatteryManager.isCharging
    }

    fun setUserID(context:Context, userID: String?) {
        Timber.d(Settings::setUserID.name)
        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_USER_ID, userID)
            .apply()
    }

    // getUserID don't log here as this will create recursion on the LogTail sink
    fun getUserID(context:Context): String  {
        val userID = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_USER_ID,null)
        return userID ?: ""
    }

    fun getServerUrlOrDefault(context:Context): URI {
        // sms.saubhagyagroup.com is retired: phones talk to Saubhagya AI's phone API (docs/SMS_RETIREMENT_PLAN.md).
        val urlString = getServerUrl(context) ?: "https://saubhagya-ai-api.saubhagyagroup.com/sms"
        return URI(urlString)
    }

    private fun getServerUrl(context: Context): String? {
        Timber.d(Settings::getServerUrl.name)

        val serverUrl = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_SERVER_URL,null)

        Timber.d("SETTINGS_SERVER_URL: [$serverUrl]")
        return serverUrl
    }

    fun setServerUrlAsync(context: Context, serverURL: String?) {
        Timber.d(Settings::SETTINGS_SERVER_URL.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_SERVER_URL, serverURL)
            .apply()
    }

    fun setApiKeyAsync(context: Context, apiKey: String?) {
        Timber.d(Settings::setApiKeyAsync.name)

        // A new key can mean a new company: forget the names until the server says again.
        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_API_KEY, apiKey)
            .remove(SETTINGS_SIM1_COMPANY)
            .remove(SETTINGS_SIM2_COMPANY)
            .apply()
    }

    /** The company this SIM sends for, as the server last said (see [CompanySync]). */
    fun getCompany(context: Context, sim: String): String? {
        val key = if (sim == Constants.SIM2) SETTINGS_SIM2_COMPANY else SETTINGS_SIM1_COMPANY
        return PreferenceManager.getDefaultSharedPreferences(context).getString(key, null)?.takeIf { it.isNotBlank() }
    }

    /**
     * Why this SIM's company is not known: "offline" (server not reached), "rejected" (the key was refused),
     * "unknown" (the server answered without a name: it needs updating), or null (known, or not asked yet).
     */
    fun getCompanyIssue(context: Context, sim: String): String? =
        PreferenceManager.getDefaultSharedPreferences(context).getString("SETTINGS_${sim}_COMPANY_ISSUE", null)

    fun setCompanyIssue(context: Context, sim: String, issue: String?) {
        PreferenceManager.getDefaultSharedPreferences(context).edit().putString("SETTINGS_${sim}_COMPANY_ISSUE", issue).apply()
    }

    fun setCompany(context: Context, sim: String, name: String?) {
        val key = if (sim == Constants.SIM2) SETTINGS_SIM2_COMPANY else SETTINGS_SIM1_COMPANY
        PreferenceManager.getDefaultSharedPreferences(context).edit().putString(key, name).apply()
    }

    fun getFcmToken(context: Context): String?{
        Timber.d(Settings::getFcmToken.name)

        val activeStatus = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getString(this.SETTINGS_FCM_TOKEN,null)

        Timber.d("SETTINGS_FCM_TOKEN: [$activeStatus]")
        return activeStatus
    }

    fun setFcmTokenAsync(context: Context, apiKey: String) {
        Timber.d(Settings::setApiKeyAsync.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putString(this.SETTINGS_FCM_TOKEN, apiKey)
            .apply()
    }

    fun getHeartbeatTimestamp(context: Context): Long {
        Timber.d(Settings::getHeartbeatTimestamp.name)

        val timestamp = PreferenceManager
            .getDefaultSharedPreferences(context)
            .getLong(this.SETTINGS_HEARTBEAT_TIMESTAMP,0)

        Timber.d("SETTINGS_HEARTBEAT_TIMESTAMP: [$timestamp]")
        return timestamp
    }

    fun currentTimestamp(): String {
        return DateTimeFormatter.ofPattern(Constants.TIMESTAMP_PATTERN).format(
            ZonedDateTime.now(ZoneOffset.UTC)
        ).replace("+", "Z")
    }


    fun setHeartbeatTimestampAsync(context: Context, timestamp: Long) {
        Timber.d(Settings::setHeartbeatTimestampAsync.name)

        PreferenceManager.getDefaultSharedPreferences(context)
            .edit()
            .putLong(this.SETTINGS_HEARTBEAT_TIMESTAMP, timestamp)
            .apply()
    }
}
