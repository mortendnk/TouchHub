package io.github.mortendnk.touchhub.feature.radio

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.PlaylistAdd
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Star
import androidx.compose.material.icons.outlined.StarOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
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
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.Station
import io.github.mortendnk.touchhub.network.StationPatch
import io.github.mortendnk.touchhub.ui.StationArt
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltViewModel
class RadioViewModel @Inject constructor(
    val repo: SpeakerRepository,
    selection: Selection,
    private val messages: Messages,
) : ViewModel() {
    val target = selection.current
    val status = repo.status
    val favorites = MutableStateFlow<List<Station>>(emptyList())
    val results = MutableStateFlow<List<Station>?>(null)
    val busy = MutableStateFlow(false)

    fun loadFavorites() = viewModelScope.launch {
        favorites.value = runCatching { repo.server()?.api?.stations(favorites = true) }.getOrNull() ?: repo.cachedFavorites()
    }

    fun search(name: String, country: String, tag: String) = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch messages.show("TouchHub-Server nötig")
        busy.value = true
        runCatching { api.search(name.ifBlank { null }, country.ifBlank { null }, tag.ifBlank { null }) }
            .onSuccess { results.value = it }
            .onFailure { messages.show(it.message ?: "") }
        busy.value = false
    }

    private suspend fun stored(st: Station): Station = repo.server()?.api?.saveStation(st) ?: st

    fun play(d: Device?, st: Station) = messages.run {
        d ?: return@run
        repo.playStation(d.deviceId, stored(st).id)
    }

    fun toggleFavorite(st: Station) = messages.run {
        val api = repo.server()?.api ?: return@run
        val s = stored(st.copy(favorite = !st.favorite))
        if (s.favorite == st.favorite) api.patchStation(s.id, StationPatch(favorite = !st.favorite))
        results.update { list -> list?.map { if (it.id == st.id) it.copy(favorite = !st.favorite) else it } }
        loadFavorites()
    }

    fun assign(d: Device?, slot: Int, st: Station) = messages.run {
        d ?: return@run
        repo.storeStationPreset(d.deviceId, slot, stored(st).id)
        messages.show("${st.name} → Preset $slot")
    }
}

@Composable
fun RadioScreen(vm: RadioViewModel = hiltViewModel()) {
    val status by vm.status.collectAsStateWithLifecycle()
    val target by vm.target.collectAsStateWithLifecycle()
    val favorites by vm.favorites.collectAsStateWithLifecycle()
    val results by vm.results.collectAsStateWithLifecycle()
    var tab by remember { mutableStateOf(0) }
    var query by remember { mutableStateOf("") }
    var country by remember { mutableStateOf("") }
    var tag by remember { mutableStateOf("") }
    var assigning by remember { mutableStateOf<Station?>(null) }

    LaunchedEffect(status.serverReachable) { vm.loadFavorites() }

    if (!status.serverReachable) {
        Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
            Text(stringResource(R.string.needs_server_radio), color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        return
    }

    Column(Modifier.fillMaxSize().padding(horizontal = 16.dp)) {
        Text(
            stringResource(R.string.radio_target, target?.name ?: "–"),
            style = MaterialTheme.typography.labelMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(top = 12.dp),
        )
        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth().padding(vertical = 8.dp)) {
            listOf(R.string.favorites, R.string.search).forEachIndexed { i, label ->
                SegmentedButton(selected = tab == i, onClick = { tab = i }, shape = SegmentedButtonDefaults.itemShape(i, 2)) { Text(stringResource(label)) }
            }
        }
        if (tab == 1) {
            OutlinedTextField(
                query, { query = it },
                placeholder = { Text(stringResource(R.string.search_placeholder)) },
                singleLine = true,
                trailingIcon = { IconButton(onClick = { vm.search(query, country, tag) }) { Icon(Icons.Outlined.Search, stringResource(R.string.search)) } },
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                keyboardActions = KeyboardActions(onSearch = { vm.search(query, country, tag) }),
                modifier = Modifier.fillMaxWidth(),
            )
            Row(Modifier.padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(country, { country = it.uppercase().take(2) }, label = { Text(stringResource(R.string.country)) }, singleLine = true, modifier = Modifier.weight(1f))
                OutlinedTextField(tag, { tag = it }, label = { Text(stringResource(R.string.genre)) }, singleLine = true, modifier = Modifier.weight(2f))
            }
        }
        val list = if (tab == 0) favorites else results.orEmpty()
        if (list.isEmpty()) {
            Text(
                stringResource(if (tab == 0) R.string.no_favorites else if (results == null) R.string.search_hint else R.string.no_results),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(vertical = 24.dp),
            )
        }
        LazyColumn(Modifier.fillMaxSize()) {
            items(list, key = { it.id.ifEmpty { it.streamUrl } }) { st ->
                val playing = target?.nowPlaying?.stationId == st.id && target?.standby == false
                ListItem(
                    leadingContent = {
                        val art = if (tab == 0 && st.id.isNotEmpty()) vm.repo.server()?.baseUrl?.let { "$it/api/v1/stations/${st.id}/art" } else st.imageUrl
                        StationArt(art, st.name, 44.dp)
                    },
                    headlineContent = {
                        Text(st.name, maxLines = 1, overflow = TextOverflow.Ellipsis, color = if (playing) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface)
                    },
                    supportingContent = {
                        Text(
                            (if (playing) target?.nowPlaying?.streamTitle else null) ?: listOfNotNull(st.country, st.codec).joinToString(" · "),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    },
                    trailingContent = {
                        Row {
                            IconButton(onClick = { vm.toggleFavorite(st) }) {
                                Icon(if (st.favorite) Icons.Outlined.Star else Icons.Outlined.StarOutline, stringResource(if (st.favorite) R.string.remove_favorite else R.string.add_favorite))
                            }
                            IconButton(onClick = { assigning = st }) { Icon(Icons.AutoMirrored.Outlined.PlaylistAdd, stringResource(R.string.preset_assign)) }
                            IconButton(onClick = { vm.play(target, st) }) { Icon(Icons.Outlined.PlayArrow, stringResource(R.string.play_on, target?.name ?: "")) }
                        }
                    },
                )
            }
        }
    }

    assigning?.let { st ->
        AlertDialog(
            onDismissRequest = { assigning = null },
            title = { Text(stringResource(R.string.preset_choose_slot)) },
            text = {
                Column {
                    (1..6).forEach { slot ->
                        ListItem(
                            headlineContent = { Text(stringResource(R.string.preset_n, slot)) },
                            supportingContent = { Text(target?.preset(slot)?.name ?: stringResource(R.string.preset_empty)) },
                            modifier = Modifier.clickable { vm.assign(target, slot, st); assigning = null },
                        )
                    }
                }
            },
            confirmButton = { TextButton(onClick = { assigning = null }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}
