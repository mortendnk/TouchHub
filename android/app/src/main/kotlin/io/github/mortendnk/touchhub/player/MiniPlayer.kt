package io.github.mortendnk.touchhub.player

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.VolumeOff
import androidx.compose.material.icons.automirrored.outlined.VolumeUp
import androidx.compose.material.icons.outlined.ArrowDropDown
import androidx.compose.material.icons.outlined.Pause
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.PowerSettingsNew
import androidx.compose.material.icons.outlined.SkipNext
import androidx.compose.material.icons.outlined.SkipPrevious
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dagger.hilt.android.lifecycle.HiltViewModel
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.feature.speakers.sourceLabel
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.ui.SafeSlider
import io.github.mortendnk.touchhub.ui.StationArt
import javax.inject.Inject

@HiltViewModel
class PlayerViewModel @Inject constructor(
    val repo: SpeakerRepository,
    private val selection: Selection,
    private val messages: Messages,
) : ViewModel() {
    val devices = repo.devices
    val current = selection.current
    val busy = kotlinx.coroutines.flow.MutableStateFlow(false)

    fun pick(d: Device) = selection.pick(d.deviceId)
    fun togglePlay(d: Device) = messages.run { repo.togglePlay(d.deviceId) }
    fun power(d: Device, on: Boolean) = messages.run { repo.power(d.deviceId, on) }
    fun key(d: Device, key: String) = messages.run { repo.key(d.deviceId, key) }
    fun volume(d: Device, level: Int) = messages.run { repo.setVolume(d.deviceId, level) }
    fun mute(d: Device) = messages.run { repo.setMute(d.deviceId, !(d.volume?.muted ?: false)) }

    fun toggleSpeaker(d: Device, id: String, set: List<String>) {
        val next = if (id in set) set - id else set + id
        if (next.isEmpty() || busy.value) return
        busy.value = true
        messages.run {
            try {
                val master = repo.setSpeakers(d.deviceId, next)
                if (d.deviceId !in next) selection.pick(master)
            } finally {
                busy.value = false
            }
        }
    }
}

/**
 * Always visible above the navigation, like the player bar of the web UI:
 * speaker, title, transport and a drag-only volume slider.
 */
@Composable
fun MiniPlayer(vm: PlayerViewModel = hiltViewModel()) {
    val d by vm.current.collectAsStateWithLifecycle()
    val device = d ?: return
    val np = device.nowPlaying
    val standby = device.standby
    val title = when {
        standby -> stringResource(R.string.standby)
        else -> np?.station ?: np?.itemName ?: np?.track ?: sourceLabel(np?.source.orEmpty(), np?.sourceAccount)
    }
    val art = if (standby) null else np?.artUrl ?: np?.stationId?.let { vm.repo.server()?.baseUrl + "/api/v1/stations/$it/art" }

    Surface(color = MaterialTheme.colorScheme.surface, modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(horizontal = 12.dp, vertical = 6.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                StationArt(art, if (standby) device.name else title, 44.dp)
                Column(Modifier.padding(start = 10.dp).weight(1f)) {
                    SpeakerMenu(vm = vm)
                    Text(title, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                if (standby) {
                    IconButton(onClick = { vm.power(device, true) }, enabled = device.online) {
                        Icon(Icons.Outlined.PowerSettingsNew, stringResource(R.string.power_on))
                    }
                } else {
                    IconButton(onClick = { vm.key(device, "PREV_TRACK") }) { Icon(Icons.Outlined.SkipPrevious, stringResource(R.string.prev)) }
                    FilledIconButton(onClick = { vm.togglePlay(device) }, modifier = Modifier.size(44.dp)) {
                        val playing = np?.isPlaying == true
                        Icon(if (playing) Icons.Outlined.Pause else Icons.Outlined.PlayArrow, stringResource(if (playing) R.string.pause else R.string.play))
                    }
                    IconButton(onClick = { vm.key(device, "NEXT_TRACK") }) { Icon(Icons.Outlined.SkipNext, stringResource(R.string.next)) }
                }
            }
            device.volume?.let { vol ->
                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(onClick = { vm.mute(device) }, modifier = Modifier.size(36.dp)) {
                        Icon(
                            if (vol.muted) Icons.AutoMirrored.Outlined.VolumeOff else Icons.AutoMirrored.Outlined.VolumeUp,
                            stringResource(if (vol.muted) R.string.unmute else R.string.mute),
                        )
                    }
                    SafeSlider(vol.level, { vm.volume(device, it) }, stringResource(R.string.volume), Modifier.weight(1f))
                    Text("${vol.level}", style = MaterialTheme.typography.labelLarge, modifier = Modifier.width(32.dp).padding(start = 6.dp))
                }
            }
        }
        HorizontalDivider()
    }
}

/**
 * Which speakers play: a tick lets a speaker join (multiroom zone), removing
 * it stops the speaker; removing the leading one moves the playback there.
 * Tapping a name only switches the speaker the app controls.
 */
@Composable
fun SpeakerMenu(vm: PlayerViewModel = hiltViewModel()) {
    val list by vm.devices.collectAsStateWithLifecycle()
    val current by vm.current.collectAsStateWithLifecycle()
    val busy by vm.busy.collectAsStateWithLifecycle()
    var open by remember { mutableStateOf(false) }
    val d = current ?: return
    val all = list.associateBy { it.deviceId }
    val set = vm.repo.playSet(d.deviceId, all)
    val active = d.online && !d.standby

    Box {
        TextButton(onClick = { open = true }, contentPadding = androidx.compose.foundation.layout.PaddingValues(0.dp)) {
            Text(
                if (set.size > 1) "${d.name} +${set.size - 1}" else d.name,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Icon(Icons.Outlined.ArrowDropDown, stringResource(R.string.plays_on))
        }
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            Text(
                stringResource(R.string.plays_on),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
            )
            Text(
                stringResource(if (active) R.string.speakers_hint else R.string.speakers_idle),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp).width(260.dp),
            )
            list.forEach { x ->
                val on = x.deviceId in set
                DropdownMenuItem(
                    text = {
                        Text(
                            if (x.online) x.name else "${x.name} (${stringResource(R.string.offline)})",
                            color = if (x.deviceId == d.deviceId) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                        )
                    },
                    onClick = { vm.pick(x); open = false },
                    trailingIcon = if (active) {
                        {
                            Checkbox(
                                checked = on,
                                onCheckedChange = { vm.toggleSpeaker(d, x.deviceId, set) },
                                enabled = x.online && !busy && !(on && set.size == 1),
                            )
                        }
                    } else {
                        null
                    },
                )
            }
        }
    }
}
