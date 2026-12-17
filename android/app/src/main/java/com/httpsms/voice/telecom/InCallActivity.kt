package com.httpsms.voice.telecom

import android.app.Activity
import android.content.Context
import android.os.Build
import android.os.Bundle
import android.telecom.Call
import android.telecom.CallAudioState
import android.telecom.VideoProfile
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.CallEnd
import androidx.compose.material.icons.filled.Dialpad
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.MicOff
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.SwapCalls
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.view.WindowCompat
import com.httpsms.Settings
import com.httpsms.ui.theme.BricolageGrotesque
import com.httpsms.ui.theme.HttpSmsTheme
import com.httpsms.ui.theme.LocalSgColors
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/**
 * The owner's own calls, while SMS by Saubhagya is the default phone app: answer, decline, hang up, mute,
 * speaker, keypad (tones), hold, and a second call (answer it while the first waits on hold, swap, end).
 * Voice-message calls never show here (they run silently in the background).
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

fun stateOf(call: Call): Int = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) call.details.state else @Suppress("DEPRECATION") call.state

fun numberOf(call: Call): String = call.details.handle?.schemeSpecificPart.orEmpty()

/** The call to show big: a ringing one first, then the live one, then one on hold. */
fun primaryCall(calls: List<Call>): Call? =
    calls.lastOrNull { stateOf(it) == Call.STATE_RINGING }
        ?: calls.lastOrNull { stateOf(it) in setOf(Call.STATE_ACTIVE, Call.STATE_DIALING, Call.STATE_CONNECTING, Call.STATE_SELECT_PHONE_ACCOUNT) }
        ?: calls.lastOrNull()

private fun label(state: Int) = when (state) {
    Call.STATE_RINGING -> "Incoming call"
    Call.STATE_DIALING, Call.STATE_CONNECTING -> "Calling…"
    Call.STATE_ACTIVE -> "On call"
    Call.STATE_HOLDING -> "On hold"
    Call.STATE_DISCONNECTING, Call.STATE_DISCONNECTED -> "Call ended"
    else -> ""
}

/** "SIM 2 · Your Hostel" on a dual-SIM phone; null otherwise. */
fun simLineOf(context: Context, call: Call): String? {
    if (!Settings.isDualSIM(context)) return null
    val sim = PhoneCalls.simOfAccount(context, call.details.accountHandle?.id) ?: return null
    val company = Settings.getCompany(context, sim)
    return listOfNotNull(if (sim == "SIM2") "SIM 2" else "SIM 1", company).joinToString(" · ")
}

private fun canHold(call: Call) =
    call.details.can(Call.Details.CAPABILITY_HOLD) || call.details.can(Call.Details.CAPABILITY_SUPPORT_HOLD)

private val DTMF_KEYS = listOf("1", "2", "3", "4", "5", "6", "7", "8", "9", "*", "0", "#")

@Composable
private fun InCallScreen(onDone: () -> Unit) {
    val context = LocalContext.current
    var tick by remember { mutableIntStateOf(0) }
    var speaker by remember { mutableStateOf(false) }
    var muted by remember { mutableStateOf(false) }
    var keypad by remember { mutableStateOf(false) }
    var tones by remember { mutableStateOf("") }
    DisposableEffect(Unit) {
        val l = { tick++; Unit }
        VoiceCallRegistry.addListener(l)
        onDispose { VoiceCallRegistry.removeListener(l) }
    }
    val calls = remember(tick) { VoiceCallRegistry.humanCalls() }
    val call = remember(tick) { primaryCall(calls) }
    if (call == null) {
        LaunchedEffect(Unit) { onDone() }
        return
    }
    val other = calls.firstOrNull { it !== call }
    val state = stateOf(call)
    val number = numberOf(call)
    var name by remember(number) { mutableStateOf<String?>(null) }
    LaunchedEffect(number) { name = withContext(Dispatchers.IO) { PhoneCalls.nameFor(context, number) } }
    val simLine = remember(call) { simLineOf(context, call) }
    // Call timer: ticks every second while the call is active.
    var now by remember { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(state) {
        while (state == Call.STATE_ACTIVE) { now = System.currentTimeMillis(); delay(1000) }
    }
    val connectedAt = call.details.connectTimeMillis
    val status = if (state == Call.STATE_ACTIVE && connectedAt > 0) {
        val sec = ((now - connectedAt) / 1000).coerceAtLeast(0)
        "%d:%02d".format(sec / 60, sec % 60)
    } else label(state)
    val sg = LocalSgColors.current
    // Forest system bars with light icons (the theme default is cream with dark icons).
    val view = LocalView.current
    SideEffect {
        val window = (view.context as Activity).window
        @Suppress("DEPRECATION")
        window.statusBarColor = sg.hero.toArgb()
        @Suppress("DEPRECATION")
        window.navigationBarColor = sg.hero.toArgb()
        WindowCompat.getInsetsController(window, view).apply {
            isAppearanceLightStatusBars = false
            isAppearanceLightNavigationBars = false
        }
    }
    val faint = Color.White.copy(alpha = 0.14f)

    Column(
        modifier = Modifier.fillMaxSize().background(sg.hero).systemBarsPadding().padding(horizontal = 28.dp, vertical = 28.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        // The other call, waiting on hold (or still live while this one rings).
        if (other != null) OtherCallBar(other, ringingNow = state == Call.STATE_RINGING)
        Spacer(Modifier.height(if (keypad) 8.dp else 28.dp))
        if (!keypad) {
            Box(
                modifier = Modifier.size(96.dp).clip(CircleShape).background(Color.White.copy(alpha = 0.12f)),
                contentAlignment = Alignment.Center,
            ) {
                val initial = name?.firstOrNull()?.uppercase()
                if (initial != null) Text(initial, color = sg.onHero, fontFamily = BricolageGrotesque, fontWeight = FontWeight.ExtraBold, fontSize = 40.sp)
                else Icon(Icons.Filled.Person, contentDescription = null, tint = sg.onHero, modifier = Modifier.size(48.dp))
            }
            Spacer(Modifier.height(20.dp))
        }
        Text(
            name ?: com.httpsms.logs.displayNumber(number).ifEmpty { "Unknown number" },
            color = sg.onHero, fontFamily = BricolageGrotesque, fontWeight = FontWeight.ExtraBold,
            fontSize = 30.sp, letterSpacing = (-0.5).sp, textAlign = TextAlign.Center, maxLines = 2, overflow = TextOverflow.Ellipsis,
        )
        if (name != null) Text(com.httpsms.logs.displayNumber(number), color = sg.onHeroMuted, fontSize = 15.sp, modifier = Modifier.padding(top = 4.dp))
        Spacer(Modifier.height(8.dp))
        Text(status, color = sg.onHeroMuted, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
        simLine?.let { Text(it, color = sg.onHeroMuted, fontSize = 13.sp, modifier = Modifier.padding(top = 4.dp), maxLines = 1, overflow = TextOverflow.Ellipsis) }
        Spacer(Modifier.weight(1f))

        if (state == Call.STATE_RINGING) {
            if (other != null) Text("Answering puts the other call on hold", color = sg.onHeroMuted, fontSize = 13.sp, modifier = Modifier.padding(bottom = 18.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                RoundAction(Icons.Filled.CallEnd, "Decline", Color(0xFFD92D20), Color.White) { call.reject(false, null) }
                RoundAction(Icons.Filled.Call, "Answer", Color(0xFF22C55E), Color.White) {
                    // A live call goes on hold first so both stay connected.
                    if (other != null && stateOf(other) == Call.STATE_ACTIVE && canHold(other)) other.hold()
                    call.answer(VideoProfile.STATE_AUDIO_ONLY)
                }
            }
            return@Column
        }

        if (keypad) {
            Text(tones.ifEmpty { " " }, color = sg.onHero, fontSize = 26.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, modifier = Modifier.padding(bottom = 12.dp))
            DTMF_KEYS.chunked(3).forEach { row ->
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                    row.forEach { k ->
                        Box(
                            Modifier.padding(vertical = 5.dp).size(64.dp).clip(CircleShape).background(faint).clickable {
                                call.playDtmfTone(k[0])
                                call.stopDtmfTone()
                                tones += k
                            },
                            contentAlignment = Alignment.Center,
                        ) { Text(k, color = Color.White, fontSize = 26.sp, fontWeight = FontWeight.SemiBold) }
                    }
                }
            }
            Spacer(Modifier.height(18.dp))
        }

        val onHold = state == Call.STATE_HOLDING
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
            ToggleAction(if (muted) Icons.Filled.MicOff else Icons.Filled.Mic, if (muted) "Muted" else "Mute", muted, sg.hero) {
                muted = !muted
                VoiceInCallService.instance?.setMuted(muted)
            }
            ToggleAction(Icons.Filled.Dialpad, if (keypad) "Hide keypad" else "Keypad", keypad, sg.hero) { keypad = !keypad }
            ToggleAction(Icons.AutoMirrored.Filled.VolumeUp, "Speaker", speaker, sg.hero) {
                speaker = !speaker
                @Suppress("DEPRECATION")
                VoiceInCallService.instance?.setAudioRoute(if (speaker) CallAudioState.ROUTE_SPEAKER else CallAudioState.ROUTE_WIRED_OR_EARPIECE)
            }
        }
        if (!keypad) {
            Spacer(Modifier.height(18.dp))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                if (other != null && stateOf(other) == Call.STATE_HOLDING) {
                    // Two calls: swap which one you're talking to.
                    ToggleAction(Icons.Filled.SwapCalls, "Swap", false, sg.hero) { other.unhold() }
                } else if (onHold || (state == Call.STATE_ACTIVE && canHold(call))) {
                    ToggleAction(if (onHold) Icons.Filled.PlayArrow else Icons.Filled.Pause, if (onHold) "Resume" else "Hold", onHold, sg.hero) {
                        if (onHold) call.unhold() else call.hold()
                    }
                }
            }
        }
        Spacer(Modifier.height(24.dp))
        RoundAction(Icons.Filled.CallEnd, "Hang up", Color(0xFFD92D20), Color.White) { call.disconnect() }
    }
}

/** A slim bar for the second call: who it is, its state, and End. */
@Composable
private fun OtherCallBar(other: Call, ringingNow: Boolean) {
    val context = LocalContext.current
    val number = numberOf(other)
    var name by remember(number) { mutableStateOf<String?>(null) }
    LaunchedEffect(number) { name = withContext(Dispatchers.IO) { PhoneCalls.nameFor(context, number) } }
    val sg = LocalSgColors.current
    val what = if (ringingNow) "On call" else label(stateOf(other))
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(18.dp)).background(Color.White.copy(alpha = 0.12f)).padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            Text(name ?: com.httpsms.logs.displayNumber(number).ifEmpty { "Unknown number" }, color = sg.onHero, fontWeight = FontWeight.Bold, fontSize = 15.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(what, color = sg.onHeroMuted, fontSize = 13.sp)
        }
        Spacer(Modifier.width(8.dp))
        Box(Modifier.clip(RoundedCornerShape(50)).background(Color(0xFFD92D20)).clickable { other.disconnect() }.padding(horizontal = 14.dp, vertical = 6.dp)) {
            Text("End", color = Color.White, fontWeight = FontWeight.Bold, fontSize = 13.sp)
        }
    }
}

/** A small round on/off control (white when on). */
@Composable
private fun ToggleAction(icon: ImageVector, label: String, on: Boolean, hero: Color, onClick: () -> Unit) {
    RoundAction(icon, label, if (on) Color.White else Color.White.copy(alpha = 0.14f), if (on) hero else Color.White, small = true, onClick = onClick)
}

/** Big round call button with a label underneath. */
@Composable
private fun RoundAction(icon: ImageVector, label: String, container: Color, content: Color, small: Boolean = false, onClick: () -> Unit) {
    val size = if (small) 64.dp else 76.dp
    Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.width(92.dp)) {
        Box(
            modifier = Modifier.size(size).clip(CircleShape).background(container).clickable(onClick = onClick),
            contentAlignment = Alignment.Center,
        ) { Icon(icon, contentDescription = label, tint = content, modifier = Modifier.size(if (small) 26.dp else 32.dp)) }
        Spacer(Modifier.height(8.dp))
        Text(label, color = Color.White.copy(alpha = 0.85f), fontSize = 13.sp, fontWeight = FontWeight.SemiBold, maxLines = 1)
    }
}
