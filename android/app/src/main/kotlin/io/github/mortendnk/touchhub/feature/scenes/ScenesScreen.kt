package io.github.mortendnk.touchhub.feature.scenes

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.VolumeOff
import androidx.compose.material.icons.automirrored.outlined.VolumeUp
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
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
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Group
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.Timer
import io.github.mortendnk.touchhub.network.LevelRequest
import io.github.mortendnk.touchhub.ui.SafeSlider
import io.github.mortendnk.touchhub.ui.SectionCard
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltViewModel
class ScenesViewModel @Inject constructor(val repo: SpeakerRepository, private val messages: Messages) : ViewModel() {
    val status = repo.status
    val devices = repo.devices
    val groups = MutableStateFlow<List<Group>>(emptyList())
    val timers = MutableStateFlow<List<Timer>>(emptyList())

    fun load() = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch
        groups.value = runCatching { api.groups() }.getOrDefault(emptyList())
        timers.value = runCatching { api.timers() }.getOrDefault(emptyList())
    }

    private fun api() = repo.server()?.api ?: error(SpeakerRepository.NO_SERVER)

    fun volume(d: Device, level: Int) = messages.run { repo.setVolume(d.deviceId, level) }
    fun mute(d: Device) = messages.run { repo.setMute(d.deviceId, !(d.volume?.muted ?: false)) }

    // Levels when a move of "All" started, so clamping at 0 or 100 does not
    // eat the gaps while the slider is in use.
    private var base: Map<String, Int> = emptyMap()
    private var baseAt = 0L

    /** Moves every speaker by the same amount: the gaps set by hand stay. */
    fun moveAll(list: List<Device>, level: Int) {
        val now = System.currentTimeMillis()
        if (now - baseAt > 2_000) base = list.associate { it.deviceId to (it.volume?.level ?: 0) }
        baseAt = now
        val from = base.values.maxOrNull() ?: return
        list.forEach { d ->
            val start = base[d.deviceId] ?: d.volume?.level ?: return@forEach
            val next = (start + level - from).coerceIn(0, 100)
            if (next != d.volume?.level) volume(d, next)
        }
    }

    fun apply(g: Group) = messages.run { api().applyGroup(g.id); load() }
    fun dissolve(g: Group) = messages.run { api().dissolveGroup(g.id); load() }
    fun deleteGroup(g: Group) = messages.run { api().deleteGroup(g.id); load() }
    fun groupVolume(g: Group, level: Int) = messages.run { api().groupVolume(g.id, LevelRequest(level)) }

    fun createGroup(name: String, master: String, members: List<String>) = messages.run {
        api().createGroup(Group(name = name, masterId = master, members = members, persistent = true))
        load()
    }

    /** Alarm: plays a preset at a time of day (server timers). */
    fun createAlarm(deviceId: String, time: String, days: List<Int>, preset: Int, volume: Int) = messages.run {
        api().createTimer(Timer(kind = "alarm", deviceId = deviceId, time = time, days = days, preset = preset, volume = volume, fade = 5))
        load()
    }

    fun deleteTimer(t: Timer) = messages.run { api().deleteTimer(t.id); load() }
}

@Composable
fun ScenesScreen(vm: ScenesViewModel = hiltViewModel()) {
    val status by vm.status.collectAsStateWithLifecycle()
    val groups by vm.groups.collectAsStateWithLifecycle()
    val timers by vm.timers.collectAsStateWithLifecycle()
    val devices by vm.devices.collectAsStateWithLifecycle()
    var newGroup by remember { mutableStateOf(false) }
    var newAlarm by remember { mutableStateOf(false) }

    LaunchedEffect(status.serverReachable) { vm.load() }

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        VolumesCard(devices.filter { it.online && it.volume != null }, vm)

        if (!status.serverReachable) {
            Text(stringResource(R.string.needs_server_scenes), color = MaterialTheme.colorScheme.onSurfaceVariant)
            return@Column
        }

        SectionCard(title = stringResource(R.string.groups), action = {
            if (devices.size >= 2) TextButton(onClick = { newGroup = true }) { Text(stringResource(R.string.new_group)) }
        }) {
            if (groups.isEmpty()) Text(stringResource(R.string.no_groups), color = MaterialTheme.colorScheme.onSurfaceVariant)
            groups.forEach { g ->
                val name = { id: String -> devices.firstOrNull { it.deviceId == id }?.name ?: id }
                Column(Modifier.fillMaxWidth().padding(vertical = 6.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(g.name, style = MaterialTheme.typography.bodyLarge)
                            Text("${name(g.masterId)} + ${g.members.joinToString { name(it) }}", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        IconButton(onClick = { vm.deleteGroup(g) }) { Icon(Icons.Outlined.Delete, stringResource(R.string.delete)) }
                    }
                    if (g.formed) {
                        val master = devices.firstOrNull { it.deviceId == g.masterId }
                        SafeSlider(master?.volume?.level ?: 0, { vm.groupVolume(g, it) }, stringResource(R.string.group_volume))
                        TextButton(onClick = { vm.dissolve(g) }) { Text(stringResource(R.string.dissolve)) }
                    } else {
                        Button(onClick = { vm.apply(g) }) { Text(stringResource(R.string.form_group)) }
                    }
                }
            }
        }

        SectionCard(title = stringResource(R.string.alarms), action = { TextButton(onClick = { newAlarm = true }) { Text(stringResource(R.string.new_alarm)) } }) {
            if (timers.isEmpty()) Text(stringResource(R.string.no_alarms), color = MaterialTheme.colorScheme.onSurfaceVariant)
            timers.forEach { t ->
                val dev = devices.firstOrNull { it.deviceId == t.deviceId }?.name ?: t.deviceId
                ListItem(
                    headlineContent = {
                        Text(if (t.kind == "sleep") stringResource(R.string.sleep_until, dev, t.at.orEmpty().take(16).replace('T', ' ')) else "${t.time} · $dev")
                    },
                    supportingContent = { if (t.kind == "alarm") Text(stringResource(R.string.alarm_detail, t.preset ?: 1, t.volume ?: 0)) },
                    trailingContent = { IconButton(onClick = { vm.deleteTimer(t) }) { Icon(Icons.Outlined.Delete, stringResource(R.string.delete)) } },
                )
            }
        }
    }

    if (newGroup) GroupDialog(devices.map { it.deviceId to it.name }, onDismiss = { newGroup = false }) { n, m, mem -> vm.createGroup(n, m, mem); newGroup = false }
    if (newAlarm) AlarmDialog(devices.map { it.deviceId to it.name }, onDismiss = { newAlarm = false }) { d, time, days, preset, vol -> vm.createAlarm(d, time, days, preset, vol); newAlarm = false }
}

/** One slider per speaker plus "All", which keeps the gaps between them. */
@Composable
private fun VolumesCard(list: List<Device>, vm: ScenesViewModel) {
    if (list.isEmpty()) return
    SectionCard(title = stringResource(R.string.volume)) {
        if (list.size > 1) {
            VolumeLine(stringResource(R.string.all_speakers), list.maxOf { it.volume?.level ?: 0 }, null, strong = true) { vm.moveAll(list, it) }
            Text(stringResource(R.string.master_volume_hint), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        list.forEach { d -> VolumeLine(d.name, d.volume?.level ?: 0, d, vm = vm) { vm.volume(d, it) } }
    }
}

@Composable
private fun VolumeLine(name: String, level: Int, d: Device?, strong: Boolean = false, vm: ScenesViewModel? = null, onCommit: (Int) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
        Text(
            name,
            style = if (strong) MaterialTheme.typography.titleSmall else MaterialTheme.typography.bodyMedium,
            color = if (d != null && d.standby) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            modifier = Modifier.width(104.dp),
        )
        if (d != null && vm != null) {
            val muted = d.volume?.muted == true
            IconButton(onClick = { vm.mute(d) }, modifier = Modifier.size(36.dp)) {
                Icon(
                    if (muted) Icons.AutoMirrored.Outlined.VolumeOff else Icons.AutoMirrored.Outlined.VolumeUp,
                    stringResource(if (muted) R.string.unmute else R.string.mute),
                )
            }
        } else {
            Spacer(Modifier.width(36.dp))
        }
        SafeSlider(level, onCommit, "${stringResource(R.string.volume)} $name", Modifier.weight(1f))
        Text("$level", style = MaterialTheme.typography.labelLarge, modifier = Modifier.width(36.dp).padding(start = 6.dp))
    }
}

@Composable
private fun GroupDialog(devices: List<Pair<String, String>>, onDismiss: () -> Unit, onCreate: (String, String, List<String>) -> Unit) {
    var name by remember { mutableStateOf("") }
    var master by remember { mutableStateOf(devices.firstOrNull()?.first.orEmpty()) }
    var members by remember { mutableStateOf(setOf<String>()) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.new_group)) },
        text = {
            Column {
                OutlinedTextField(name, { name = it }, label = { Text(stringResource(R.string.name)) }, singleLine = true)
                Text(stringResource(R.string.group_master), style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 12.dp))
                devices.forEach { (id, n) ->
                    Row(Modifier.fillMaxWidth().clickable { master = id; members = members - id }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        androidx.compose.material3.RadioButton(selected = master == id, onClick = null)
                        Text(n, Modifier.padding(start = 8.dp))
                    }
                }
                Text(stringResource(R.string.group_members), style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(top = 12.dp))
                devices.filter { it.first != master }.forEach { (id, n) ->
                    Row(Modifier.fillMaxWidth().clickable { members = if (id in members) members - id else members + id }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(checked = id in members, onCheckedChange = null)
                        Text(n, Modifier.padding(start = 8.dp))
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = { onCreate(name.trim(), master, members.toList()) }, enabled = name.isNotBlank() && members.isNotEmpty()) { Text(stringResource(R.string.create)) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}

@Composable
private fun AlarmDialog(devices: List<Pair<String, String>>, onDismiss: () -> Unit, onCreate: (String, String, List<Int>, Int, Int) -> Unit) {
    var device by remember { mutableStateOf(devices.firstOrNull()?.first.orEmpty()) }
    var time by remember { mutableStateOf("07:00") }
    var preset by remember { mutableStateOf(1) }
    var volume by remember { mutableStateOf(20) }
    var days by remember { mutableStateOf((1..5).toSet()) }
    val dayNames = listOf(R.string.mon, R.string.tue, R.string.wed, R.string.thu, R.string.fri, R.string.sat, R.string.sun)
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.new_alarm)) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                devices.forEach { (id, n) ->
                    Row(Modifier.fillMaxWidth().clickable { device = id }.padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                        androidx.compose.material3.RadioButton(selected = device == id, onClick = null)
                        Text(n, Modifier.padding(start = 8.dp))
                    }
                }
                OutlinedTextField(time, { time = it.take(5) }, label = { Text(stringResource(R.string.time)) }, singleLine = true, modifier = Modifier.padding(top = 8.dp))
                Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    dayNames.forEachIndexed { i, label ->
                        val day = i + 1
                        androidx.compose.material3.FilterChip(
                            selected = day in days,
                            onClick = { days = if (day in days) days - day else days + day },
                            label = { Text(stringResource(label)) },
                        )
                    }
                }
                Text(stringResource(R.string.preset_n, preset), modifier = Modifier.padding(top = 8.dp))
                SafeSlider(preset, { preset = it }, stringResource(R.string.presets), min = 1, max = 6)
                Text("${stringResource(R.string.volume)}: $volume")
                SafeSlider(volume, { volume = it }, stringResource(R.string.volume), min = 5, max = 60)
            }
        },
        confirmButton = {
            TextButton(onClick = { onCreate(device, time, days.sorted(), preset, volume) }, enabled = Regex("^\\d{2}:\\d{2}$").matches(time) && days.isNotEmpty()) {
                Text(stringResource(R.string.create))
            }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}
