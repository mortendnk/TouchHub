package io.github.mortendnk.touchhub

import io.github.mortendnk.touchhub.data.AppScope
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.network.apiMessage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Which speaker the app, notification, widgets and tile act on: the one the
 * user picked last, else the favorite, else the first one that plays, else
 * the first online one.
 */
@Singleton
class Selection @Inject constructor(
    private val repo: SpeakerRepository,
    settings: SettingsRepository,
    @AppScope scope: CoroutineScope,
) {
    private val picked = MutableStateFlow<String?>(null)

    val current: StateFlow<Device?> = combine(repo.devices, picked, settings.settings) { list, p, s ->
        list.firstOrNull { it.deviceId == p }
            ?: list.firstOrNull { it.deviceId == s.favoriteDeviceId }
            ?: list.firstOrNull { it.nowPlaying?.isPlaying == true }
            ?: list.firstOrNull { it.online }
            ?: list.firstOrNull()
    }.stateIn(scope, SharingStarted.Eagerly, null)

    fun pick(deviceId: String) {
        picked.value = deviceId
    }

    /** Finds a speaker by ID or (case-insensitive) name, as used by deep links. */
    fun find(ref: String?): Device? {
        if (ref.isNullOrBlank()) return current.value
        val list = repo.devices.value
        return list.firstOrNull { it.deviceId.equals(ref, true) }
            ?: list.firstOrNull { it.name.equals(ref, true) }
            ?: list.firstOrNull { it.name.contains(ref, true) }
    }
}

/** One-off messages for the snackbar. */
@Singleton
class Messages @Inject constructor(@AppScope private val scope: CoroutineScope) {
    private val channel = Channel<String>(Channel.BUFFERED)
    val flow = channel.receiveAsFlow()

    fun show(text: String) {
        channel.trySend(text)
    }

    /** Runs [block] in the app scope and reports failures. */
    fun run(block: suspend () -> Unit) {
        scope.launch {
            runCatching { block() }.onFailure { show(it.apiMessage()) }
        }
    }
}
