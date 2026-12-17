package com.httpsms.logs

import android.Manifest
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Call
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.Schedule
import androidx.compose.material.icons.filled.Sms
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.lifecycleScope
import com.httpsms.ui.components.FloatingTabBar
import com.httpsms.ui.main.MainTabs
import com.httpsms.ui.main.SgMainTabs
import com.httpsms.ui.theme.HttpSmsTheme
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Messages tab: every SMS conversation on this phone, and a chat view for each. Read-only. */
class MessagesActivity : ComponentActivity() {
    private var threads by mutableStateOf<List<SmsThread>?>(null)
    private var open by mutableStateOf<SmsThread?>(null)
    private var chat by mutableStateOf<List<Sms>>(emptyList())
    private var allowed by mutableStateOf(true)
    private var reload by mutableIntStateOf(0)

    private val askSms = registerForActivityResult(ActivityResultContracts.RequestPermission()) { refresh() }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent { HttpSmsTheme { Screen() } }
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refresh() {
        allowed = PhoneLogs.canReadSms(this)
        lifecycleScope.launch {
            threads = withContext(Dispatchers.IO) { PhoneLogs.threads(this@MessagesActivity) }
            open?.let { t -> chat = withContext(Dispatchers.IO) { PhoneLogs.thread(this@MessagesActivity, t.threadId) } }
            reload++
        }
    }

    private fun openThread(t: SmsThread) {
        open = t
        chat = emptyList()
        lifecycleScope.launch { chat = withContext(Dispatchers.IO) { PhoneLogs.thread(this@MessagesActivity, t.threadId) } }
    }

    @Composable
    private fun Screen() {
        val t = open
        BackHandler(enabled = t != null) { open = null }
        if (t != null) ChatView(t) else ThreadList()
    }

    @Composable
    private fun ThreadList() {
        var query by remember { mutableStateOf("") }
        val cs = MaterialTheme.colorScheme
        val list = threads
        val shown = list?.filter { query.isBlank() || it.address.contains(query.trim(), true) || it.last.body.contains(query.trim(), true) }
        Box(Modifier.fillMaxSize().background(cs.background)) {
            LazyColumn(
                modifier = Modifier.fillMaxSize().statusBarsPadding(),
                contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 120.dp),
                verticalArrangement = Arrangement.spacedBy(0.dp),
            ) {
                item {
                    Row(verticalAlignment = Alignment.Bottom, modifier = Modifier.padding(bottom = 14.dp)) {
                        Text("Messages", style = MaterialTheme.typography.headlineLarge, color = cs.onBackground, modifier = Modifier.weight(1f))
                        if (!list.isNullOrEmpty()) Text("${list.size} chats", style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant, modifier = Modifier.padding(bottom = 6.dp))
                    }
                }
                when {
                    !allowed -> item {
                        PermissionCard(Icons.Filled.Sms, "See your SMS here", "Allow access to SMS to show every conversation on this phone, including what the gateway sent and received.", "Allow access to SMS") { askSms.launch(Manifest.permission.READ_SMS) }
                    }
                    list == null -> item { Text("Loading…", color = cs.onSurfaceVariant) }
                    list.isEmpty() -> item { EmptyState(Icons.Filled.Sms, "No SMS yet", "Messages this phone sends and receives show up here.") }
                    else -> {
                        item { Box(Modifier.padding(bottom = 14.dp)) { SearchBox(query, { query = it }, "Search number or text") } }
                        if (shown.isNullOrEmpty()) item { Text("No chats match \"$query\".", color = cs.onSurfaceVariant, modifier = Modifier.padding(8.dp)) }
                        else items(shown.size, key = { shown[it].threadId }) { i ->
                            // One continuous card: rounded only at the top of the first row and bottom of the last.
                            val top = if (i == 0) 20.dp else 0.dp
                            val bottom = if (i == shown.lastIndex) 20.dp else 0.dp
                            val shape = RoundedCornerShape(topStart = top, topEnd = top, bottomStart = bottom, bottomEnd = bottom)
                            Column(Modifier.clip(shape).background(cs.surface)) {
                                ThreadRow(shown[i]) { openThread(shown[i]) }
                                if (i < shown.lastIndex) HorizontalDivider(color = cs.outlineVariant, modifier = Modifier.padding(start = 72.dp))
                            }
                        }
                    }
                }
            }
            FloatingTabBar(
                tabs = SgMainTabs,
                selectedIndex = MainTabs.MESSAGES,
                onSelect = { if (it != MainTabs.MESSAGES) MainTabs.open(this@MessagesActivity, it) },
                modifier = Modifier.align(Alignment.BottomCenter),
            )
        }
    }

    @Composable
    private fun ThreadRow(t: SmsThread, onClick: () -> Unit) {
        val cs = MaterialTheme.colorScheme
        val unread = t.unread > 0
        Row(Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 16.dp, vertical = 14.dp), verticalAlignment = Alignment.CenterVertically) {
            Avatar(avatarText(null, t.address))
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(displayNumber(t.address).ifEmpty { "Unknown" }, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                    Text(shortTime(t.last.date), fontSize = 12.sp, color = if (unread) cs.secondary else cs.onSurfaceVariant, fontWeight = if (unread) FontWeight.Bold else null)
                }
                Row(verticalAlignment = Alignment.CenterVertically) {
                    val prefix = when {
                        t.last.failed -> "Failed · "
                        !t.last.incoming -> "You: "
                        else -> ""
                    }
                    Text(
                        prefix + t.last.body.replace('\n', ' '),
                        style = MaterialTheme.typography.bodyMedium,
                        color = if (t.last.failed) cs.error else if (unread) cs.onSurface else cs.onSurfaceVariant,
                        fontWeight = if (unread) FontWeight.SemiBold else null,
                        maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f),
                    )
                    if (unread) {
                        Spacer(Modifier.width(8.dp))
                        Box(
                            Modifier.defaultMinSize(minWidth = 22.dp, minHeight = 22.dp).clip(RoundedCornerShape(50)).background(cs.primary).padding(horizontal = 6.dp, vertical = 2.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(if (t.unread > 99) "99+" else "${t.unread}", color = cs.onPrimary, fontSize = 11.sp, fontWeight = FontWeight.ExtraBold, maxLines = 1)
                        }
                    }
                }
            }
        }
    }

    @Composable
    private fun ChatView(t: SmsThread) {
        val cs = MaterialTheme.colorScheme
        val listState = rememberLazyListState()
        LaunchedEffect(chat.size) { if (chat.isNotEmpty()) listState.scrollToItem(chat.size - 1) }
        Column(Modifier.fillMaxSize().background(cs.background).statusBarsPadding()) {
            Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { open = null }) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
                Avatar(avatarText(null, t.address), size = 38.dp)
                Spacer(Modifier.width(10.dp))
                Column(Modifier.weight(1f)) {
                    Text(displayNumber(t.address).ifEmpty { "Unknown" }, style = MaterialTheme.typography.titleMedium)
                    Text(if (t.count == 1) "1 message" else "${t.count} messages", fontSize = 12.sp, color = cs.onSurfaceVariant)
                }
                IconButton(onClick = { startActivity(android.content.Intent(android.content.Intent.ACTION_DIAL, android.net.Uri.fromParts("tel", t.address, null))) }) {
                    Icon(Icons.Filled.Call, contentDescription = "Call", tint = cs.secondary)
                }
            }
            HorizontalDivider(color = cs.outlineVariant)
            LazyColumn(
                state = listState,
                modifier = Modifier.weight(1f).fillMaxWidth(),
                contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                items(chat.size, key = { chat[it].id }) { i ->
                    val m = chat[i]
                    if (i == 0 || dayKey(chat[i - 1].date) != dayKey(m.date)) {
                        Box(Modifier.fillMaxWidth().padding(vertical = 10.dp), contentAlignment = Alignment.Center) {
                            Text(dayHeading(m.date), fontSize = 12.sp, fontWeight = FontWeight.Bold, color = cs.onSurfaceVariant,
                                modifier = Modifier.clip(RoundedCornerShape(50)).background(cs.surfaceVariant).padding(horizontal = 12.dp, vertical = 4.dp))
                        }
                    }
                    Bubble(m)
                }
            }
            Text(
                "Read-only. Reply from Saubhagya AI so the conversation stays in your inbox.",
                fontSize = 12.sp, color = cs.onSurfaceVariant,
                modifier = Modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = 20.dp, vertical = 12.dp),
            )
        }
    }

    @Composable
    private fun Bubble(m: Sms) {
        val cs = MaterialTheme.colorScheme
        val mine = !m.incoming
        val shape = RoundedCornerShape(topStart = 18.dp, topEnd = 18.dp, bottomStart = if (mine) 18.dp else 6.dp, bottomEnd = if (mine) 6.dp else 18.dp)
        Box(Modifier.fillMaxWidth(), contentAlignment = if (mine) Alignment.CenterEnd else Alignment.CenterStart) {
            Column(
                modifier = Modifier.widthIn(max = 300.dp).clip(shape)
                    .background(if (m.failed) cs.errorContainer else if (mine) cs.primary else cs.surface)
                    .padding(horizontal = 14.dp, vertical = 9.dp),
                horizontalAlignment = Alignment.End,
            ) {
                Text(m.body, color = if (m.failed) cs.onErrorContainer else if (mine) cs.onPrimary else cs.onSurface, style = MaterialTheme.typography.bodyLarge)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    val meta = if (m.failed) cs.onErrorContainer else if (mine) cs.onPrimary.copy(alpha = 0.7f) else cs.onSurfaceVariant
                    if (m.failed) Icon(Icons.Filled.ErrorOutline, contentDescription = null, tint = meta, modifier = Modifier.size(12.dp).padding(end = 2.dp))
                    if (m.pending) Icon(Icons.Filled.Schedule, contentDescription = null, tint = meta, modifier = Modifier.size(12.dp).padding(end = 2.dp))
                    Text((if (m.failed) "Not sent · " else if (m.pending) "Sending · " else "") + clockTime(m.date), fontSize = 11.sp, color = meta)
                }
            }
        }
    }
}
