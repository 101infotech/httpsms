package com.httpsms.voice

import android.Manifest
import android.app.role.RoleManager
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.provider.Settings as AndroidSettings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material.icons.filled.Info
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.lifecycleScope
import com.httpsms.ui.components.IconTile
import com.httpsms.ui.components.SgCard
import com.httpsms.ui.components.SgRow
import com.httpsms.ui.components.StatusPill
import com.httpsms.ui.theme.HttpSmsTheme
import com.httpsms.voice.shell.PairingService
import com.httpsms.voice.shell.ShellLauncher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Voice calls: the owner records a message on the web; this phone calls customers and plays it.
 * Setup: (1) Saubhagya SMS as the default phone app, (2) a one-time Wireless debugging pairing so
 * the app can play audio into calls without root.
 */
class VoiceActivity : ComponentActivity() {
    private var state by mutableStateOf<VoiceStatus.State?>(null)
    private var busy by mutableStateOf(false)

    private val roleRequest = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { refresh() }
    private val permissionRequest = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { refresh() }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { HttpSmsTheme { Screen() } }
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refresh() {
        lifecycleScope.launch {
            state = withContext(Dispatchers.IO) { VoiceStatus.read(this@VoiceActivity) }
            VoiceStatus.report(this@VoiceActivity)
        }
    }

    private fun requestDialerRole() {
        permissionRequest.launch(arrayOf(Manifest.permission.CALL_PHONE, Manifest.permission.READ_PHONE_STATE))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val roles = getSystemService(RoleManager::class.java)
            roleRequest.launch(roles.createRequestRoleIntent(RoleManager.ROLE_DIALER))
        }
    }

    private fun startPairing() {
        // With Developer options off, Android silently closes the developer settings screen:
        // send the owner to About phone (tap Build number 7 times) instead.
        val devOn = AndroidSettings.Global.getInt(contentResolver, AndroidSettings.Global.DEVELOPMENT_SETTINGS_ENABLED, 0) == 1
        if (!devOn) {
            Toast.makeText(this, "First turn on Developer options: tap Build number 7 times, then come back.", Toast.LENGTH_LONG).show()
            runCatching { startActivity(Intent(AndroidSettings.ACTION_DEVICE_INFO_SETTINGS)) }
            return
        }
        PairingService.start(this)
        runCatching { startActivity(Intent(AndroidSettings.ACTION_APPLICATION_DEVELOPMENT_SETTINGS)) }
    }

    private fun restartAudio() {
        busy = true
        lifecycleScope.launch {
            withContext(Dispatchers.IO) { ShellLauncher.ensureRunning(this@VoiceActivity) }
            busy = false
            refresh()
        }
    }

    @androidx.compose.runtime.Composable
    private fun Screen() {
        val s = state
        Column(
            modifier = Modifier.fillMaxSize().statusBarsPadding().verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            Text("Voice calls", style = MaterialTheme.typography.headlineSmall)
            Text(
                "Record a message in your own voice on the Saubhagya AI website (SMS & Voice → Voice messages). " +
                    "This phone calls your customers and plays it when they answer. Keep the phone plugged in and on Wi-Fi.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (s != null && !s.supported) {
                SgCard { Text("This phone runs Android ${Build.VERSION.RELEASE}. Voice calls need Android 11 or newer.") }
                return
            }
            SgCard(contentPadding = 16.dp) {
                SgRow(
                    title = "1. Default phone app",
                    subtitle = "Lets the app place calls and keep the phone's speaker quiet while the message plays. You can still make and answer normal calls.",
                    leading = { IconTile(Icons.Filled.Call, MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer) },
                    showDivider = true,
                    trailing = { Done(s?.dialer == true) },
                )
                if (s?.dialer != true) Button(onClick = { requestDialerRole() }, modifier = Modifier.fillMaxWidth()) { Text("Make default phone app") }
                SgRow(
                    title = "2. Call audio",
                    subtitle = "One-time setup: Settings → Developer options → Wireless debugging → Pair device with pairing code, then type the code into this app's notification.",
                    leading = { IconTile(Icons.Filled.GraphicEq, MaterialTheme.colorScheme.tertiaryContainer, MaterialTheme.colorScheme.onTertiaryContainer) },
                    trailing = { Done(s?.audio == true) },
                )
                when {
                    s?.paired != true -> Button(onClick = { startPairing() }, modifier = Modifier.fillMaxWidth()) { Text("Set up call audio") }
                    s.audio != true -> OutlinedButton(onClick = { restartAudio() }, enabled = !busy, modifier = Modifier.fillMaxWidth()) { Text(if (busy) "Starting…" else "Start call audio") }
                }
            }
            SgCard(contentPadding = 16.dp) {
                SgRow(
                    title = if (s?.reason == null && s != null) "Ready to call" else "Not ready yet",
                    subtitle = s?.reason ?: "Turn on Voice calls for this phone on the website, then place a test call to yourself.",
                    leading = { IconTile(Icons.Filled.Info, MaterialTheme.colorScheme.secondaryContainer, MaterialTheme.colorScheme.onSecondaryContainer) },
                )
            }
            Text(
                "Developer options: Settings → About phone → tap Build number 7 times. After a restart the phone needs Wi-Fi once to turn call audio back on.",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }

    @androidx.compose.runtime.Composable
    private fun Done(ok: Boolean) {
        if (ok) StatusPill("Done", MaterialTheme.colorScheme.primaryContainer, MaterialTheme.colorScheme.onPrimaryContainer)
        else StatusPill("To do", MaterialTheme.colorScheme.surfaceContainerHighest, MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
