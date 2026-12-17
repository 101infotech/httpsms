package com.httpsms.voice.telecom

import android.Manifest
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * Returns `call(number, sim)`: asks for the call permission if needed, asks which SIM on a dual-SIM
 * phone (unless one was remembered, or [sim] is given, e.g. calling back on the SIM a call came in on),
 * then places the call. Put the returned composable [content] somewhere in the screen for the dialog.
 */
class Caller(val call: (number: String, sim: String?) -> Unit, val content: @Composable () -> Unit)

@Composable
fun rememberCaller(): Caller {
    val context = LocalContext.current
    var pending by remember { mutableStateOf<Pair<String, String?>?>(null) }
    var picking by remember { mutableStateOf<String?>(null) }

    fun go(number: String, sim: String?) {
        PhoneCalls.place(context, number, sim)?.let { Toast.makeText(context, it, Toast.LENGTH_LONG).show() }
    }

    fun decide(number: String, sim: String?) {
        val choices = PhoneCalls.simChoices(context)
        when {
            sim != null || choices.isEmpty() -> go(number, sim)
            PhoneCalls.rememberedSim(context) != null -> go(number, PhoneCalls.rememberedSim(context))
            else -> picking = number
        }
    }

    val permissions = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { granted ->
        val p = pending
        pending = null
        if (p != null && granted[Manifest.permission.CALL_PHONE] != false && PhoneCalls.canCall(context)) decide(p.first, p.second)
        else if (p != null) Toast.makeText(context, "Allow phone calls to call from here", Toast.LENGTH_LONG).show()
    }

    return remember {
        Caller(
            call = { number, sim ->
                if (!PhoneCalls.canCall(context)) {
                    pending = number to sim
                    permissions.launch(arrayOf(Manifest.permission.CALL_PHONE, Manifest.permission.READ_PHONE_STATE))
                } else decide(number, sim)
            },
            content = {
                picking?.let { number ->
                    SimPickerDialog(
                        choices = PhoneCalls.simChoices(context),
                        onPick = { sim, always ->
                            picking = null
                            if (always) PhoneCalls.rememberSim(context, sim)
                            go(number, sim)
                        },
                        onDismiss = { picking = null },
                    )
                }
            },
        )
    }
}

/** "Call with which SIM?": each SIM with the company it works for. */
@Composable
fun SimPickerDialog(choices: List<PhoneCalls.SimChoice>, onPick: (sim: String, always: Boolean) -> Unit, onDismiss: () -> Unit) {
    var always by remember { mutableStateOf(false) }
    val cs = MaterialTheme.colorScheme
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Call with which SIM?", style = MaterialTheme.typography.titleLarge) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                choices.forEach { c ->
                    Row(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(cs.surfaceVariant)
                            .clickable { onPick(c.sim, always) }.padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(Modifier.size(36.dp).clip(RoundedCornerShape(12.dp)).background(cs.primaryContainer), contentAlignment = Alignment.Center) {
                            Text(c.label.takeLast(1), color = cs.onPrimaryContainer, fontWeight = FontWeight.ExtraBold, fontSize = 16.sp)
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(c.label, style = MaterialTheme.typography.titleMedium, color = cs.onSurface)
                            c.company?.let { Text("For $it", style = MaterialTheme.typography.bodyMedium, color = cs.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis) }
                        }
                    }
                }
                Row(Modifier.fillMaxWidth().clickable { always = !always }, verticalAlignment = Alignment.CenterVertically) {
                    Checkbox(checked = always, onCheckedChange = { always = it })
                    Text("Always use this SIM for calls", style = MaterialTheme.typography.bodyMedium, color = cs.onSurface)
                }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}
