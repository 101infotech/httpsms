package com.httpsms

import android.content.Context
import timber.log.Timber

/**
 * Asks the server which company each SIM sends for (each SIM's key belongs to one company) and keeps the
 * names, so the SIM cards can say "Saubhagya Ghar" or "Your Hostel" even when the phone is offline.
 */
object CompanySync {
    fun sync(context: Context) {
        if (!Settings.isLoggedIn(context)) return
        val sims = if (Settings.isDualSIM(context)) listOf(Constants.SIM1, Constants.SIM2) else listOf(Constants.SIM1)
        for (sim in sims) {
            val (phones, code) = try {
                HttpSmsApiService.create(context, sim).getMyPhonesWithStatus()
            } catch (e: Exception) {
                Timber.e(e, "failed to fetch the company for $sim")
                Pair(null, -1)
            }
            val name = phones?.firstOrNull()?.companyName?.trim()
            when {
                !name.isNullOrBlank() -> { Settings.setCompany(context, sim, name); Settings.setCompanyIssue(context, sim, null) }
                code == 401 || code == 403 -> Settings.setCompanyIssue(context, sim, "rejected")
                code == -1 || code >= 500 -> Settings.setCompanyIssue(context, sim, "offline") // keep the last known name
                else -> Settings.setCompanyIssue(context, sim, "unknown")
            }
        }
    }
}
