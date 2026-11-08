package io.github.mortendnk.touchhub.feature.music

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.MusicNote
import androidx.compose.material.icons.outlined.PlayArrow
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.SkipNext
import androidx.compose.material.icons.outlined.SkipPrevious
import androidx.compose.material.icons.outlined.Repeat
import androidx.compose.material.icons.outlined.RepeatOne
import androidx.compose.material.icons.outlined.Shuffle
import androidx.compose.material.icons.outlined.Stop
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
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
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.LibraryItem
import io.github.mortendnk.touchhub.model.LibrarySource
import io.github.mortendnk.touchhub.model.QueueState
import io.github.mortendnk.touchhub.network.LibraryPlayRequest
import io.github.mortendnk.touchhub.network.QueueRequest
import io.github.mortendnk.touchhub.ui.SectionCard
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltViewModel
class MusicViewModel @Inject constructor(
    val repo: SpeakerRepository,
    private val selection: Selection,
    private val messages: Messages,
) : ViewModel() {
    val status = repo.status
    val selected = selection.current
    val sources = MutableStateFlow(listOf(LibrarySource(id = "local", name = "TouchHub", kind = "local", writable = true)))
    val source = MutableStateFlow("local")
    val path = MutableStateFlow<List<Pair<String, String>>>(emptyList()) // id to title
    val items = MutableStateFlow<List<LibraryItem>?>(null)
    val queue = MutableStateFlow<QueueState?>(null)

    private fun current() = path.value.lastOrNull()?.first.orEmpty()

    fun loadSources(refresh: Boolean = false) = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch
        runCatching { api.librarySources(if (refresh) "1" else null) }.onSuccess { sources.value = it }
    }

    fun load() = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch
        items.value = null
        items.value = runCatching { api.libraryBrowse(source.value, current()) }.onFailure { messages.show(it.message ?: "") }.getOrDefault(emptyList())
    }

    fun pickSource(id: String) {
        source.value = id
        path.value = emptyList()
        load()
    }

    fun open(it: LibraryItem) {
        path.value = path.value + (it.id to it.title)
        load()
    }

    fun up() {
        path.value = path.value.dropLast(1)
        load()
    }

    fun loadQueue() = viewModelScope.launch {
        val id = selection.current.value?.deviceId ?: return@launch
        queue.value = runCatching { repo.server()?.api?.queue(id) }.getOrNull()
    }

    fun play(item: LibraryItem? = null) = messages.run {
        val d = selection.current.value ?: error("no speaker selected")
        val api = repo.server()?.api ?: error(SpeakerRepository.NO_SERVER)
        api.libraryPlay(d.deviceId, LibraryPlayRequest(source.value, current(), item?.id))
        loadQueue()
    }

    fun queueAction(action: String) = messages.run {
        val d = selection.current.value ?: return@run
        repo.server()?.api?.queueAction(d.deviceId, QueueRequest(action))
        loadQueue()
    }
}

@Composable
fun MusicScreen(vm: MusicViewModel = hiltViewModel()) {
    val status by vm.status.collectAsStateWithLifecycle()
    val sources by vm.sources.collectAsStateWithLifecycle()
    val source by vm.source.collectAsStateWithLifecycle()
    val path by vm.path.collectAsStateWithLifecycle()
    val items by vm.items.collectAsStateWithLifecycle()
    val queue by vm.queue.collectAsStateWithLifecycle()
    val device by vm.selected.collectAsStateWithLifecycle()

    LaunchedEffect(status.serverReachable) {
        if (status.serverReachable) {
            vm.loadSources()
            vm.load()
        }
    }
    LaunchedEffect(device?.deviceId, device?.nowPlaying?.location) { vm.loadQueue() }

    if (!status.serverReachable) {
        Column(Modifier.fillMaxSize().padding(16.dp)) {
            Text(stringResource(R.string.music_needs_server), color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        return
    }

    LazyColumn(Modifier.fillMaxSize().padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        item {
            Row(Modifier.horizontalScroll(rememberScrollState()).padding(top = 16.dp), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                sources.forEach { s ->
                    FilterChip(selected = s.id == source, onClick = { vm.pickSource(s.id) }, label = { Text(if (s.kind == "local") stringResource(R.string.music_folder) else s.name) })
                }
                IconButton(onClick = { vm.loadSources(true) }) { Icon(Icons.Outlined.Refresh, stringResource(R.string.music_search)) }
            }
        }
        item {
            Row(verticalAlignment = Alignment.CenterVertically) {
                if (path.isNotEmpty()) IconButton(onClick = vm::up) { Icon(Icons.AutoMirrored.Outlined.ArrowBack, stringResource(R.string.back)) }
                Text(path.lastOrNull()?.second ?: stringResource(R.string.music), style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
                Button(onClick = { vm.play() }, enabled = device != null && items.orEmpty().any { !it.container }) {
                    Icon(Icons.Outlined.PlayArrow, null)
                    Text(stringResource(R.string.music_play_folder), Modifier.padding(start = 6.dp))
                }
            }
            device?.let { Text(stringResource(R.string.music_plays_on, it.name), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
        val list = items
        if (list == null) {
            item { Text(stringResource(R.string.connecting)) }
        } else if (list.isEmpty()) {
            item { Text(stringResource(R.string.music_empty), color = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
        items(list.orEmpty(), key = { it.id }) { it ->
            ListItem(
                leadingContent = { Icon(if (it.container) Icons.Outlined.Folder else Icons.Outlined.MusicNote, null) },
                headlineContent = { Text(it.title) },
                supportingContent = listOfNotNull(it.artist, it.album).joinToString(" · ").takeIf { s -> s.isNotBlank() }?.let { s -> { Text(s) } },
                modifier = Modifier.fillMaxWidth().clickable { if (it.container) vm.open(it) else vm.play(it) },
            )
        }
        queue?.takeIf { it.active }?.let { q ->
            item {
                SectionCard(title = stringResource(R.string.music_queue)) {
                    Row {
                        IconButton(onClick = { vm.queueAction("prev") }) { Icon(Icons.Outlined.SkipPrevious, stringResource(R.string.prev)) }
                        IconButton(onClick = { vm.queueAction("next") }) { Icon(Icons.Outlined.SkipNext, stringResource(R.string.next)) }
                        IconButton(onClick = { vm.queueAction("stop") }) { Icon(Icons.Outlined.Stop, stringResource(R.string.music_queue_stop)) }
                        androidx.compose.material3.IconToggleButton(checked = q.shuffle, onCheckedChange = { vm.queueAction(if (it) "shuffle_on" else "shuffle_off") }) {
                            Icon(Icons.Outlined.Shuffle, stringResource(R.string.shuffle))
                        }
                        androidx.compose.material3.IconToggleButton(
                            checked = q.repeat != "off",
                            onCheckedChange = { vm.queueAction(when (q.repeat) { "off" -> "repeat_all"; "all" -> "repeat_one"; else -> "repeat_off" }) },
                        ) {
                            Icon(if (q.repeat == "one") Icons.Outlined.RepeatOne else Icons.Outlined.Repeat, stringResource(R.string.repeat))
                        }
                    }
                    q.tracks.forEachIndexed { i, t ->
                        Text(
                            "${i + 1}. " + listOfNotNull(t.artist, t.title).joinToString(" - "),
                            color = if (i == q.position) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                            style = MaterialTheme.typography.bodyMedium,
                        )
                    }
                }
            }
        }
    }
}
