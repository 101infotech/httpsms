package com.httpsms.logs

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.CallMade
import androidx.compose.material.icons.automirrored.filled.CallMissed
import androidx.compose.material.icons.automirrored.filled.CallReceived
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.History
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.httpsms.ui.components.IconTile

val CALL_FILTERS = listOf("All", "Missed", "Incoming", "Outgoing")

fun filterCalls(calls: List<CallEntry>, filter: Int) = when (filter) {
    1 -> calls.filter { it.missed }
    2 -> calls.filter { it.incoming }
    3 -> calls.filter { it.outgoing }
    else -> calls
}

/** Call rows grouped under day headings, each day one card. Add inside a LazyColumn. */
/** [onCall]: call this number on this SIM (null: ask). [showSim]: label each call with its SIM (dual-SIM phones). */
fun LazyListScope.callLogItems(calls: List<CallEntry>, onCall: (String, String?) -> Unit, showSim: Boolean) {
    val days = calls.groupBy { dayKey(it.date) }.values.toList()
    days.forEach { day ->
        item(key = "h" + dayKey(day.first().date)) {
            Text(
                dayHeading(day.first().date).uppercase(),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 4.dp, top = 14.dp, bottom = 8.dp),
            )
        }
        items(day.size, key = { "c" + day[it].id }) { i ->
            val cs = MaterialTheme.colorScheme
            val top = if (i == 0) 20.dp else 0.dp
            val bottom = if (i == day.lastIndex) 20.dp else 0.dp
            Column(Modifier.clip(RoundedCornerShape(topStart = top, topEnd = top, bottomStart = bottom, bottomEnd = bottom)).background(cs.surface)) {
                CallRow(day[i], onCall, showSim)
                if (i < day.lastIndex) HorizontalDivider(color = cs.outlineVariant, modifier = Modifier.padding(start = 68.dp))
            }
        }
    }
}

@Composable
private fun CallRow(c: CallEntry, onCall: (String, String?) -> Unit, showSim: Boolean) {
    val cs = MaterialTheme.colorScheme
    val context = LocalContext.current
    val missedRed = cs.error
    val (icon, kind) = when {
        c.missed -> Icons.AutoMirrored.Filled.CallMissed to "Missed"
        c.outgoing -> Icons.AutoMirrored.Filled.CallMade to "Outgoing"
        else -> Icons.AutoMirrored.Filled.CallReceived to "Incoming"
    }
    // Tap: the keypad with this number, to check or change it. Call icon: call back on the same SIM.
    val dial = {
        context.startActivity(
            Intent(context, com.httpsms.voice.telecom.DialerActivity::class.java)
                .setData(Uri.fromParts("tel", c.number, null))
                .apply { c.sim?.let { putExtra(com.httpsms.voice.telecom.DialerActivity.EXTRA_SIM, it) } }
        )
    }
    Row(Modifier.fillMaxWidth().clickable(enabled = c.number.isNotBlank()) { dial() }.padding(start = 16.dp, end = 8.dp, top = 12.dp, bottom = 12.dp), verticalAlignment = Alignment.CenterVertically) {
        when {
            c.missed -> IconTile(icon, cs.errorContainer, cs.onErrorContainer)
            c.outgoing -> IconTile(icon, cs.tertiaryContainer, cs.onTertiaryContainer)
            else -> IconTile(icon, cs.primaryContainer, cs.onPrimaryContainer)
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(
                c.name?.takeIf { it.isNotBlank() } ?: displayNumber(c.number).ifEmpty { "Private number" },
                style = MaterialTheme.typography.titleMedium,
                color = if (c.missed) missedRed else cs.onSurface,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            val simLabel = if (showSim) c.sim?.let { if (it == "SIM2") "SIM 2" else "SIM 1" } else null
            val parts = listOfNotNull(kind, simLabel, clockTime(c.date), duration(c.durationSec).ifEmpty { null })
            Text(parts.joinToString(" · "), style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant)
        }
        if (c.number.isNotBlank()) IconButton(onClick = { onCall(c.number, c.sim) }) { Icon(Icons.Filled.Call, contentDescription = "Call back", tint = cs.secondary) }
    }
}

@Composable
fun CallLogEmpty(filter: Int) {
    EmptyState(
        Icons.Filled.History,
        if (filter == 0) "No calls yet" else "No ${CALL_FILTERS[filter].lowercase()} calls",
        "Calls this phone makes and receives, including voice-message calls, show up here.",
    )
}

@Composable
fun MissedBadge(count: Int) {
    if (count <= 0) return
    val cs = MaterialTheme.colorScheme
    Box(Modifier.clip(RoundedCornerShape(50)).background(cs.errorContainer).padding(horizontal = 10.dp, vertical = 4.dp)) {
        Text("$count missed today", color = cs.onErrorContainer, fontSize = 12.sp, fontWeight = FontWeight.Bold, maxLines = 1)
    }
}
