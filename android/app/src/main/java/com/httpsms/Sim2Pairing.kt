package com.httpsms

import android.content.Context
import android.os.Handler
import android.os.Looper
import timber.log.Timber

/**
 * Pair SIM 2 to a second company (a phone shared by two companies, one per SIM).
 * The code comes from that company's Saubhagya AI → SMS & Voice → Add phone → "SIM 2 only".
 */
object Sim2Pairing {
    fun pair(context: Context, apiKey: String, onDone: (ok: Boolean, message: String) -> Unit) {
        val app = context.applicationContext
        val number = Settings.getSIM2PhoneNumber(app)
        if (number.isBlank()) {
            onDone(false, "This phone has no second SIM number yet. Add SIM 2's number on the SIM cards screen first.")
            return
        }
        if (apiKey == Settings.getApiKeyOrDefault(app)) {
            onDone(false, "That code is for the company SIM 1 already uses. Use the \"SIM 2 only\" code from the other company.")
            return
        }
        val previous = Settings.getSim2ApiKey(app)
        Settings.setSim2ApiKey(app, apiKey)
        register(app, number) { ok, error ->
            if (!ok) Settings.setSim2ApiKey(app, previous)
            Thread { CompanySync.sync(app) }.start()
            onDone(ok, if (ok) "SIM 2 now works for the other company" else "Couldn't pair SIM 2: ${error ?: "check the code and your internet"}")
        }
    }

    /** SIM 2 goes back to the same company as SIM 1. */
    fun unpair(context: Context, onDone: (ok: Boolean, message: String) -> Unit) {
        val app = context.applicationContext
        Settings.setSim2ApiKey(app, null)
        val number = Settings.getSIM2PhoneNumber(app)
        if (number.isBlank()) { onDone(true, "SIM 2 uses the main company again"); return }
        register(app, number) { _, _ ->
            Thread { CompanySync.sync(app) }.start()
            onDone(true, "SIM 2 uses the main company again")
        }
    }

    private fun register(app: Context, number: String, onDone: (Boolean, String?) -> Unit) {
        val main = Handler(Looper.getMainLooper())
        Thread {
            val result = try {
                HttpSmsApiService.create(app, Constants.SIM2).updateFcmToken(number, Constants.SIM2, Settings.getFcmToken(app) ?: "")
            } catch (e: Exception) {
                Timber.e(e)
                Triple(null, e.message, null)
            }
            main.post { onDone(result.first != null, result.second) }
        }.start()
    }
}
