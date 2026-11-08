package io.github.mortendnk.touchhub.data

import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import io.github.mortendnk.touchhub.device.SoundTouchClient
import io.github.mortendnk.touchhub.device.Ssdp
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.QuietHours
import io.github.mortendnk.touchhub.model.QuietHoursState
import io.github.mortendnk.touchhub.model.RecentItem
import io.github.mortendnk.touchhub.model.SpeakerSettings
import io.github.mortendnk.touchhub.model.Station
import io.github.mortendnk.touchhub.model.TouchHubJson
import io.github.mortendnk.touchhub.network.BluetoothRequest
import io.github.mortendnk.touchhub.network.CopyPresetsRequest
import io.github.mortendnk.touchhub.network.IndexRequest
import io.github.mortendnk.touchhub.network.KeyRequest
import io.github.mortendnk.touchhub.network.LevelRequest
import io.github.mortendnk.touchhub.network.NameRequest
import io.github.mortendnk.touchhub.network.NotifyRequest
import io.github.mortendnk.touchhub.network.PowerRequest
import io.github.mortendnk.touchhub.network.PresetRequest
import io.github.mortendnk.touchhub.network.SettingsRequest
import io.github.mortendnk.touchhub.network.SourceRequest
import io.github.mortendnk.touchhub.network.StationRequest
import io.github.mortendnk.touchhub.network.TouchHubClient
import io.github.mortendnk.touchhub.network.VolumeRequest
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import javax.inject.Inject
import javax.inject.Qualifier
import javax.inject.Singleton

@Qualifier
@Retention(AnnotationRetention.BINARY)
annotation class AppScope

@Module
@InstallIn(SingletonComponent::class)
object ScopeModule {
    @Provides
    @Singleton
    @AppScope
    fun appScope(): CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
}

data class ConnectionStatus(
    val mode: Mode = Mode.UNSET,
    /** The TouchHub server answers; server-only features are available. */
    val serverReachable: Boolean = false,
    /** Speakers are controlled directly (direct mode or server fallback). */
    val direct: Boolean = false,
    val message: String? = null,
)

/**
 * Single source of speaker state for UI, widgets and the media session.
 * With a server it follows the server's event stream; if the server is not
 * reachable (or in direct mode) it polls the speakers itself and controls
 * them through their own API.
 */
@Singleton
class SpeakerRepository @Inject constructor(
    private val settingsRepo: SettingsRepository,
    private val dao: CacheDao,
    private val nsd: NsdBrowser,
    @AppScope private val scope: CoroutineScope,
) {
    private val byId = MutableStateFlow<Map<String, Device>>(emptyMap())
    private val _status = MutableStateFlow(ConnectionStatus())
    private val directClients = java.util.concurrent.ConcurrentHashMap<String, SoundTouchClient>()

    @Volatile private var client: TouchHubClient? = null
    @Volatile private var settings = AppSettings()

    val devices: StateFlow<List<Device>> = byId
        .map { m -> m.values.sortedWith(compareBy({ it.name.lowercase() }, { it.deviceId })) }
        .stateIn(scope, SharingStarted.Eagerly, emptyList())

    val status: StateFlow<ConnectionStatus> = _status.asStateFlow()

    /** The server client while the server is reachable. */
    fun server(): TouchHubClient? = client

    init {
        scope.launch {
            // Show the last known speakers right away.
            val cached = runCatching { dao.devices() }.getOrDefault(emptyList())
            byId.update { m -> m + cached.associate { it.deviceId to Device(it.deviceId, it.name, it.type, it.host, it.port) } }

            settingsRepo.settings.collectLatest { s ->
                settings = s
                when (s.mode) {
                    Mode.SERVER -> if (s.serverConfigured) serverLoop(s) else _status.value = ConnectionStatus(Mode.SERVER)
                    Mode.DIRECT -> directLoop(s)
                    Mode.UNSET -> _status.value = ConnectionStatus(Mode.UNSET)
                }
            }
        }
    }

    // --- loops ---

    private suspend fun serverLoop(s: AppSettings) = coroutineScope {
        var failures = 0
        var lastError: String? = null
        while (isActive) {
            val c = TouchHubClient(s.serverUrl, s.apiKey)
            try {
                val list = c.api.devices()
                byId.value = list.associateBy { it.deviceId }
                cacheDevices(list)
                client = c
                failures = 0
                _status.value = ConnectionStatus(Mode.SERVER, serverReachable = true)
                launch { cacheFavorites(c) }
                c.events().collect { e ->
                    if (e.type == "device.state" && e.data != null) {
                        runCatching { TouchHubJson.decodeFromJsonElement(Device.serializer(), e.data!!) }
                            .onSuccess { d -> byId.update { it + (d.deviceId to d) } }
                    }
                    if (e.type == "stations.changed") launch { cacheFavorites(c) }
                }
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (e: Exception) {
                lastError = e.message
            }
            // A dropped live connection is common (Wi-Fi power saving, app in
            // the background): reconnect quietly a few times before the app
            // says the server is away and controls the speakers directly.
            failures++
            if (failures <= QUIET_RETRIES) {
                delay(failures * 1_000L)
                continue
            }
            client = null
            _status.value = ConnectionStatus(Mode.SERVER, serverReachable = false, direct = true, message = lastError)
            // Keep the speakers usable while the server is away, retry soon.
            withTimeoutOrNull(5_000) { pollDirect(discover = false) }
        }
    }

    private suspend fun directLoop(s: AppSettings) = coroutineScope {
        client = null
        _status.value = ConnectionStatus(Mode.DIRECT, direct = true)
        launch {
            while (isActive) {
                discoverDirect(s)
                delay(60_000)
            }
        }
        pollDirect(discover = true)
    }

    private suspend fun pollDirect(discover: Boolean) = coroutineScope {
        while (isActive) {
            val hosts = (byId.value.values.map { it.host } + settings.directHosts).filter { it.isNotBlank() }.distinct()
            hosts.map { h -> async { readDirect(h) } }.awaitAll()
            delay(if (discover) 4_000 else 3_000)
        }
    }

    private suspend fun readDirect(host: String) {
        val c = directClients.getOrPut(host) { SoundTouchClient(host) }
        val d = runCatching { c.read() }.getOrNull()
        if (d == null) {
            byId.update { m -> m.mapValues { (_, v) -> if (v.host == host) v.copy(online = false) else v } }
            return
        }
        byId.update { m -> m.filterValues { it.host != host || it.deviceId == d.deviceId } + (d.deviceId to d) }
    }

    private suspend fun discoverDirect(s: AppSettings) {
        val hosts = mutableSetOf<String>()
        hosts += runCatching { Ssdp.search() }.getOrDefault(emptySet())
        withTimeoutOrNull(4_000) { nsd.browse("_soundtouch._tcp").collect { list -> hosts += list.map { it.host } } }
        hosts += s.directHosts
        val known = byId.value.values.map { it.host }.toSet()
        coroutineScope { (hosts - known).map { h -> async { readDirect(h) } }.awaitAll() }
        cacheDevices(byId.value.values.filter { it.online })
    }

    private suspend fun cacheDevices(list: Collection<Device>) {
        runCatching { dao.putDevices(list.map { DeviceEntity(it.deviceId, it.name, it.host, it.httpPort, it.type) }) }
    }

    private suspend fun cacheFavorites(c: TouchHubClient) {
        runCatching {
            val favs = c.api.stations(favorites = true)
            dao.clearFavorites()
            dao.putFavorites(favs.map { StationEntity(it.id, it.name, it.streamUrl, it.proxyUrl?.let { _ -> c.baseUrl + "/api/v1/stations/" + it.id + "/art" }) })
        }
    }

    suspend fun cachedFavorites(): List<Station> = runCatching { dao.favorites().map { it.toModel() } }.getOrDefault(emptyList())

    // --- actions ---

    fun device(id: String): Device? = byId.value[id]

    /** Replaces the known speakers (tests and previews only). */
    @androidx.annotation.VisibleForTesting
    fun showForTest(list: List<Device>) {
        byId.value = list.associateBy { it.deviceId }
    }

    private fun put(d: Device) = byId.update { it + (d.deviceId to d) }

    private fun direct(id: String): SoundTouchClient {
        val d = byId.value[id] ?: error("unknown speaker")
        return directClients.getOrPut(d.host) { SoundTouchClient(d.host, d.httpPort) }
    }

    /** Runs [server] if the server is reachable, else [direct], then refreshes. */
    private suspend fun act(id: String, viaServer: suspend TouchHubClient.() -> Device, direct: suspend SoundTouchClient.() -> Unit) {
        val c = client
        if (c != null) {
            put(c.viaServer())
            return
        }
        val dc = direct(id)
        dc.direct()
        delay(250)
        runCatching { dc.read() }.onSuccess { put(it) }
    }

    /**
     * Volume the app may set in direct mode: never above the configured
     * maximum and at most 20 above the current level per step (the server
     * enforces its own limits, see D24).
     */
    fun safeVolume(id: String, want: Int): Int {
        val cur = byId.value[id]?.volume?.level ?: 0
        val capped = want.coerceIn(0, settings.maxVolume)
        return if (capped > cur + 20) cur + 20 else capped
    }

    suspend fun setVolume(id: String, level: Int) = act(id, { api.volume(id, VolumeRequest(level = level)) }) { setVolume(safeVolume(id, level)) }

    suspend fun stepVolume(id: String, delta: Int) {
        val cur = byId.value[id]?.volume?.level ?: return
        act(id, { api.volume(id, VolumeRequest(delta = delta)) }) { setVolume(safeVolume(id, cur + delta)) }
    }

    suspend fun setMute(id: String, mute: Boolean) {
        val muted = byId.value[id]?.volume?.muted ?: false
        act(id, { api.volume(id, VolumeRequest(mute = mute)) }) { if (muted != mute) key("MUTE") }
    }

    suspend fun setBass(id: String, level: Int) = act(id, { api.bass(id, LevelRequest(level)) }) { setBass(level) }

    suspend fun key(id: String, key: String) = act(id, { api.key(id, KeyRequest(key)) }) { key(key) }

    suspend fun power(id: String, on: Boolean) {
        val standby = byId.value[id]?.standby ?: true
        act(id, { api.power(id, PowerRequest(on)) }) { if (on == standby) key("POWER") }
    }

    suspend fun togglePlay(id: String) {
        val d = byId.value[id] ?: return
        if (d.standby) power(id, true) else key(id, "PLAY_PAUSE")
    }

    suspend fun source(id: String, source: String, account: String?) =
        act(id, { api.source(id, SourceRequest(source, account)) }) { selectSource(source, account) }

    suspend fun rename(id: String, name: String) = act(id, { api.rename(id, NameRequest(name)) }) { setName(name) }

    suspend fun playPreset(id: String, slot: Int) = act(id, { api.playPreset(id, slot) }) { playPreset(slot) }

    suspend fun storeCurrentAsPreset(id: String, slot: Int) =
        act(id, { api.storePreset(id, slot, PresetRequest(fromNowPlaying = true)) }) { storeCurrentAsPreset(slot) }

    // Server-only: station presets and playback need the stream proxy.

    private fun requireServer(): TouchHubClient = client ?: throw IllegalStateException(NO_SERVER)

    suspend fun storeStationPreset(id: String, slot: Int, stationId: String) =
        put(requireServer().api.storePreset(id, slot, PresetRequest(stationId = stationId)))

    suspend fun clearPreset(id: String, slot: Int) = put(requireServer().api.clearPreset(id, slot))

    suspend fun playStation(id: String, stationId: String) = put(requireServer().api.play(id, StationRequest(stationId)))

    /**
     * Plays any URL: through the server (it adds the station and proxies
     * https, playlists and HLS) or, without server, directly via UPnP.
     */
    suspend fun playUrl(id: String, url: String, name: String? = null) {
        val c = client
        if (c != null) {
            val st = c.api.saveStation(Station(name = name ?: url, streamUrl = url))
            put(c.api.play(id, StationRequest(st.id)))
        } else {
            direct(id).playUrl(url)
        }
    }

    /** Direct-mode zone (the server uses stored groups instead). */
    suspend fun formZone(masterId: String, memberIds: List<String>) {
        val members = memberIds.mapNotNull { m -> byId.value[m]?.let { it.deviceId to it.host } }.toMap()
        direct(masterId).setZone(masterId, members)
    }

    /** The speakers that play what [id] plays: the zone's leader first. */
    fun playSet(id: String, all: Map<String, Device> = byId.value): List<String> {
        for (d in all.values) {
            val z = d.zone ?: continue
            if (z.role != "master") continue
            val members = z.members.map { it.deviceId }.filter { it != d.deviceId }
            // A silent leader only sends an input (TV, AUX) and is not listed.
            if (d.deviceId == id || id in members) return if (z.leaderSilent) members else listOf(d.deviceId) + members
        }
        val own = all[id]?.zone
        if (own?.role == "member" && own.master != null) return listOf(own.master!!, id)
        return listOf(id)
    }

    /**
     * Lets exactly [ids] play what [id] plays: speakers join as a zone,
     * leaving out the leading one moves the playback (server only; an input
     * like TV stays on its speaker, which only sends at volume 0).
     * Returns a speaker that plays afterwards, [id] if it still does.
     */
    suspend fun setSpeakers(id: String, ids: List<String>): String {
        val now = playSet(id)
        val c = client
        val master = if (c != null) {
            val r = c.api.speakers(id, io.github.mortendnk.touchhub.network.SpeakersRequest(ids))
            r.deviceIds.firstOrNull { it == id } ?: r.deviceIds.firstOrNull() ?: r.master
        } else {
            val lead = now.first()
            check(lead in ids) { NO_SERVER }
            now.drop(1).filter { it !in ids }.forEach { m ->
                direct(lead).removeZoneSlave(lead, m, byId.value[m]?.host.orEmpty())
            }
            val add = ids.filter { it != lead && it !in now }
            if (add.isNotEmpty()) formZone(lead, now.drop(1).filter { it in ids } + add)
            lead
        }
        (now + ids).distinct().forEach { runCatching { refresh(it) } }
        return master
    }

    suspend fun networkInfo(id: String): Map<String, String> = direct(id).networkInfo()

    // Bluetooth, speaker settings and play everywhere work in both modes.

    suspend fun bluetooth(id: String, action: String) =
        act(id, { api.bluetooth(id, BluetoothRequest(action)) }) { bluetooth(action) }

    suspend fun settings(id: String): SpeakerSettings {
        val c = client
        if (c != null) return c.api.settings(id)
        val d = byId.value[id] ?: error("unknown speaker")
        return direct(id).settings(d.profile)
    }

    suspend fun changeSettings(id: String, req: SettingsRequest): SpeakerSettings {
        val c = client
        if (c != null) return c.api.changeSettings(id, req)
        val dc = direct(id)
        if (req.clockEnabled != null || req.clockFormat != null) dc.setClock(req.clockEnabled, req.clockFormat?.let { it == "24" })
        if (req.syncClock == true) dc.setClockTimeNow()
        req.autoOff?.let { dc.setAutoOff(it) }
        req.auxName?.let { dc.renameAux(it) }
        return settings(id)
    }

    suspend fun party(id: String) {
        val c = client
        if (c != null) {
            put(c.api.party(id))
        } else {
            formZone(id, byId.value.values.filter { it.online && it.deviceId != id }.map { it.deviceId })
        }
    }

    // Server only: the stream proxy, the gong and quiet hours live there.

    suspend fun recents(id: String): List<RecentItem> = requireServer().api.recents(id)

    suspend fun playRecent(id: String, index: Int) = put(requireServer().api.playRecent(id, IndexRequest(index)))

    suspend fun chime(id: String) = put(requireServer().api.notify(id, NotifyRequest()))

    suspend fun copyPresets(id: String, targets: List<String>) = requireServer().api.copyPresets(id, CopyPresetsRequest(targets))

    suspend fun quietHours(): QuietHoursState = requireServer().api.quietHours()

    suspend fun setQuietHours(q: QuietHours): QuietHoursState = requireServer().api.setQuietHours(q)

    suspend fun refresh(id: String) {
        val c = client
        if (c != null) put(c.api.refresh(id)) else runCatching { direct(id).read() }.onSuccess { put(it) }
    }

    suspend fun addHost(host: String) {
        val c = client
        if (c != null) {
            put(c.api.addDevice(io.github.mortendnk.touchhub.network.HostRequest(host)))
        } else {
            settingsRepo.addDirectHost(host)
            readDirect(host)
        }
    }

    companion object {
        const val NO_SERVER = "needs the TouchHub server"

        /** Reconnects to the server before the app falls back to direct control. */
        const val QUIET_RETRIES = 3
    }
}
