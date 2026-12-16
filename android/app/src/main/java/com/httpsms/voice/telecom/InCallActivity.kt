package com.httpsms.voice.telecom

import android.os.Build
import android.os.Bundle
import android.telecom.Call
import android.telecom.CallAudioState
import android.telecom.VideoProfile
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import com.httpsms.ui.theme.HttpSmsTheme

/**
 * The owner's own calls, while Saubhagya SMS is the default phone app: answer, decline, hang up,
 * speaker. Voice-message calls never show here (they run silently in the background).
 */
class InCallActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O_MR1) {
            setShowWhenLocked(true)
            setTurnScreenOn(true)
        } else {
            @Suppress("DEPRECATION")
            window.addFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED or WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON)
        }
        setContent { HttpSmsTheme { InCallScreen(onDone = { finish() }) } }
    }
}

private fun stateOf(call: Call): Int = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) call.details.state else @Suppress("DEPRECATION") call.state

private fun label(state: Int) = when (state) {
    Call.STATE_RINGING -> "Incoming call"
    Call.STATE_DIALING, Call.STATE_CONNECTING -> "Calling…"
    Call.STATE_ACTIVE -> "On call"
    Call.STATE_HOLDING -> "On hold"
    Call.STATE_DISCONNECTING, Call.STATE_DISCONNECTED -> "Call ended"
    else -> ""
}

@Composable
private fun InCallScreen(onDone: () -> Unit) {
    var tick by remember { mutableIntStateOf(0) }
    var speaker by remember { mutableStateOf(false) }
    DisposableEffect(Unit) {
        val l = { tick++ ; Unit }
        VoiceCallRegistry.addListener(l)
        onDispose { VoiceCallRegistry.removeListener(l) }
    }
    val call = remember(tick) { VoiceCallRegistry.humanCalls().lastOrNull() }
    if (call == null) {
        onDone()
        return
    }
    val state = stateOf(call)
    val number = call.details.handle?.schemeSpecificPart.orEmpty()
    Column(
        modifier = Modifier.fillMaxSize().padding(32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text(label(state), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(8.dp))
        Text(number.ifEmpty { "Unknown number" }, style = MaterialTheme.typography.headlineMedium)
        Spacer(Modifier.height(48.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp)) {
            if (state == Call.STATE_RINGING) {
                Button(onClick = { call.answer(VideoProfile.STATE_AUDIO_ONLY) }, colors = ButtonDefaults.buttonColors(containerColor = Color(0xFF1B7F4B))) { Text("Answer") }
                Button(onClick = { call.reject(false, null) }, colors = ButtonDefaults.buttonColors(containerColor = Color(0xFFB3261E))) { Text("Decline") }
            } else {
                OutlinedButton(onClick = {
                    speaker = !speaker
                    @Suppress("DEPRECATION")
                    VoiceInCallService.instance?.setAudioRoute(if (speaker) CallAudioState.ROUTE_SPEAKER else CallAudioState.ROUTE_WIRED_OR_EARPIECE)
                }) { Text(if (speaker) "Speaker on" else "Speaker") }
                Button(onClick = { call.disconnect() }, colors = ButtonDefaults.buttonColors(containerColor = Color(0xFFB3261E))) { Text("Hang up") }
            }
        }
    }
}
