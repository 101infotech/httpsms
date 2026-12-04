package com.httpsms

import android.content.Context
import timber.log.Timber

/**
 * Keeps the locally stored SIM phone numbers in sync with the dashboard.
 *
 * A phone API key can be shared by several devices, so the server may return
 * the numbers of many phones, each with its own SIM1/SIM2 entry. A returned
 * number is only applied to a slot when the server explicitly renamed that
 * slot's current number, which is signalled by `previous_phone_number`.
 */
object PhoneNumberSync {
    private val simSlots = listOf(Constants.SIM1, Constants.SIM2)

    fun sync(context: Context) {
        if (!Settings.isLoggedIn(context)) {
            Timber.d("skipping phone number sync because the user is not logged in")
            return
        }

        val phones = try {
            HttpSmsApiService.create(context).getMyPhones()
        } catch (exception: Exception) {
            Timber.e(exception, "failed to fetch phone numbers from the server")
            return
        } ?: return

        simSlots.forEach { sim ->
            val local = Settings.getPhoneNumber(context, sim).trim()
            if (local.isEmpty()) {
                Timber.d("skipping $sim phone number sync because the local number is empty")
                return@forEach
            }

            if (phones.any { it.phoneNumber?.trim() == local }) {
                Timber.d("keeping $sim phone number [$local] because it is still valid")
                return@forEach
            }

            val renamed = phones.filter {
                it.sim == sim && it.previousPhoneNumber?.trim() == local
            }
            if (renamed.size != 1) {
                Timber.i("not updating $sim phone number [$local] because [${renamed.size}] phones claim it was renamed")
                return@forEach
            }

            val phoneNumber = renamed.single().phoneNumber?.trim().orEmpty()
            if (phoneNumber.isEmpty()) {
                return@forEach
            }

            Timber.i("updating $sim phone number from [$local] to [$phoneNumber]")
            when (sim) {
                Constants.SIM1 -> Settings.setSIM1PhoneNumber(context, phoneNumber)
                Constants.SIM2 -> Settings.setSIM2PhoneNumber(context, phoneNumber)
            }
        }
    }
}
