package com.httpsms

import android.Manifest
import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.telephony.SmsManager
import android.telephony.SubscriptionManager
import androidx.core.app.ActivityCompat
import timber.log.Timber


class SmsManagerService {
    companion object {
        private const val ACTION_SMS_SENT = "SMS_SENT"
        private const val ACTION_SMS_DELIVERED = "SMS_DELIVERED"

        fun sentAction(): String {
            return "${BuildConfig.APPLICATION_ID}.$ACTION_SMS_SENT"
        }

        fun deliveredAction(): String {
            return "${BuildConfig.APPLICATION_ID}.$ACTION_SMS_DELIVERED"
        }

        fun isDualSIM(context: Context) : Boolean {
            if (ActivityCompat.checkSelfPermission(context, Manifest.permission.READ_PHONE_STATE) != PackageManager.PERMISSION_GRANTED
            ) {
                Timber.w("cannot check if dual sim, no permission")
                return false
            }
            val localSubscriptionManager: SubscriptionManager = if (Build.VERSION.SDK_INT < 31) {
                SubscriptionManager.from(context)
            } else {
                context.getSystemService(SubscriptionManager::class.java)
            }
            return (localSubscriptionManager.activeSubscriptionInfoList?.size ?: 0) > 1
        }
    }

    fun messageParts(context: Context, content: String, sim: String): ArrayList<String> {
        return getSmsManager(context, sim).divideMessage(content)
    }

    fun sendMultipartMessage(context: Context, contact: String, parts: ArrayList<String>, sim: String, sendIntents: ArrayList<PendingIntent>, deliveryIntents: ArrayList<PendingIntent>) {
        runSmsAction(context, sim) { smsManager ->
            smsManager.sendMultipartTextMessage(contact, null, parts, sendIntents, deliveryIntents)
        }
    }

    fun sendTextMessage(context: Context, contact: String, content: String, sim: String, sentIntent: PendingIntent, deliveryIntent: PendingIntent) {
        runSmsAction(context, sim) { smsManager ->
            smsManager.sendTextMessage(contact, null, content, sentIntent, deliveryIntent)
        }
    }

    // Wrapper for the smsManager's sendMultimediaMessage
    fun sendMultimediaMessage(context: Context, pduUri: android.net.Uri, sim: String, sentIntent: PendingIntent) {
        runSmsAction(context, sim) { smsManager ->
            smsManager.sendMultimediaMessage(context, pduUri, null, null, sentIntent)
        }
    }

    private fun runSmsAction(context: Context, sim: String, action: (SmsManager) -> Unit) {
        try {
            action(getSmsManager(context, sim))
        } catch (e: NullPointerException) {
            if (e.isEmergencyNumberBug()) {
                Timber.w(e, "Caught EmergencyNumber NPE, falling back to default SmsManager")
                action(getDefaultSmsManager(context))
            } else {
                throw e
            }
        }
    }

    private fun Throwable.isEmergencyNumberBug(): Boolean {
        return this is NullPointerException && this.message?.contains("EmergencyNumber.getNumber()") == true
    }

    @Suppress("DEPRECATION")
    private fun getDefaultSmsManager(context: Context): SmsManager {
        return if (Build.VERSION.SDK_INT >= 31) {
            context.getSystemService(SmsManager::class.java)
        } else {
            SmsManager.getDefault()
        }
    }

    @Suppress("DEPRECATION")
    @SuppressLint("MissingPermission")
    private fun getSmsManager(context: Context, sim: String = Constants.SIM1): SmsManager {
        val localSubscriptionManager: SubscriptionManager = if (Build.VERSION.SDK_INT < 31) {
            SubscriptionManager.from(context)
        } else {
            context.getSystemService(SubscriptionManager::class.java)
        }

        val infoList = localSubscriptionManager.activeSubscriptionInfoList
        Timber.d("active subscription info size: [${infoList?.size ?: 0}]")

        val slotIndex = when (sim) {
            Constants.SIM1 -> 0
            Constants.SIM2 -> 1
            else -> -1
        }

        var subscriptionId = SubscriptionManager.INVALID_SUBSCRIPTION_ID
        if (slotIndex >= 0) {
            val bySlot = localSubscriptionManager.getActiveSubscriptionInfoForSimSlotIndex(slotIndex)
            if (bySlot != null) {
                subscriptionId = bySlot.subscriptionId
                Timber.d("resolved [$sim] to subscription [$subscriptionId] in slot [$slotIndex]")
            }
        }

        // Fall back to the previous list-order behaviour when the slot lookup
        // is unavailable (for example an eSIM or a single SIM in slot 2).
        if (subscriptionId == SubscriptionManager.INVALID_SUBSCRIPTION_ID &&
            slotIndex >= 0 &&
            slotIndex < (infoList?.size ?: 0)
        ) {
            subscriptionId = infoList!![slotIndex].subscriptionId
            Timber.d("fell back to subscription [$subscriptionId] at list index [$slotIndex] for [$sim]")
        }

        if (subscriptionId == SubscriptionManager.INVALID_SUBSCRIPTION_ID) {
            subscriptionId = SubscriptionManager.getDefaultSmsSubscriptionId()
        }

        if (subscriptionId == SubscriptionManager.INVALID_SUBSCRIPTION_ID) {
            return getDefaultSmsManager(context)
        }

        return if (Build.VERSION.SDK_INT < 31) {
            SmsManager.getSmsManagerForSubscriptionId(subscriptionId)
        } else {
            context.getSystemService(SmsManager::class.java).createForSubscriptionId(subscriptionId)
        }
    }
}
