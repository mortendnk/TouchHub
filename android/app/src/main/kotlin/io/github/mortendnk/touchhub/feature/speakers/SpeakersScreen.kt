package io.github.mortendnk.touchhub.feature.speakers

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Speaker
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.model.Device

@Composable
fun SpeakersScreen(wide: Boolean, vm: SpeakersViewModel = hiltViewModel()) {
    val devices by vm.devices.collectAsStateWithLifecycle()
    val selected by vm.selected.collectAsStateWithLifecycle()

    if (devices.isEmpty()) {
        Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(stringResource(R.string.no_devices), style = MaterialTheme.typography.titleMedium)
                Text(stringResource(R.string.no_devices_hint), color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 8.dp))
            }
        }
        return
    }

    if (wide) {
        // Tablet / landscape: list and detail side by side.
        Row(Modifier.fillMaxSize()) {
            DeviceList(devices, selected?.deviceId, vm::select, Modifier.width(300.dp).fillMaxHeight())
            selected?.let { DeviceDetail(it, vm, Modifier.weight(1f)) }
        }
    } else {
        Column(Modifier.fillMaxSize()) {
            DeviceChips(devices, selected?.deviceId, vm::select)
            selected?.let { DeviceDetail(it, vm, Modifier.weight(1f)) }
        }
    }
}

@Composable
private fun DeviceList(devices: List<Device>, selectedId: String?, onSelect: (String) -> Unit, modifier: Modifier) {
    LazyColumn(modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        items(devices, key = { it.deviceId }) { d -> DeviceRow(d, d.deviceId == selectedId, Modifier.fillMaxWidth()) { onSelect(d.deviceId) } }
    }
}

@Composable
private fun DeviceChips(devices: List<Device>, selectedId: String?, onSelect: (String) -> Unit) {
    androidx.compose.foundation.lazy.LazyRow(
        contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        items(devices, key = { it.deviceId }) { d -> DeviceRow(d, d.deviceId == selectedId, Modifier.width(220.dp)) { onSelect(d.deviceId) } }
    }
}

@Composable
private fun DeviceRow(d: Device, active: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val np = d.nowPlaying
    val status = when {
        !d.online -> stringResource(R.string.offline)
        np == null || np.standby -> stringResource(R.string.standby)
        else -> np.station ?: np.itemName ?: sourceLabel(np.source, np.sourceAccount)
    }
    Surface(
        modifier = modifier
            .semantics { selected = active }
            .clickable(role = Role.Tab, onClick = onClick),
        shape = MaterialTheme.shapes.medium,
        color = if (active) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
        border = androidx.compose.foundation.BorderStroke(1.dp, if (active) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline),
    ) {
        Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
            Surface(
                shape = MaterialTheme.shapes.extraLarge,
                color = if (d.nowPlaying?.isPlaying == true) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.surfaceVariant,
                modifier = Modifier.size(36.dp),
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(Icons.Outlined.Speaker, contentDescription = null, modifier = Modifier.size(20.dp))
                }
            }
            Column(Modifier.padding(start = 12.dp)) {
                Text(d.name, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(status, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

@Composable
fun sourceLabel(source: String, account: String?): String = sourceText(androidx.compose.ui.platform.LocalContext.current, source, account)

/** Readable name of a source, also outside Compose (notification, tile, widget). */
fun sourceText(context: android.content.Context, source: String, account: String?): String = when (source) {
    "PRODUCT" -> if (account == "TV" || account == null) context.getString(R.string.source_tv) else account.replace('_', ' ')
    "BLUETOOTH" -> "Bluetooth"
    "AUX" -> "AUX"
    "LOCAL_INTERNET_RADIO", "TUNEIN", "RADIO_BROWSER" -> context.getString(R.string.internet_radio)
    "UPNP", "STORED_MUSIC" -> "DLNA"
    "SPOTIFY" -> "Spotify"
    "AIRPLAY" -> "AirPlay"
    else -> source
}

/** What a speaker plays, as the app shows it: a TV input by its name, else station or title. */
fun playingText(context: android.content.Context, np: io.github.mortendnk.touchhub.model.NowPlaying): String =
    if (np.source == "PRODUCT") {
        sourceText(context, np.source, np.sourceAccount)
    } else {
        np.station ?: np.itemName ?: np.track ?: sourceText(context, np.source, np.sourceAccount)
    }
