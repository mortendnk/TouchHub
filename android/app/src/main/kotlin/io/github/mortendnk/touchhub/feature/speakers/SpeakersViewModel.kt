package io.github.mortendnk.touchhub.feature.speakers

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.workDataOf
import dagger.hilt.android.lifecycle.HiltViewModel
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.RecentItem
import io.github.mortendnk.touchhub.model.SpeakerSettings
import io.github.mortendnk.touchhub.model.Station
import io.github.mortendnk.touchhub.model.Timer
import io.github.mortendnk.touchhub.network.AudioRequest
import io.github.mortendnk.touchhub.network.CecRequest
import io.github.mortendnk.touchhub.network.LevelsRequest
import io.github.mortendnk.touchhub.network.SettingsRequest
import io.github.mortendnk.touchhub.network.ToneRequest
import io.github.mortendnk.touchhub.work.SleepWorker
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import java.time.Instant
import java.util.concurrent.TimeUnit
import javax.inject.Inject

@HiltViewModel
class SpeakersViewModel @Inject constructor(
    val repo: SpeakerRepository,
    private val selection: Selection,
    private val messages: Messages,
    private val settings: SettingsRepository,
    private val work: WorkManager,
) : ViewModel() {
    val devices = repo.devices
    val status = repo.status
    val selected: StateFlow<Device?> = selection.current
    val favoriteId = settings.settings.map { it.favoriteDeviceId }.stateIn(viewModelScope, SharingStarted.Eagerly, "")

    val favorites = MutableStateFlow<List<Station>>(emptyList())
    val networkInfo = MutableStateFlow<Map<String, String>>(emptyMap())
    val speakerSettings = MutableStateFlow<Map<String, SpeakerSettings>>(emptyMap())
    val recents = MutableStateFlow<Map<String, List<RecentItem>>>(emptyMap())

    fun select(id: String) = selection.pick(id)

    private fun run(block: suspend () -> Unit) = messages.run(block)

    fun power(d: Device, on: Boolean) = run { repo.power(d.deviceId, on) }
    fun key(d: Device, key: String) = run { repo.key(d.deviceId, key) }
    fun togglePlay(d: Device) = run { repo.togglePlay(d.deviceId) }
    fun volume(d: Device, level: Int) = run { repo.setVolume(d.deviceId, level) }
    fun step(d: Device, delta: Int) = run { repo.stepVolume(d.deviceId, delta) }
    fun mute(d: Device) = run { repo.setMute(d.deviceId, !(d.volume?.muted ?: false)) }
    fun bass(d: Device, level: Int) = run { repo.setBass(d.deviceId, level) }
    fun source(d: Device, source: String, account: String?) = run { repo.source(d.deviceId, source, account) }
    fun playPreset(d: Device, slot: Int) = run { repo.playPreset(d.deviceId, slot) }
    fun storeNow(d: Device, slot: Int) = run { repo.storeCurrentAsPreset(d.deviceId, slot) }
    fun storeStation(d: Device, slot: Int, st: Station) = run { repo.storeStationPreset(d.deviceId, slot, st.id) }
    fun clearPreset(d: Device, slot: Int) = run { repo.clearPreset(d.deviceId, slot) }
    fun rename(d: Device, name: String) = run { repo.rename(d.deviceId, name) }
    fun favorite(d: Device) = viewModelScope.launch { settings.setFavorite(d.deviceId) }

    fun loadFavorites() = viewModelScope.launch {
        favorites.value = runCatching { repo.server()?.api?.stations(favorites = true) }.getOrNull() ?: repo.cachedFavorites()
    }

    fun loadNetworkInfo(d: Device) = viewModelScope.launch {
        networkInfo.value = runCatching { repo.networkInfo(d.deviceId) }.getOrDefault(emptyMap())
    }

    // Speaker settings and Bluetooth (server or direct), recents, gong and
    // preset copy (server only).
    fun loadSettings(d: Device) = viewModelScope.launch {
        runCatching { repo.settings(d.deviceId) }.onSuccess { s -> speakerSettings.value = speakerSettings.value + (d.deviceId to s) }
    }

    fun changeSettings(
        d: Device,
        clockEnabled: Boolean? = null,
        clockFormat: String? = null,
        syncClock: Boolean? = null,
        autoOff: Boolean? = null,
        auxName: String? = null,
    ) = run {
        val s = repo.changeSettings(d.deviceId, SettingsRequest(clockEnabled = clockEnabled, clockFormat = clockFormat, syncClock = syncClock, autoOff = autoOff, auxName = auxName))
        speakerSettings.value = speakerSettings.value + (d.deviceId to s)
    }

    fun bluetooth(d: Device, action: String) = run {
        repo.bluetooth(d.deviceId, action)
        loadSettings(d)
    }

    fun party(d: Device) = run { repo.party(d.deviceId) }
    fun handoff(d: Device, to: Device) = run {
        repo.server()?.api?.handoff(d.deviceId, io.github.mortendnk.touchhub.network.HandoffRequest(to.deviceId)) ?: error(io.github.mortendnk.touchhub.data.SpeakerRepository.NO_SERVER)
        repo.refresh(to.deviceId)
        repo.refresh(d.deviceId)
    }
    fun startVolume(d: Device, v: Int) = run {
        val s = repo.server()?.api?.changeSettings(d.deviceId, SettingsRequest(startVolume = v)) ?: error(io.github.mortendnk.touchhub.data.SpeakerRepository.NO_SERVER)
        speakerSettings.value = speakerSettings.value + (d.deviceId to s)
    }
    fun chime(d: Device) = run { repo.chime(d.deviceId) }
    fun chimeAll() = run { repo.server()?.api?.announce(io.github.mortendnk.touchhub.network.AnnounceRequest()) }
    fun copyPresets(d: Device, targets: List<String>) = run {
        val failed = repo.copyPresets(d.deviceId, targets).filter { it.error != null }
        if (failed.isNotEmpty()) error(failed.joinToString { it.error.orEmpty() })
        targets.forEach { repo.refresh(it) }
    }

    fun loadRecents(d: Device) = viewModelScope.launch {
        if (repo.server() == null) return@launch
        runCatching { repo.recents(d.deviceId) }.onSuccess { l -> recents.value = recents.value + (d.deviceId to l) }
    }

    fun playRecent(d: Device, index: Int) = run { repo.playRecent(d.deviceId, index) }

    // Soundbar settings (server only, D27).
    fun dialog(d: Device, on: Boolean) = run {
        repo.server()?.api?.audio(d.deviceId, AudioRequest(audioMode = if (on) "AUDIO_MODE_DIALOG" else "AUDIO_MODE_NORMAL"))?.let { repo.refresh(d.deviceId) }
    }
    fun avSync(d: Device, delay: Int) = run { repo.server()?.api?.audio(d.deviceId, AudioRequest(avSyncDelay = delay.coerceAtLeast(0))); repo.refresh(d.deviceId) }
    fun tone(d: Device, bass: Int? = null, treble: Int? = null) = run { repo.server()?.api?.tone(d.deviceId, ToneRequest(bass, treble)); repo.refresh(d.deviceId) }
    fun levels(d: Device, center: Int? = null, rear: Int? = null) = run { repo.server()?.api?.levels(d.deviceId, LevelsRequest(center, rear)); repo.refresh(d.deviceId) }
    fun cec(d: Device, mode: String) = run { repo.server()?.api?.cec(d.deviceId, CecRequest(mode)); repo.refresh(d.deviceId) }

    // Zones: direct mode forms them on the speakers, the server uses groups.
    fun formZone(master: Device, members: List<String>) = run { repo.formZone(master.deviceId, members) }
    fun dissolveZone(master: Device) = run { repo.dissolveZone(master.deviceId) }

    /** Sleep timer: on the server when reachable, else on the phone. */
    fun sleep(d: Device, minutes: Int) = run {
        val server = repo.server()
        if (server != null) {
            val at = Instant.now().plusSeconds(minutes * 60L).toString()
            server.api.createTimer(Timer(kind = "sleep", deviceId = d.deviceId, at = at))
        } else {
            val req = OneTimeWorkRequestBuilder<SleepWorker>()
                .setInitialDelay(minutes.toLong(), TimeUnit.MINUTES)
                .setInputData(workDataOf(SleepWorker.DEVICE to d.deviceId))
                .build()
            work.enqueueUniqueWork("sleep-${d.deviceId}", ExistingWorkPolicy.REPLACE, req)
        }
        messages.show("⏾ $minutes min")
    }
}
