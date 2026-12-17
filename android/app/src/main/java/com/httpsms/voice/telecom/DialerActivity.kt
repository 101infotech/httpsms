package com.httpsms.voice.telecom

import android.Manifest
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.Backspace
import androidx.compose.material.icons.filled.Call
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.TextButton
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.style.TextOverflow
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import com.httpsms.ui.theme.BricolageGrotesque
import com.httpsms.ui.theme.HttpSmsTheme

/**
 * The phone's keypad. Also the default phone app's "dial" screen (Android sends dial requests here while
 * SMS by Saubhagya is the default phone app). Typing shows matching contacts; calling asks which SIM on a
 * dual-SIM phone.
 */
class DialerActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val prefill = intent?.data?.takeIf { it.scheme == "tel" }?.schemeSpecificPart.orEmpty()
        val sim = intent?.getStringExtra(EXTRA_SIM)
        setContent { HttpSmsTheme { DialerScreen(prefill, sim, onBack = { finish() }) } }
    }

    companion object {
        /** Call on this SIM (SIM1/SIM2) without asking, e.g. calling back on the SIM a call came in on. */
        const val EXTRA_SIM = "sim"
    }
}

private val KEYS = listOf(
    "1" to "", "2" to "ABC", "3" to "DEF",
    "4" to "GHI", "5" to "JKL", "6" to "MNO",
    "7" to "PQRS", "8" to "TUV", "9" to "WXYZ",
    "*" to "", "0" to "+", "#" to "",
)

/** Number display, matching contacts, 12-key pad (long-press 0 for +), round call button. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun DialerScreen(prefill: String, sim: String?, onBack: () -> Unit) {
    var number by remember { mutableStateOf(prefill) }
    val cs = MaterialTheme.colorScheme
    val context = LocalContext.current
    val caller = rememberCaller()
    var contacts by remember { mutableStateOf<List<PhoneCalls.Contact>>(emptyList()) }
    var contactsAllowed by remember { mutableStateOf(PhoneCalls.canReadContacts(context)) }
    val askContacts = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { contactsAllowed = it }
    LaunchedEffect(contactsAllowed) {
        if (contactsAllowed) contacts = withContext(Dispatchers.IO) { PhoneCalls.contacts(context) }
    }
    val matches = remember(number, contacts) { PhoneCalls.search(contacts, number) }
    val exact = remember(number, contacts) {
        val d = number.filter { it.isDigit() }
        if (d.length < 7) null else contacts.firstOrNull { it.digits.takeLast(10) == d.takeLast(10) }
    }
    val haptics = LocalHapticFeedback.current
    caller.content()

    Column(
        modifier = Modifier.fillMaxSize().background(cs.background).systemBarsPadding().padding(horizontal = 20.dp, vertical = 16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
            Text("Keypad", style = MaterialTheme.typography.titleLarge, color = cs.onBackground)
        }
        // Matching contacts (or a nudge to allow contacts), newest typing first.
        Column(Modifier.fillMaxWidth().weight(1f).padding(top = 8.dp), verticalArrangement = Arrangement.Bottom) {
            if (!contactsAllowed && number.isEmpty()) {
                TextButton(onClick = { askContacts.launch(Manifest.permission.READ_CONTACTS) }, modifier = Modifier.align(Alignment.CenterHorizontally)) {
                    Text("Show contact names while typing")
                }
            }
            matches.filter { it != exact }.forEach { c ->
                Row(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).clickable { number = c.number }.padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(Modifier.size(36.dp).clip(CircleShape).background(cs.primaryContainer), contentAlignment = Alignment.Center) {
                        Text(c.name.take(1).uppercase(), color = cs.onPrimaryContainer, fontWeight = FontWeight.Bold)
                    }
                    Spacer(Modifier.width(12.dp))
                    Column(Modifier.weight(1f)) {
                        Text(c.name, style = MaterialTheme.typography.titleMedium, color = cs.onSurface, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text(c.number, style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant, maxLines = 1)
                    }
                    IconButton(onClick = { caller.call(c.number, sim) }) { Icon(Icons.Filled.Call, contentDescription = "Call ${c.name}", tint = cs.secondary) }
                }
            }
        }
        exact?.let { Text(it.name, style = MaterialTheme.typography.titleMedium, color = cs.primary, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        Text(
            number.ifEmpty { " " },
            fontFamily = BricolageGrotesque, fontWeight = FontWeight.ExtraBold, fontSize = if (number.length > 13) 28.sp else 36.sp,
            letterSpacing = (-0.5).sp, maxLines = 1, color = cs.onBackground,
        )
        Spacer(Modifier.height(20.dp))
        KEYS.chunked(3).forEach { row ->
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                row.forEach { (digit, letters) ->
                    Column(
                        modifier = Modifier
                            .padding(vertical = 5.dp)
                            .size(74.dp)
                            .clip(CircleShape)
                            .background(cs.surface)
                            .combinedClickable(
                                onClick = { haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove); number += digit },
                                onLongClick = { number += if (digit == "0") "+" else digit },
                            ),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Text(digit, fontSize = 28.sp, fontWeight = FontWeight.SemiBold, color = cs.onSurface)
                        if (letters.isNotEmpty()) Text(letters, fontSize = 10.sp, fontWeight = FontWeight.Bold, letterSpacing = 1.sp, color = cs.onSurfaceVariant)
                    }
                }
            }
        }
        Spacer(Modifier.height(16.dp))
        Box(Modifier.fillMaxWidth()) {
            Box(
                modifier = Modifier
                    .align(Alignment.Center)
                    .size(74.dp)
                    .clip(CircleShape)
                    .background(if (number.isNotBlank()) Color(0xFF22C55E) else cs.surfaceVariant)
                    .clickable(enabled = number.isNotBlank()) { caller.call(number, sim) },
                contentAlignment = Alignment.Center,
            ) { Icon(Icons.Filled.Call, contentDescription = "Call", tint = Color.White, modifier = Modifier.size(32.dp)) }
            if (number.isNotEmpty()) {
                Box(
                    modifier = Modifier
                        .align(Alignment.CenterEnd)
                        .padding(end = 12.dp)
                        .size(56.dp)
                        .clip(CircleShape)
                        .combinedClickable(onClick = { number = number.dropLast(1) }, onLongClick = { number = "" }),
                    contentAlignment = Alignment.Center,
                ) { Icon(Icons.AutoMirrored.Filled.Backspace, contentDescription = "Delete", tint = cs.onSurfaceVariant) }
            }
        }
        Spacer(Modifier.height(12.dp))
    }
}
