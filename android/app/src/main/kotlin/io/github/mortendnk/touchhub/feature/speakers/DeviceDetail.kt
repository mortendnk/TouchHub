package io.github.mortendnk.touchhub.feature.speakers

import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.VolumeOff
import androidx.compose.material.icons.automirrored.outlined.VolumeUp
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Bedtime
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.Remove
import androidx.compose.material.icons.outlined.SkipNext
import androidx.compose.material.icons.outlined.SkipPrevious
import androidx.compose.material.icons.outlined.Star
import androidx.compose.material.icons.outlined.StarOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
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
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.Preset
import io.github.mortendnk.touchhub.model.Range
import io.github.mortendnk.touchhub.ui.SafeSlider
import io.github.mortendnk.touchhub.ui.SectionCard
import io.github.mortendnk.touchhub.ui.StationArt

@Composable
fun DeviceDetail(d: Device, vm: SpeakersViewModel, modifier: Modifier = Modifier) {
    val status by vm.status.collectAsStateWithLifecycle()
    val server = status.serverReachable
    Column(
        modifier.verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        NowPlayingCard(d, vm)
        VolumeCard(d, vm)
        PresetsCard(d, vm, server)
        if (server) RecentsCard(d, vm)
        if (server && d.pro != null) SoundbarCard(d, vm)
        ZoneCard(d, vm, server)
        BluetoothCard(d, vm)
        SpeakerSettingsCard(d, vm, server)
        InfoCard(d, vm)
        Spacer(Modifier.height(24.dp))
    }
}

@Composable
private fun NowPlayingCard(d: Device, vm: SpeakersViewModel) {
    val np = d.nowPlaying
    val standby = np == null || np.standby
    val title = when {
        standby -> stringResource(R.string.standby)
        np!!.source == "PRODUCT" -> sourceLabel(np.source, np.sourceAccount)
        else -> np.station ?: np.itemName ?: np.track ?: sourceLabel(np.source, np.sourceAccount)
    }
    val subtitle = when {
        standby -> d.type
        !np!!.streamTitle.isNullOrBlank() -> np.streamTitle!!
        !np.artist.isNullOrBlank() -> listOfNotNull(np.artist, np.track?.takeIf { it != title }).joinToString(" · ")
        else -> sourceLabel(np.source, np.sourceAccount)
    }
    val art = if (standby) null else np?.artUrl ?: np?.stationId?.let { vm.repo.server()?.baseUrl + "/api/v1/stations/$it/art" }

    SectionCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            StationArt(art, if (standby) d.name else title, 112.dp)
            Column(Modifier.padding(start = 16.dp).weight(1f)) {
                Text(d.name.uppercase(), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(title, style = MaterialTheme.typography.titleLarge, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(subtitle, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
                if (!d.online) Text(stringResource(R.string.offline), color = MaterialTheme.colorScheme.error)
            }
        }
        Row(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            val powerLabel = stringResource(if (standby) R.string.power_on else R.string.power_off)
            if (standby) {
                FilledTonalIconButton(onClick = { vm.power(d, true) }, enabled = d.online, modifier = Modifier.semantics { contentDescription = powerLabel }) {
                    Icon(Icons.Outlined.PowerSettingsNew, contentDescription = null)
                }
            } else {
                FilledIconButton(onClick = { vm.power(d, false) }, enabled = d.online, modifier = Modifier.semantics { contentDescription = powerLabel }) {
                    Icon(Icons.Outlined.PowerSettingsNew, contentDescription = null)
                }
            }
            IconButton(onClick = { vm.key(d, "PREV_TRACK") }, enabled = !standby) { Icon(Icons.Outlined.SkipPrevious, stringResource(R.string.prev)) }
            FilledIconButton(
                onClick = { vm.togglePlay(d) },
                enabled = d.online,
                modifier = Modifier.size(56.dp),
                colors = IconButtonDefaults.filledIconButtonColors(),
            ) {
                val playing = np?.isPlaying == true
                Icon(if (playing) Icons.Outlined.Pause else Icons.Outlined.PlayArrow, stringResource(if (playing) R.string.pause else R.string.play))
            }
            IconButton(onClick = { vm.key(d, "NEXT_TRACK") }, enabled = !standby) { Icon(Icons.Outlined.SkipNext, stringResource(R.string.next)) }
        }
        SourcesRow(d, vm)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SourcesRow(d: Device, vm: SpeakersViewModel) {
    val switchable = d.sources.orEmpty().filter { it.ready && (it.source == "AUX" || it.source == "BLUETOOTH" || it.source == "PRODUCT") }
    if (switchable.isEmpty()) return
    FlowRow(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        switchable.forEach { s ->
            FilterChip(
                selected = d.nowPlaying?.source == s.source && (s.source != "PRODUCT" || d.nowPlaying?.sourceAccount == s.account),
                onClick = { vm.source(d, s.source, s.account) },
                label = { Text(sourceLabel(s.source, s.account)) },
            )
        }
    }
}

@Composable
private fun VolumeCard(d: Device, vm: SpeakersViewModel) {
    val vol = d.volume ?: return
    SectionCard(title = stringResource(R.string.volume)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = { vm.mute(d) }) {
                Icon(
                    if (vol.muted) Icons.AutoMirrored.Outlined.VolumeOff else Icons.AutoMirrored.Outlined.VolumeUp,
                    stringResource(if (vol.muted) R.string.unmute else R.string.mute),
                )
            }
            SafeSlider(vol.level, { vm.volume(d, it) }, stringResource(R.string.volume), Modifier.weight(1f))
            Text("${vol.level}", style = MaterialTheme.typography.titleMedium, modifier = Modifier.width(40.dp).padding(start = 8.dp))
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
            FilledTonalIconButton(onClick = { vm.step(d, -2) }) { Icon(Icons.Outlined.Remove, stringResource(R.string.volume_down)) }
            Spacer(Modifier.width(8.dp))
            FilledTonalIconButton(onClick = { vm.step(d, 2) }) { Icon(Icons.Outlined.Add, stringResource(R.string.volume_up)) }
        }
        val bass = d.bass
        if (bass != null && bass.available && bass.max != bass.min) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.bass), style = MaterialTheme.typography.labelMedium, modifier = Modifier.width(56.dp))
                SafeSlider(bass.level, { vm.bass(d, it) }, stringResource(R.string.bass), Modifier.weight(1f), min = bass.min, max = bass.max)
                Text("${bass.level}", modifier = Modifier.width(40.dp).padding(start = 8.dp))
            }
        }
    }
}

@Composable
private fun PresetsCard(d: Device, vm: SpeakersViewModel, server: Boolean) {
    var menu by remember { mutableStateOf<Int?>(null) }
    SectionCard(title = stringResource(R.string.presets)) {
        for (row in 0 until 3) {
            Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (col in 1..2) {
                    val slot = row * 2 + col
                    PresetTile(slot, d.preset(slot), d, vm, Modifier.weight(1f)) { menu = slot }
                }
            }
        }
    }
    menu?.let { slot -> PresetDialog(d, slot, vm, server) { menu = null } }
}

@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
private fun PresetTile(slot: Int, p: Preset?, d: Device, vm: SpeakersViewModel, modifier: Modifier, onMenu: () -> Unit) {
    val playing = p?.location != null && d.nowPlaying?.location == p.location && d.nowPlaying?.standby == false
    val label = if (p != null) stringResource(R.string.preset_play_a11y, slot, p.name) else stringResource(R.string.preset_empty_a11y, slot)
    Surface(
        modifier = modifier
            .height(72.dp)
            .semantics { contentDescription = label }
            .combinedClickable(onClick = { if (p != null) vm.playPreset(d, slot) else onMenu() }, onLongClick = onMenu),
        shape = MaterialTheme.shapes.medium,
        color = if (playing) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.background,
        border = androidx.compose.foundation.BorderStroke(1.dp, if (playing) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline),
    ) {
        Row(Modifier.padding(8.dp), verticalAlignment = Alignment.CenterVertically) {
            val art = p?.stationId?.let { id -> vm.repo.server()?.let { it.baseUrl + "/api/v1/stations/$id/art" } } ?: p?.station?.imageUrl
            StationArt(art, p?.name ?: "+", 48.dp)
            Column(Modifier.padding(start = 8.dp)) {
                Text("$slot", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(p?.name ?: stringResource(R.string.preset_empty), maxLines = 2, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
private fun PresetDialog(d: Device, slot: Int, vm: SpeakersViewModel, server: Boolean, onDismiss: () -> Unit) {
    val favorites by vm.favorites.collectAsStateWithLifecycle()
    LaunchedEffect(slot) { vm.loadFavorites() }
    val p = d.preset(slot)
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.close)) } },
        title = { Text(stringResource(R.string.preset_n, slot)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Text(p?.name ?: stringResource(R.string.preset_empty), color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (d.nowPlaying?.presetable == true && d.nowPlaying?.standby == false) {
                    TextButton(onClick = { vm.storeNow(d, slot); onDismiss() }) { Text(stringResource(R.string.preset_save_current)) }
                }
                if (p != null && server) {
                    TextButton(onClick = { vm.clearPreset(d, slot); onDismiss() }) { Text(stringResource(R.string.preset_clear)) }
                }
                if (server) {
                    Text(stringResource(R.string.favorites), style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 12.dp))
                    if (favorites.isEmpty()) Text(stringResource(R.string.no_favorites), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    favorites.forEach { st ->
                        ListItem(
                            headlineContent = { Text(st.name) },
                            modifier = Modifier.clickable { vm.storeStation(d, slot, st); onDismiss() },
                        )
                    }
                } else {
                    Text(stringResource(R.string.needs_server_presets), color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 8.dp))
                }
            }
        },
    )
}

@Composable
private fun SoundbarCard(d: Device, vm: SpeakersViewModel) {
    val p = d.pro ?: return
    SectionCard(title = stringResource(R.string.soundbar)) {
        if (p.audioModes?.contains("AUDIO_MODE_DIALOG") == true) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(stringResource(R.string.dialog_mode))
                    Text(stringResource(R.string.dialog_hint), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Switch(checked = p.audioMode == "AUDIO_MODE_DIALOG", onCheckedChange = { vm.dialog(d, it) })
            }
        }
        p.avSyncDelay?.let { delay ->
            Row(Modifier.padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.av_sync), modifier = Modifier.weight(1f))
                FilledTonalIconButton(onClick = { vm.avSync(d, delay - 10) }, enabled = delay > 0) { Icon(Icons.Outlined.Remove, null) }
                Text("$delay", modifier = Modifier.padding(horizontal = 12.dp))
                FilledTonalIconButton(onClick = { vm.avSync(d, delay + 10) }) { Icon(Icons.Outlined.Add, null) }
            }
        }
        RangeRow(stringResource(R.string.bass), p.bass) { vm.tone(d, bass = it) }
        RangeRow(stringResource(R.string.treble), p.treble) { vm.tone(d, treble = it) }
        RangeRow(stringResource(R.string.center), p.centerLevel) { vm.levels(d, center = it) }
        if (p.rearSpeakers == true) RangeRow(stringResource(R.string.rear), p.rearLevel) { vm.levels(d, rear = it) }
        p.cecMode?.let { mode ->
            Text(stringResource(R.string.cec), style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 8.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf("CEC_MODE_ON" to R.string.cec_on, "CEC_MODE_ALTERNATE" to R.string.cec_alternate, "CEC_MODE_OFF" to R.string.cec_off).forEach { (v, label) ->
                    FilterChip(selected = mode == v, onClick = { vm.cec(d, v) }, label = { Text(stringResource(label)) })
                }
            }
        }
    }
}

@Composable
private fun RangeRow(label: String, r: Range?, onCommit: (Int) -> Unit) {
    r ?: return
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(label, style = MaterialTheme.typography.labelMedium, modifier = Modifier.width(64.dp))
        SafeSlider(r.value, onCommit, label, Modifier.weight(1f), min = r.min, max = r.max, step = r.step)
        Text("${r.value}", modifier = Modifier.width(40.dp).padding(start = 8.dp))
    }
}

@Composable
private fun ZoneCard(d: Device, vm: SpeakersViewModel, server: Boolean) {
    val devices by vm.devices.collectAsStateWithLifecycle()
    val others = devices.filter { it.deviceId != d.deviceId && it.online }
    if (others.isEmpty()) return
    val zone = d.zone
    var picking by remember { mutableStateOf(false) }

    SectionCard(title = stringResource(R.string.multiroom)) {
        when (zone?.role) {
            "master" -> {
                Text(stringResource(R.string.zone_master_of, zone.members.mapNotNull { m -> devices.firstOrNull { it.deviceId == m.deviceId }?.name }.joinToString()))
                TextButton(onClick = { vm.dissolveZone(d) }) { Text(stringResource(R.string.zone_dissolve)) }
            }
            "member" -> Text(stringResource(R.string.zone_member_of, devices.firstOrNull { it.deviceId == zone.master }?.name ?: zone.master.orEmpty()))
            else -> {
                if (server) {
                    Text(stringResource(R.string.zone_server_hint), color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                TextButton(onClick = { picking = true }) { Text(stringResource(R.string.zone_add)) }
            }
        }
    }

    if (picking) {
        val chosen = remember { mutableStateOf(setOf<String>()) }
        AlertDialog(
            onDismissRequest = { picking = false },
            title = { Text(stringResource(R.string.zone_add)) },
            text = {
                Column {
                    others.forEach { o ->
                        Row(
                            Modifier.fillMaxWidth().clickable {
                                chosen.value = if (o.deviceId in chosen.value) chosen.value - o.deviceId else chosen.value + o.deviceId
                            }.padding(vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            androidx.compose.material3.Checkbox(checked = o.deviceId in chosen.value, onCheckedChange = null)
                            Text(o.name, Modifier.padding(start = 8.dp))
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { vm.formZone(d, chosen.value.toList()); picking = false }, enabled = chosen.value.isNotEmpty()) {
                    Text(stringResource(R.string.zone_form))
                }
            },
            dismissButton = { TextButton(onClick = { picking = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@Composable
private fun InfoCard(d: Device, vm: SpeakersViewModel) {
    var renaming by remember { mutableStateOf(false) }
    var sleeping by remember { mutableStateOf(false) }
    var info by remember { mutableStateOf(false) }
    val favoriteId by vm.favoriteId.collectAsStateWithLifecycle()
    val net by vm.networkInfo.collectAsStateWithLifecycle()

    SectionCard(title = stringResource(R.string.device)) {
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            TextButton(onClick = { sleeping = true }) { Icon(Icons.Outlined.Bedtime, null); Text(stringResource(R.string.sleep_timer), Modifier.padding(start = 6.dp)) }
            TextButton(onClick = { renaming = true }) { Icon(Icons.Outlined.Edit, null); Text(stringResource(R.string.rename), Modifier.padding(start = 6.dp)) }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            TextButton(onClick = { vm.favorite(d) }) {
                Icon(if (favoriteId == d.deviceId) Icons.Outlined.Star else Icons.Outlined.StarOutline, null)
                Text(stringResource(R.string.favorite_device), Modifier.padding(start = 6.dp))
            }
            TextButton(onClick = { info = !info; if (info) vm.loadNetworkInfo(d) }) {
                Icon(Icons.Outlined.Info, null)
                Text(stringResource(R.string.network_info), Modifier.padding(start = 6.dp))
            }
        }
        if (info) {
            Column(Modifier.padding(top = 4.dp)) {
                InfoLine(stringResource(R.string.model), d.type)
                InfoLine("ID", d.deviceId)
                InfoLine(stringResource(R.string.address), d.host)
                InfoLine(stringResource(R.string.firmware), d.firmware?.substringBefore(' ').orEmpty())
                d.margeState?.let { InfoLine(stringResource(R.string.cloud), it) }
                net.forEach { (k, v) -> InfoLine(k, v) }
            }
        }
    }

    if (renaming) {
        var name by remember { mutableStateOf(d.name) }
        AlertDialog(
            onDismissRequest = { renaming = false },
            title = { Text(stringResource(R.string.rename)) },
            text = { OutlinedTextField(name, { name = it }, singleLine = true) },
            confirmButton = { TextButton(onClick = { vm.rename(d, name.trim()); renaming = false }, enabled = name.isNotBlank()) { Text(stringResource(R.string.save)) } },
            dismissButton = { TextButton(onClick = { renaming = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }

    if (sleeping) {
        AlertDialog(
            onDismissRequest = { sleeping = false },
            title = { Text(stringResource(R.string.sleep_timer)) },
            text = {
                Column {
                    listOf(15, 30, 45, 60, 90).forEach { m ->
                        ListItem(headlineContent = { Text(androidx.compose.ui.res.pluralStringResource(R.plurals.minutes, m, m)) }, modifier = Modifier.clickable { vm.sleep(d, m); sleeping = false })
                    }
                }
            },
            confirmButton = { TextButton(onClick = { sleeping = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@Composable
private fun InfoLine(label: String, value: String) {
    Row(Modifier.fillMaxWidth().padding(vertical = 2.dp)) {
        Text(label, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.width(110.dp), style = MaterialTheme.typography.bodyMedium)
        Text(value, style = MaterialTheme.typography.bodyMedium)
    }
}
