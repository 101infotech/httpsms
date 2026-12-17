package com.httpsms.voice

import android.Manifest
import android.app.role.RoleManager
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.Build
import android.os.Bundle
import android.provider.Settings as AndroidSettings
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.filled.History
import androidx.compose.runtime.mutableIntStateOf
import com.httpsms.logs.CALL_FILTERS
import com.httpsms.logs.CallEntry
import com.httpsms.logs.CallLogEmpty
import com.httpsms.logs.FilterChips
import com.httpsms.logs.MissedBadge
import com.httpsms.logs.PermissionCard
import com.httpsms.logs.PhoneLogs
import com.httpsms.logs.SgSegmented
import com.httpsms.logs.callLogItems
import com.httpsms.logs.filterCalls
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.material.icons.filled.BatteryChargingFull
import androidx.compose.material.icons.filled.Wifi
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.ui.graphics.StrokeCap
import com.httpsms.logs.Avatar
import com.httpsms.logs.avatarText
import com.httpsms.logs.displayNumber
import com.httpsms.logs.duration
import com.httpsms.logs.shortTime
import com.httpsms.ui.components.StatusPill
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material.icons.filled.PhoneForwarded
import androidx.compose.material.icons.filled.RecordVoiceOver
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.material.icons.filled.Dialpad
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import com.httpsms.ui.components.FloatingTabBar
import com.httpsms.ui.components.GroupLabel
import com.httpsms.ui.main.MainTabs
import com.httpsms.ui.main.SgMainTabs
import com.httpsms.ui.theme.BricolageGrotesque
import com.httpsms.ui.theme.LocalSgColors
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.GraphicEq
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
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
import com.httpsms.ui.theme.HttpSmsTheme
import com.httpsms.voice.shell.PairingService
import com.httpsms.voice.shell.ShellLauncher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Voice calls: the owner records a message on the web; this phone calls customers and plays it.
 * Setup: (1) SMS by Saubhagya as the default phone app, (2) a one-time Wireless debugging pairing so
 * the app can play audio into calls without root.
 */
class VoiceActivity : ComponentActivity() {
    private var state by mutableStateOf<VoiceStatus.State?>(null)
    private var busy by mutableStateOf(false)
    private var calls by mutableStateOf<List<CallEntry>?>(null)
    private var callsAllowed by mutableStateOf(true)
    /** 0 = call log, 1 = voice messages setup. */
    private var section by mutableIntStateOf(0)
    private var filter by mutableIntStateOf(0)
    private var history by mutableStateOf<List<VoiceHistory.Entry>>(emptyList())
    private var onWifi by mutableStateOf(false)
    private var charging by mutableStateOf(false)

    private val askCallLog = registerForActivityResult(ActivityResultContracts.RequestPermission()) { refresh() }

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
        callsAllowed = PhoneLogs.canReadCalls(this)
        val cm = getSystemService(ConnectivityManager::class.java)
        onWifi = cm?.getNetworkCapabilities(cm.activeNetwork)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
        charging = getSystemService(BatteryManager::class.java)?.isCharging == true
        lifecycleScope.launch { history = withContext(Dispatchers.IO) { VoiceHistory.all(this@VoiceActivity) } }
        lifecycleScope.launch { calls = withContext(Dispatchers.IO) { PhoneLogs.calls(this@VoiceActivity) } }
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

    @Composable
    private fun Header() {
        val s = state
        val missedToday = calls?.count { it.missed && android.text.format.DateUtils.isToday(it.date) } ?: 0
        Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Calls", style = MaterialTheme.typography.headlineLarge, color = MaterialTheme.colorScheme.onBackground, modifier = Modifier.weight(1f))
                MissedBadge(missedToday)
            }
            SgSegmented(
                listOf("Call log", "Voice messages"),
                section, { section = it },
            )
        }
    }

    @Composable
    private fun Screen() {
        Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
            if (section == 0) CallLogSection() else VoiceSection()
            // The keypad, like any phone app's call screen.
            if (section == 0) Box(
                Modifier.align(Alignment.BottomEnd).padding(end = 24.dp, bottom = 112.dp).size(64.dp)
                    .clip(RoundedCornerShape(22.dp)).background(Color(0xFF22C55E))
                    .clickable { startActivity(Intent(this@VoiceActivity, com.httpsms.voice.telecom.DialerActivity::class.java)) },
                contentAlignment = Alignment.Center,
            ) { Icon(Icons.Filled.Dialpad, contentDescription = "Keypad", tint = Color.White, modifier = Modifier.size(28.dp)) }
            FloatingTabBar(
                tabs = SgMainTabs,
                selectedIndex = MainTabs.CALLS,
                onSelect = { if (it != MainTabs.CALLS) MainTabs.open(this@VoiceActivity, it) },
                modifier = Modifier.align(Alignment.BottomCenter),
            )
        }
    }

    @Composable
    private fun CallLogSection() {
        val caller = com.httpsms.voice.telecom.rememberCaller()
        caller.content()
        val dualSim = remember { com.httpsms.Settings.isDualSIM(this) }
        val list = calls
        val shown = list?.let { filterCalls(it, filter) }
        LazyColumn(
            modifier = Modifier.fillMaxSize().statusBarsPadding(),
            contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 120.dp),
        ) {
            item { Header() }
            val s = state
            if (s != null && s.supported && s.reason != null) item {
                // Nudge towards voice-message setup without leaving the call log.
                Row(
                    modifier = Modifier.padding(top = 14.dp).fillMaxWidth().clip(RoundedCornerShape(16.dp))
                        .background(MaterialTheme.colorScheme.tertiaryContainer).clickable { section = 1 }
                        .padding(horizontal = 14.dp, vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Filled.GraphicEq, contentDescription = null, tint = MaterialTheme.colorScheme.onTertiaryContainer, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(10.dp))
                    Text("Voice messages need setup on this phone", color = MaterialTheme.colorScheme.onTertiaryContainer, fontWeight = FontWeight.Bold, fontSize = 14.sp, modifier = Modifier.weight(1f))
                    Text("Set up", color = MaterialTheme.colorScheme.onTertiaryContainer, fontWeight = FontWeight.ExtraBold, fontSize = 14.sp)
                }
            }
            when {
                !callsAllowed -> item {
                    Box(Modifier.padding(top = 18.dp)) {
                        PermissionCard(Icons.Filled.History, "See your call history", "Allow access to the call log to list every call on this phone, including voice-message calls.", "Allow access to calls") { askCallLog.launch(Manifest.permission.READ_CALL_LOG) }
                    }
                }
                list == null -> item { Text("Loading…", color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 18.dp)) }
                else -> {
                    item { Box(Modifier.padding(top = 14.dp)) { FilterChips(CALL_FILTERS, filter) { filter = it } } }
                    if (shown.isNullOrEmpty()) item { CallLogEmpty(filter) } else callLogItems(shown, caller.call, dualSim)
                }
            }
        }
    }

    @Composable
    private fun VoiceSection() {
        val s = state
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 20.dp)
                .padding(top = 10.dp, bottom = 120.dp),
            verticalArrangement = Arrangement.spacedBy(18.dp),
        ) {
            Header()
            StatusCard(s)
            if (s == null || s.supported) Checklist(s)
            RecentCalls()
            HowItWorks()
        }
    }

    /** Compact hero: progress ring (or tick), one-line state, one-line next step. */
    @Composable
    private fun StatusCard(s: VoiceStatus.State?) {
        val sg = LocalSgColors.current
        val done = listOf(s?.dialer == true, s?.audio == true).count { it }
        val ready = s != null && s.supported && s.reason == null
        val title = when {
            s == null -> "Checking this phone…"
            !s.supported -> "Not supported"
            ready -> "Ready to call"
            done == 1 -> "Almost ready"
            else -> "Not set up yet"
        }
        val body = when {
            s == null -> ""
            !s.supported -> "Voice calls need Android 11 or newer. This phone runs Android ${Build.VERSION.RELEASE}."
            ready -> "Send a voice message from Saubhagya AI and this phone places the calls."
            else -> s.reason ?: ""
        }
        Row(
            modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(28.dp)).background(sg.hero).padding(20.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.size(64.dp), contentAlignment = Alignment.Center) {
                if (ready) {
                    Box(Modifier.size(64.dp).clip(CircleShape).background(sg.gold), contentAlignment = Alignment.Center) {
                        Icon(Icons.Filled.Check, contentDescription = null, tint = sg.onGold, modifier = Modifier.size(34.dp))
                    }
                } else {
                    CircularProgressIndicator(
                        progress = { if (s?.supported == false) 0f else done / 2f },
                        modifier = Modifier.size(64.dp),
                        color = sg.gold,
                        trackColor = Color.White.copy(alpha = 0.16f),
                        strokeWidth = 6.dp,
                        strokeCap = StrokeCap.Round,
                    )
                    Text(if (s?.supported == false) "—" else "$done/2", color = sg.onHero, fontWeight = FontWeight.ExtraBold, fontSize = 17.sp)
                }
            }
            Spacer(Modifier.width(16.dp))
            Column(Modifier.weight(1f)) {
                Text(title, color = sg.onHero, fontFamily = BricolageGrotesque, fontWeight = FontWeight.ExtraBold, fontSize = 22.sp, letterSpacing = (-0.3).sp)
                if (body.isNotEmpty()) {
                    Spacer(Modifier.height(2.dp))
                    Text(body, color = sg.onHeroMuted, fontSize = 14.sp, lineHeight = 19.sp)
                }
            }
        }
    }

    /** Required steps first, then the two things that keep calls reliable. Each row carries its own fix. */
    @Composable
    private fun Checklist(s: VoiceStatus.State?) {
        val cs = MaterialTheme.colorScheme
        Column {
            GroupLabel("Phone checks")
            SgCard(contentPadding = 0.dp) {
                Column(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                    CheckRow(
                        icon = Icons.Filled.Call,
                        title = "Default phone app",
                        detail = if (s?.dialer == true) "SMS by Saubhagya places the calls" else "Needed to place calls and keep the speaker quiet. Normal calls still work.",
                        level = if (s?.dialer == true) Level.OK else Level.TODO,
                        action = if (s != null && !s.dialer) "Set" else null,
                        onAction = { requestDialerRole() },
                        divider = true,
                    )
                    CheckRow(
                        icon = Icons.Filled.GraphicEq,
                        title = "Call audio",
                        detail = when {
                            s?.audio == true -> "Running · plays your recording into calls"
                            s?.paired == true -> "Paired but stopped. It starts on Wi-Fi."
                            else -> "One-time pairing through Wireless debugging"
                        },
                        level = when {
                            s?.audio == true -> Level.OK
                            s?.paired == true -> Level.WARN
                            else -> Level.TODO
                        },
                        action = when {
                            s == null || s.audio -> null
                            s.paired -> if (busy) "Starting…" else "Start"
                            else -> "Set up"
                        },
                        actionEnabled = !busy,
                        onAction = { if (s?.paired == true) restartAudio() else startPairing() },
                        divider = true,
                        help = if (s != null && !s.paired) "In Developer options → Wireless debugging, tap Pair device with pairing code, then type the code into this app's notification. No Developer options? Settings → About phone → tap Build number 7 times." else null,
                    )
                    CheckRow(
                        icon = Icons.Filled.Wifi,
                        title = "Wi-Fi",
                        detail = if (onWifi) "Connected" else "Not on Wi-Fi. Call audio needs it after a restart.",
                        level = if (onWifi) Level.OK else Level.WARN,
                        action = if (onWifi) null else "Open",
                        onAction = { runCatching { startActivity(Intent(AndroidSettings.ACTION_WIFI_SETTINGS)) } },
                        divider = true,
                    )
                    CheckRow(
                        icon = Icons.Filled.BatteryChargingFull,
                        title = "Charging",
                        detail = if (charging) "Plugged in" else "Keep the phone plugged in while it sends calls",
                        level = if (charging) Level.OK else Level.WARN,
                    )
                }
            }
            Text(
                "Also turn on Voice calls for this phone on the website (SMS & calls → Phones).",
                style = MaterialTheme.typography.bodySmall, color = cs.onSurfaceVariant,
                modifier = Modifier.padding(start = 4.dp, top = 8.dp),
            )
        }
    }

    private enum class Level { OK, WARN, TODO }

    @Composable
    private fun CheckRow(
        icon: ImageVector,
        title: String,
        detail: String,
        level: Level,
        action: String? = null,
        actionEnabled: Boolean = true,
        onAction: () -> Unit = {},
        divider: Boolean = false,
        help: String? = null,
    ) {
        val cs = MaterialTheme.colorScheme
        val (bg, fg) = when (level) {
            Level.OK -> cs.primaryContainer to cs.onPrimaryContainer
            Level.WARN -> cs.tertiaryContainer to cs.onTertiaryContainer
            Level.TODO -> cs.surfaceVariant to cs.onSurfaceVariant
        }
        Column(Modifier.padding(vertical = 12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(Modifier.size(40.dp)) {
                    IconTile(icon, bg, fg)
                    if (level == Level.OK) {
                        Box(
                            Modifier.align(Alignment.BottomEnd).size(16.dp).clip(CircleShape).background(cs.surface).padding(2.dp)
                                .clip(CircleShape).background(cs.secondary),
                            contentAlignment = Alignment.Center,
                        ) { Icon(Icons.Filled.Check, contentDescription = "Done", tint = cs.onSecondary, modifier = Modifier.size(9.dp)) }
                    }
                }
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    Text(title, style = MaterialTheme.typography.titleMedium)
                    Text(detail, style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant)
                }
                if (action != null) {
                    Spacer(Modifier.width(10.dp))
                    Button(
                        onClick = onAction, enabled = actionEnabled, shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 6.dp), modifier = Modifier.height(36.dp),
                    ) { Text(action, fontSize = 13.sp, fontWeight = FontWeight.Bold) }
                }
            }
            if (help != null) {
                Spacer(Modifier.height(10.dp))
                Text(
                    help, style = MaterialTheme.typography.bodySmall, color = cs.onSurfaceVariant,
                    modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(cs.surfaceVariant).padding(12.dp),
                )
            }
        }
        if (divider) HorizontalDivider(color = cs.outlineVariant)
    }

    /** The last voice-message calls this phone placed, from [VoiceHistory]. */
    @Composable
    private fun RecentCalls() {
        val cs = MaterialTheme.colorScheme
        val list = history
        Column {
            Row(verticalAlignment = Alignment.CenterVertically) {
                GroupLabel("Recent voice-message calls", Modifier.weight(1f))
                if (list.isNotEmpty()) {
                    val played = list.count { it.outcome == VoiceHistory.Outcome.PLAYED }
                    Text("$played of ${list.size} heard", style = MaterialTheme.typography.bodySmall, color = cs.onSurfaceVariant, modifier = Modifier.padding(bottom = 8.dp, end = 4.dp))
                }
            }
            SgCard(contentPadding = 0.dp) {
                if (list.isEmpty()) {
                    Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
                        IconTile(Icons.Filled.RecordVoiceOver, cs.primaryContainer, cs.onPrimaryContainer)
                        Spacer(Modifier.width(12.dp))
                        Column {
                            Text("No voice-message calls yet", style = MaterialTheme.typography.titleMedium)
                            Text("Send one from Saubhagya AI → Outreach → Voice messages.", style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant)
                        }
                    }
                } else {
                    Column(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                        list.take(8).forEachIndexed { i, e ->
                            Row(Modifier.padding(vertical = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                                Avatar(avatarText(null, e.number), size = 40.dp)
                                Spacer(Modifier.width(12.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(displayNumber(e.number).ifEmpty { "Unknown number" }, style = MaterialTheme.typography.titleMedium, maxLines = 1)
                                    Text(
                                        if (e.outcome == VoiceHistory.Outcome.FAILED && e.reason != null) e.reason else shortTime(e.at),
                                        style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant, maxLines = 2,
                                    )
                                }
                                Spacer(Modifier.width(8.dp))
                                OutcomePill(e)
                            }
                            if (i < minOf(list.size, 8) - 1) HorizontalDivider(color = cs.outlineVariant, modifier = Modifier.padding(start = 52.dp))
                        }
                    }
                }
            }
        }
    }

    @Composable
    private fun OutcomePill(e: VoiceHistory.Entry) {
        val cs = MaterialTheme.colorScheme
        when (e.outcome) {
            VoiceHistory.Outcome.PLAYED -> StatusPill("Heard ${duration(e.playedMs / 1000).ifEmpty { "<1s" }}", cs.primaryContainer, cs.onPrimaryContainer)
            VoiceHistory.Outcome.NO_ANSWER -> StatusPill("No answer", cs.tertiaryContainer, cs.onTertiaryContainer)
            VoiceHistory.Outcome.FAILED -> StatusPill("Failed", cs.errorContainer, cs.onErrorContainer)
            VoiceHistory.Outcome.CALLING -> StatusPill("Calling…", cs.surfaceVariant, cs.onSurfaceVariant)
        }
    }

    /** Three numbered tiles in a row. */
    @Composable
    private fun HowItWorks() {
        val cs = MaterialTheme.colorScheme
        Column {
            GroupLabel("How it works")
            Row(Modifier.height(IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                listOf(
                    Triple(Icons.Filled.Mic, "Record", "On the website: Outreach → Voice messages"),
                    Triple(Icons.Filled.PhoneForwarded, "Call", "This phone calls each customer"),
                    Triple(Icons.Filled.RecordVoiceOver, "Play", "They hear your voice; results go to the website"),
                ).forEachIndexed { i, (icon, title, body) ->
                    Column(
                        Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(20.dp)).background(cs.surface)
                            .border(1.dp, cs.outlineVariant, RoundedCornerShape(20.dp)).padding(12.dp),
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(icon, contentDescription = null, tint = cs.secondary, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.weight(1f))
                            Text("${i + 1}", fontWeight = FontWeight.ExtraBold, color = cs.onSurfaceVariant, fontSize = 13.sp)
                        }
                        Spacer(Modifier.height(8.dp))
                        Text(title, style = MaterialTheme.typography.titleSmall)
                        Text(body, fontSize = 12.sp, lineHeight = 16.sp, color = cs.onSurfaceVariant)
                    }
                }
            }
        }
    }
}
