package com.httpsms.voice

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.telecom.PhoneAccountHandle
import android.telecom.TelecomManager
import android.telephony.SubscriptionManager
import androidx.work.Constraints
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import com.httpsms.Settings
import com.httpsms.voice.shell.ShellLauncher
import com.httpsms.voice.telecom.VoiceCallRegistry
import timber.log.Timber
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/**
 * The server pushed {KEY_CALL_ID}: fetch the job, download the recording, make sure the call-audio
 * helper runs, then dial. The InCallService plays the recording when the customer answers and
 * reports how the call ended.
 */
class VoiceCallWorker(appContext: Context, params: WorkerParameters) : Worker(appContext, params) {
    override fun doWork(): Result {
        val callId = inputData.getString(KEY_CALL_ID) ?: return Result.failure()
        if (!Settings.isLoggedIn(applicationContext)) return Result.failure()
        val api = VoiceApi.create(applicationContext)
        val job = api.outstanding(callId) ?: return Result.success() // cancelled or already handled
        VoiceHistory.start(applicationContext, callId, job.to)
        val fail = { reason: String ->
            Timber.w("voice call $callId not placed: $reason")
            api.event(callId, "failed", reason = reason)
            VoiceStatus.report(applicationContext)
            Result.success()
        }

        if (!VoiceStatus.supported()) return fail("Voice calls need Android 11 or newer on the phone")
        if (!VoiceStatus.isDefaultDialer(applicationContext)) return fail("SMS by Saubhagya is not the default phone app on this phone")
        if (applicationContext.checkSelfPermission(Manifest.permission.CALL_PHONE) != PackageManager.PERMISSION_GRANTED) {
            return fail("The app has no permission to make calls")
        }
        if (VoiceCallRegistry.hasActiveCall()) return fail("The phone is already on a call")
        when (val r = ShellLauncher.ensureRunning(applicationContext)) {
            ShellLauncher.Result.Running -> Unit
            ShellLauncher.Result.PairingRequired -> return fail("Call audio is not set up: open Voice calls in the app")
            ShellLauncher.Result.NeedsWifi -> {
                VoiceAudioRestart.schedule(applicationContext)
                return fail("Call audio needs Wi-Fi to start after a restart: connect the phone to Wi-Fi")
            }
            is ShellLauncher.Result.Failed -> {
                VoiceAudioRestart.schedule(applicationContext)
                return fail("Call audio could not start: ${r.reason}")
            }
        }
        val pcm = api.audio(job) ?: return fail("Could not download the recording")

        VoiceCallRegistry.reserve(job, pcm)
        val placed = CountDownLatch(1)
        var error: String? = null
        Handler(Looper.getMainLooper()).post {
            try {
                val telecom = applicationContext.getSystemService(TelecomManager::class.java)
                val extras = Bundle()
                phoneAccountFor(applicationContext, telecom, job.sim)?.let { extras.putParcelable(TelecomManager.EXTRA_PHONE_ACCOUNT_HANDLE, it) }
                telecom.placeCall(Uri.fromParts("tel", job.to, null), extras)
            } catch (e: SecurityException) {
                error = "Call permission denied: ${e.message}"
            } catch (e: Exception) {
                error = "Could not place the call: ${e.message}"
            } finally {
                placed.countDown()
            }
        }
        placed.await(10, TimeUnit.SECONDS)
        error?.let {
            VoiceCallRegistry.cancel(job.id)
            return fail(it)
        }
        api.event(callId, "dialing")
        return Result.success()
    }

    companion object {
        const val KEY_CALL_ID = "KEY_CALL_ID"

        fun enqueue(context: Context, callId: String) {
            val work = OneTimeWorkRequestBuilder<VoiceCallWorker>()
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .setInputData(workDataOf(KEY_CALL_ID to callId))
                .addTag("voice-call")
                .build()
            WorkManager.getInstance(context).enqueueUniqueWork("voice-$callId", ExistingWorkPolicy.KEEP, work)
        }

        /** The SIM the server chose (SIM1/SIM2), as a phone account. Null lets Android pick the default. */
        fun phoneAccountFor(context: Context, telecom: TelecomManager, sim: String): PhoneAccountHandle? = runCatching {
            if (context.checkSelfPermission(Manifest.permission.READ_PHONE_STATE) != PackageManager.PERMISSION_GRANTED) return null
            val accounts = telecom.callCapablePhoneAccounts
            if (accounts.size < 2) return accounts.firstOrNull()
            val slot = if (sim == "SIM2") 1 else 0
            val subId = context.getSystemService(SubscriptionManager::class.java)
                ?.getActiveSubscriptionInfoForSimSlotIndex(slot)?.subscriptionId
            accounts.firstOrNull { it.id == subId?.toString() } ?: accounts.getOrNull(slot)
        }.getOrNull()
    }
}
