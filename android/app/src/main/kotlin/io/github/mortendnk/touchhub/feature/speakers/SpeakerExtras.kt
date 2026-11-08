package io.github.mortendnk.touchhub.feature.speakers

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Bluetooth
import androidx.compose.material.icons.outlined.BluetoothSearching
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.History
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Speaker
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.ui.SectionCard

/** Bluetooth: only for speakers that have a Bluetooth source (not the ST30 Series I). */
@Composable
fun BluetoothCard(d: Device, vm: SpeakersViewModel) {
    if ("bluetooth" !in d.profile.features.orEmpty()) return
    val settings by vm.speakerSettings.collectAsStateWithLifecycle()
    val bt = settings[d.deviceId]?.bluetooth
    var confirm by remember { mutableStateOf(false) }
    LaunchedEffect(d.deviceId, d.nowPlaying?.source, d.online) { if (d.online) vm.loadSettings(d) }

    SectionCard(title = stringResource(R.string.bluetooth)) {
        Text(
            stringResource(if (bt?.ready == true) R.string.bt_ready else R.string.bt_none),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (d.nowPlaying?.source == "BLUETOOTH" && bt?.ready != true) {
            Text(stringResource(R.string.bt_pairing), modifier = Modifier.padding(top = 8.dp))
        }
        Column(Modifier.padding(top = 8.dp)) {
            Button(onClick = { vm.bluetooth(d, "pair") }, enabled = d.online) {
                Icon(Icons.Outlined.BluetoothSearching, null)
                Text(stringResource(R.string.bt_pair), Modifier.padding(start = 8.dp))
            }
            if (bt?.ready == true) {
                TextButton(onClick = { vm.bluetooth(d, "select") }, enabled = !bt.active) {
                    Icon(Icons.Outlined.Bluetooth, null)
                    Text(stringResource(R.string.bt_select), Modifier.padding(start = 8.dp))
                }
            }
            TextButton(onClick = { confirm = true }, enabled = d.online) {
                Icon(Icons.Outlined.Delete, null)
                Text(stringResource(R.string.bt_clear), Modifier.padding(start = 8.dp))
            }
        }
        bt?.mac?.let { Text("MAC $it", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
    }

    if (confirm) {
        AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text(stringResource(R.string.bt_clear)) },
            text = { Text(stringResource(R.string.bt_clear_confirm)) },
            confirmButton = { TextButton(onClick = { vm.bluetooth(d, "clear"); confirm = false }) { Text(stringResource(R.string.bt_clear)) } },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

/** Clock display, auto-off, AUX name, gong, play everywhere and copying presets. */
@Composable
fun SpeakerSettingsCard(d: Device, vm: SpeakersViewModel, server: Boolean) {
    val all by vm.speakerSettings.collectAsStateWithLifecycle()
    val devices by vm.devices.collectAsStateWithLifecycle()
    val s = all[d.deviceId]
    var aux by remember(s?.auxName) { mutableStateOf(s?.auxName.orEmpty()) }
    var copying by remember { mutableStateOf(false) }
    var handing by remember { mutableStateOf(false) }
    val others = devices.filter { it.deviceId != d.deviceId && it.online }
    LaunchedEffect(d.deviceId, d.online) { if (d.online) vm.loadSettings(d) }

    SectionCard(title = stringResource(R.string.speaker_settings)) {
        s?.clock?.let { c ->
            SwitchRow(stringResource(R.string.clock_display), null, c.enabled) { vm.changeSettings(d, clockEnabled = it) }
            SwitchRow(stringResource(R.string.clock_24h), null, c.format != "12") { vm.changeSettings(d, clockFormat = if (it) "24" else "12") }
            Row(verticalAlignment = Alignment.CenterVertically) {
                c.deviceTime?.let { Text(stringResource(R.string.speaker_time, it), Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium) }
                TextButton(onClick = { vm.changeSettings(d, syncClock = true) }) { Text(stringResource(R.string.clock_sync)) }
            }
        }
        s?.autoOff?.let { on -> SwitchRow(stringResource(R.string.auto_off), stringResource(R.string.auto_off_hint), on) { vm.changeSettings(d, autoOff = it) } }
        if (s?.auxName != null) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 4.dp)) {
                OutlinedTextField(aux, { aux = it.take(32) }, label = { Text(stringResource(R.string.aux_name)) }, singleLine = true, modifier = Modifier.weight(1f))
                TextButton(onClick = { vm.changeSettings(d, auxName = aux.trim()) }, enabled = aux.isNotBlank() && aux != s.auxName) { Text(stringResource(R.string.save)) }
            }
        }
        if (server && s != null) {
            Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(stringResource(R.string.start_volume))
                    Text(stringResource(R.string.start_volume_hint), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                listOf(0, 10, 20).forEach { v ->
                    androidx.compose.material3.FilterChip(
                        selected = s.startVolume == v,
                        onClick = { vm.startVolume(d, v) },
                        label = { Text(if (v == 0) stringResource(R.string.cec_off) else "$v") },
                        modifier = Modifier.padding(start = 4.dp),
                    )
                }
            }
        }
        Column(Modifier.padding(top = 8.dp), verticalArrangement = Arrangement.spacedBy(0.dp)) {
            if (others.isNotEmpty()) {
                TextButton(onClick = { vm.party(d) }, enabled = d.online) {
                    Icon(Icons.Outlined.Speaker, null)
                    Text(stringResource(R.string.party), Modifier.padding(start = 8.dp))
                }
            }
            if (server && others.isNotEmpty() && !d.standby) {
                TextButton(onClick = { handing = true }, enabled = d.online) {
                    Icon(Icons.Outlined.SwapHoriz, null)
                    Text(stringResource(R.string.handoff), Modifier.padding(start = 8.dp))
                }
            }
            if (server && "tts" in d.profile.features.orEmpty()) {
                TextButton(onClick = { vm.chime(d) }, enabled = d.online) {
                    Icon(Icons.Outlined.Notifications, null)
                    Text(stringResource(R.string.chime), Modifier.padding(start = 8.dp))
                }
                TextButton(onClick = { vm.chimeAll() }) {
                    Icon(Icons.Outlined.Notifications, null)
                    Text(stringResource(R.string.chime_all), Modifier.padding(start = 8.dp))
                }
            }
            if (server && others.isNotEmpty() && d.presets.isNotEmpty()) {
                TextButton(onClick = { copying = true }) {
                    Icon(Icons.Outlined.ContentCopy, null)
                    Text(stringResource(R.string.copy_presets), Modifier.padding(start = 8.dp))
                }
            }
        }
    }

    if (handing) {
        AlertDialog(
            onDismissRequest = { handing = false },
            title = { Text(stringResource(R.string.handoff)) },
            text = {
                Column {
                    others.forEach { o ->
                        ListItem(headlineContent = { Text(o.name) }, modifier = Modifier.clickable { vm.handoff(d, o); handing = false })
                    }
                }
            },
            confirmButton = { TextButton(onClick = { handing = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }

    if (copying) {
        var chosen by remember { mutableStateOf(setOf<String>()) }
        AlertDialog(
            onDismissRequest = { copying = false },
            title = { Text(stringResource(R.string.copy_presets)) },
            text = {
                Column {
                    others.forEach { o ->
                        Row(
                            Modifier.fillMaxWidth().clickable { chosen = if (o.deviceId in chosen) chosen - o.deviceId else chosen + o.deviceId }.padding(vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Checkbox(checked = o.deviceId in chosen, onCheckedChange = null)
                            Text(o.name, Modifier.padding(start = 8.dp))
                        }
                    }
                }
            },
            confirmButton = { TextButton(onClick = { vm.copyPresets(d, chosen.toList()); copying = false }, enabled = chosen.isNotEmpty()) { Text(stringResource(R.string.copy_presets)) } },
            dismissButton = { TextButton(onClick = { copying = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@Composable
private fun SwitchRow(label: String, hint: String?, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(label)
            hint?.let { Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
        Switch(checked = checked, onCheckedChange = onChange)
    }
}

/** Recently played (server only: stations play through the stream proxy). */
@Composable
fun RecentsCard(d: Device, vm: SpeakersViewModel) {
    val all by vm.recents.collectAsStateWithLifecycle()
    val items = all[d.deviceId].orEmpty()
    LaunchedEffect(d.deviceId, d.online, d.nowPlaying?.location) { if (d.online) vm.loadRecents(d) }
    if (items.isEmpty()) return

    SectionCard(title = stringResource(R.string.recents)) {
        items.take(8).forEach { it ->
            ListItem(
                leadingContent = { Icon(Icons.Outlined.History, null) },
                headlineContent = { Text(it.name.ifBlank { sourceLabel(it.source, it.sourceAccount) }) },
                supportingContent = {
                    Text(listOfNotNull(sourceLabel(it.source, it.sourceAccount), if (!it.playable) stringResource(R.string.recents_gone) else null).joinToString(" · "))
                },
                modifier = if (it.playable && d.online) Modifier.clickable { vm.playRecent(d, it.index) } else Modifier,
            )
        }
    }
}
