package com.httpsms.ui.main

import android.app.Activity
import android.content.Intent
import com.httpsms.MainActivity
import com.httpsms.SettingsActivity
import com.httpsms.logs.MessagesActivity
import com.httpsms.voice.VoiceActivity

/**
 * The floating tab bar spans four activities: Home (MainActivity), Messages (MessagesActivity),
 * Calls (VoiceActivity: call log and voice-message setup), SIMs and Settings (SettingsActivity). Home stays at the bottom of the stack;
 * switching tabs replaces the screen above it without an animation, so it feels like tabs.
 */
object MainTabs {
    const val HOME = 0
    const val MESSAGES = 1
    const val CALLS = 2
    const val SIMS = 3
    const val SETTINGS = 4

    fun open(from: Activity, tab: Int) {
        val intent = when (tab) {
            HOME -> Intent(from, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            MESSAGES -> Intent(from, MessagesActivity::class.java)
            CALLS -> Intent(from, VoiceActivity::class.java)
            else -> Intent(from, SettingsActivity::class.java).putExtra(SettingsActivity.EXTRA_TAB, tab)
        }
        from.startActivity(intent)
        if (from !is MainActivity) from.finish()
        @Suppress("DEPRECATION")
        from.overridePendingTransition(0, 0)
    }
}
