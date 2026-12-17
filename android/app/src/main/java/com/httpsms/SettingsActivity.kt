package com.httpsms

import android.content.Intent
import android.os.Bundle
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.appcompat.app.AppCompatActivity
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Logout
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.httpsms.ui.settings.SettingsScreen
import com.httpsms.ui.settings.SettingsViewModel
import com.httpsms.ui.theme.HttpSmsTheme
import timber.log.Timber

class SettingsActivity : AppCompatActivity() {
    companion object {
        /** Which tab of the floating tab bar to open: [TAB_SIMS] or [TAB_SETTINGS]. */
        const val EXTRA_TAB = "com.httpsms.extra.TAB"
        const val TAB_SIMS = com.httpsms.ui.main.MainTabs.SIMS
        const val TAB_SETTINGS = com.httpsms.ui.main.MainTabs.SETTINGS
    }

    private val viewModel: SettingsViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        
        viewModel.initialize(this)

        setContent {
            HttpSmsTheme {
                SettingsScreen(
                    viewModel = viewModel,
                    initialTab = intent.getIntExtra(EXTRA_TAB, TAB_SETTINGS),
                    onBackClick = { onBackClicked() },
                    onTabClick = { com.httpsms.ui.main.MainTabs.open(this, it) },
                    onLogoutClick = { onLogoutClick() },
                    onScanSim2 = { scanSim2() },
                    onUnpairSim2 = { Sim2Pairing.unpair(this) { _, msg -> toast(msg); viewModel.initialize(this) } }
                )
                if (confirmLogout) DisconnectDialog()
            }
        }
    }

    private fun onBackClicked() {
        Timber.d("back button clicked")
        redirectToMain()
    }

    private fun redirectToMain() {
        com.httpsms.ui.main.MainTabs.open(this, com.httpsms.ui.main.MainTabs.HOME)
    }

    private var confirmLogout by mutableStateOf(false)

    private fun toast(msg: String) = android.widget.Toast.makeText(this, msg, android.widget.Toast.LENGTH_LONG).show()

    /** SIM 2 for a second company: scan that company's "SIM 2 only" pairing code. */
    private val sim2Scanner = registerForActivityResult(com.journeyapps.barcodescanner.ScanContract()) { result ->
        val pairing = PairingParser.parse(result.contents)
        when {
            result.contents == null -> toast("Scan cancelled")
            pairing?.apiKey == null -> toast("That QR code isn't an SMS by Saubhagya pairing code")
            pairing.sim != null && pairing.sim != Constants.SIM2 -> toast("That code is for SIM 1. In the other company, choose \"SIM 2 only\" when adding the phone.")
            else -> Sim2Pairing.pair(this, pairing.apiKey) { _, msg -> toast(msg); viewModel.initialize(this) }
        }
    }

    private fun scanSim2() {
        val options = com.journeyapps.barcodescanner.ScanOptions()
        options.setPrompt("Scan the other company's SIM 2 code")
        options.setBeepEnabled(true)
        options.setOrientationLocked(false)
        sim2Scanner.launch(options)
    }

    private fun onLogoutClick() {
        Timber.d("logout button clicked")
        confirmLogout = true
    }

    /** Confirmation in the app's own style (fonts, colours, rounded corners). */
    @Composable
    private fun DisconnectDialog() {
        val cs = MaterialTheme.colorScheme
        AlertDialog(
            onDismissRequest = { confirmLogout = false },
            containerColor = cs.surface,
            shape = RoundedCornerShape(28.dp),
            icon = { Icon(Icons.AutoMirrored.Filled.Logout, contentDescription = null, tint = cs.error) },
            title = { Text("Disconnect this phone?", style = MaterialTheme.typography.titleLarge) },
            text = {
                Text(
                    "It stops sending and receiving SMS and voice-message calls for Saubhagya AI. To use it again, pair it with a new code from the website.",
                    style = MaterialTheme.typography.bodyLarge, color = cs.onSurfaceVariant,
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        confirmLogout = false
                        Timber.d("logging out user")
                        viewModel.logout(this) { redirectToLogin() }
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = cs.error, contentColor = cs.onError),
                    shape = RoundedCornerShape(14.dp),
                ) { Text("Disconnect", fontWeight = FontWeight.Bold) }
            },
            dismissButton = {
                TextButton(onClick = { confirmLogout = false }) { Text("Cancel", fontWeight = FontWeight.Bold, color = cs.onSurface) }
            },
        )
    }

    private fun redirectToLogin():Boolean {
        if (Settings.isLoggedIn(this)) {
            return false
        }
        val switchActivityIntent = Intent(this, LoginActivity::class.java)
        startActivity(switchActivityIntent)
        return true
    }
}
