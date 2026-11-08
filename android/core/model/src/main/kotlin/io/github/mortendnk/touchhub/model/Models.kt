package io.github.mortendnk.touchhub.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement

/** JSON settings shared by the server client and the tests. */
val TouchHubJson = Json {
    ignoreUnknownKeys = true
    explicitNulls = false
    encodeDefaults = false
    coerceInputValues = true
}

@Serializable
data class NowPlaying(
    val source: String = "",
    @SerialName("source_account") val sourceAccount: String? = null,
    val status: String? = null,
    val standby: Boolean = true,
    @SerialName("item_name") val itemName: String? = null,
    val station: String? = null,
    val track: String? = null,
    val artist: String? = null,
    val album: String? = null,
    @SerialName("art_url") val artUrl: String? = null,
    val location: String? = null,
    val presetable: Boolean = false,
    @SerialName("station_id") val stationId: String? = null,
    @SerialName("stream_title") val streamTitle: String? = null,
) {
    val isPlaying: Boolean get() = !standby && (status == "PLAY_STATE" || status == "BUFFERING_STATE")
}

@Serializable
data class VolumeState(val level: Int = 0, val muted: Boolean = false)

@Serializable
data class BassState(
    val level: Int = 0,
    val min: Int = 0,
    val max: Int = 0,
    val default: Int = 0,
    val available: Boolean = false,
)

@Serializable
data class ResolvedStation(
    val name: String? = null,
    @SerialName("stream_url") val streamUrl: String? = null,
    @SerialName("image_url") val imageUrl: String? = null,
    val via: String? = null,
)

@Serializable
data class Preset(
    val slot: Int,
    val source: String = "",
    val type: String? = null,
    val name: String = "",
    val location: String? = null,
    val station: ResolvedStation? = null,
    @SerialName("station_id") val stationId: String? = null,
)

@Serializable
data class SourceStatus(
    val source: String,
    val account: String? = null,
    val status: String = "",
    val label: String? = null,
) {
    val ready: Boolean get() = status == "READY"
}

@Serializable
data class ZoneMember(@SerialName("device_id") val deviceId: String, val ip: String? = null)

@Serializable
data class ZoneState(
    val role: String = "standalone",
    val master: String? = null,
    val members: List<ZoneMember> = emptyList(),
)

@Serializable
data class ModelProfile(val key: String = "generic", val name: String = "", val features: List<String>? = null) {
    fun has(feature: String) = features?.contains(feature) == true
}

@Serializable
data class Range(val value: Int = 0, val min: Int = 0, val max: Int = 0, val step: Int = 1)

@Serializable
data class ProState(
    @SerialName("audio_mode") val audioMode: String? = null,
    @SerialName("audio_modes") val audioModes: List<String>? = null,
    @SerialName("av_sync_delay") val avSyncDelay: Int? = null,
    val bass: Range? = null,
    val treble: Range? = null,
    @SerialName("center_level") val centerLevel: Range? = null,
    @SerialName("rear_level") val rearLevel: Range? = null,
    @SerialName("cec_mode") val cecMode: String? = null,
    @SerialName("hdmi_assignment") val hdmiAssignment: String? = null,
    @SerialName("rear_speakers") val rearSpeakers: Boolean? = null,
    @SerialName("bass_module") val bassModule: Boolean? = null,
)

/** A speaker as the app sees it, from the server or read directly. */
@Serializable
data class Device(
    @SerialName("device_id") val deviceId: String,
    val name: String = "",
    val type: String = "",
    val host: String = "",
    @SerialName("http_port") val httpPort: Int = 8090,
    val online: Boolean = false,
    val live: Boolean = false,
    val firmware: String? = null,
    @SerialName("firmware_ok") val firmwareOk: Boolean = true,
    @SerialName("marge_url") val margeUrl: String? = null,
    @SerialName("marge_state") val margeState: String? = null,
    val profile: ModelProfile = ModelProfile(),
    val sources: List<SourceStatus>? = null,
    @SerialName("now_playing") val nowPlaying: NowPlaying? = null,
    val volume: VolumeState? = null,
    val bass: BassState? = null,
    val presets: List<Preset> = emptyList(),
    val zone: ZoneState? = null,
    val pro: ProState? = null,
    @SerialName("telnet_reachable") val telnet: Boolean = false,
    @SerialName("ssh_open") val ssh: Boolean = false,
) {
    val standby: Boolean get() = nowPlaying?.standby ?: true
    fun preset(slot: Int): Preset? = presets.firstOrNull { it.slot == slot }
}

@Serializable
data class Station(
    val id: String = "",
    val name: String = "",
    @SerialName("stream_url") val streamUrl: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    val homepage: String? = null,
    val country: String? = null,
    val tags: String? = null,
    val codec: String? = null,
    val hls: Boolean = false,
    val source: String? = null,
    val favorite: Boolean = false,
    @SerialName("proxy_url") val proxyUrl: String? = null,
    @SerialName("stream_title") val streamTitle: String? = null,
)

@Serializable
data class Group(
    val id: Long = 0,
    val name: String,
    @SerialName("master_id") val masterId: String,
    val members: List<String>,
    val persistent: Boolean = false,
    val active: Boolean = false,
    val formed: Boolean = false,
)

@Serializable
data class SceneAction(
    @SerialName("device_id") val deviceId: String,
    val power: Boolean? = null,
    val source: String? = null,
    @SerialName("source_account") val sourceAccount: String? = null,
    val preset: Int? = null,
    @SerialName("station_id") val stationId: String? = null,
    val volume: Int? = null,
    @SerialName("audio_mode") val audioMode: String? = null,
)

@Serializable
data class Scene(val id: Long = 0, val name: String, val actions: List<SceneAction> = emptyList())

@Serializable
data class SceneStep(@SerialName("device_id") val deviceId: String, val name: String = "", val ok: Boolean, val detail: String? = null)

@Serializable
data class SceneResult(val ok: Boolean, val steps: List<SceneStep> = emptyList())

@Serializable
data class Axis(val name: String, val ok: Boolean, val detail: String = "")

@Serializable
data class ScanReport(
    @SerialName("device_id") val deviceId: String = "",
    val name: String = "",
    val type: String = "",
    val firmware: String = "",
)

@Serializable
data class ScanResult(
    val report: ScanReport = ScanReport(),
    val state: String = "",
    val methods: List<String>? = null,
    val recommended: String = "",
    @SerialName("firmware_ok") val firmwareOk: Boolean = true,
    val notes: List<String>? = null,
)

@Serializable
data class MigrationResult(
    @SerialName("run_id") val runId: Long = 0,
    @SerialName("device_id") val deviceId: String = "",
    val method: String = "",
    val status: String = "",
    @SerialName("backup_id") val backupId: Long = 0,
    val axes: List<Axis>? = null,
    val next: List<String>? = null,
    val error: String? = null,
)

@Serializable
data class Health(
    val status: String = "",
    val version: String = "",
    @SerialName("public_url") val publicUrl: String = "",
    @SerialName("uptime_seconds") val uptimeSeconds: Long = 0,
    val devices: Int = 0,
    @SerialName("devices_online") val devicesOnline: Int = 0,
)

@Serializable
data class LogEntry(val time: String, val level: String, val message: String, val attrs: Map<String, String>? = null)

@Serializable
data class Backup(
    val id: Long,
    @SerialName("device_id") val deviceId: String,
    val reason: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class Event(
    val type: String,
    @SerialName("device_id") val deviceId: String? = null,
    val data: JsonElement? = null,
)

@Serializable
data class Timer(
    val id: Long = 0,
    val kind: String,
    @SerialName("device_id") val deviceId: String,
    val at: String? = null,
    val time: String? = null,
    val days: List<Int>? = null,
    val preset: Int? = null,
    @SerialName("station_id") val stationId: String? = null,
    val volume: Int? = null,
    val fade: Int? = null,
    val enabled: Boolean = true,
)

/** Speaker settings of the former Bose app (GET /devices/{id}/settings). */
@Serializable
data class SpeakerSettings(
    val clock: ClockSettings? = null,
    @SerialName("auto_off") val autoOff: Boolean? = null,
    @SerialName("aux_name") val auxName: String? = null,
    @SerialName("start_volume") val startVolume: Int = 0,
    val bluetooth: BluetoothSettings? = null,
    val network: NetworkSettings? = null,
    val components: List<Component> = emptyList(),
)

@Serializable
data class ClockSettings(
    val enabled: Boolean = false,
    val format: String = "24",
    val brightness: Int = 70,
    @SerialName("time_zone") val timeZone: String? = null,
    @SerialName("device_time") val deviceTime: String? = null,
)

@Serializable
data class BluetoothSettings(val mac: String? = null, val ready: Boolean = false, val active: Boolean = false)

@Serializable
data class NetworkSettings(
    val ssid: String? = null,
    val signal: String? = null,
    @SerialName("frequency_mhz") val frequencyMhz: Int? = null,
    val ip: String? = null,
    val mac: String? = null,
)

@Serializable
data class Component(val category: String = "", val version: String? = null, val serial: String? = null)

@Serializable
data class RecentItem(
    val index: Int = 0,
    val name: String = "",
    val source: String = "",
    @SerialName("source_account") val sourceAccount: String? = null,
    @SerialName("played_at") val playedAt: String = "",
    val playable: Boolean = false,
)

/** Every field is always sent: the server must never see a missing time. */
@OptIn(kotlinx.serialization.ExperimentalSerializationApi::class)
@Serializable
data class QuietHours(
    @kotlinx.serialization.EncodeDefault val enabled: Boolean = true,
    @kotlinx.serialization.EncodeDefault val start: String = "22:00",
    @kotlinx.serialization.EncodeDefault val end: String = "07:00",
    @kotlinx.serialization.EncodeDefault @SerialName("max_volume") val maxVolume: Int = 20,
    @kotlinx.serialization.EncodeDefault val enforce: Boolean = false,
)

@Serializable
data class QuietHoursState(
    @SerialName("quiet_hours") val quietHours: QuietHours = QuietHours(),
    val active: Boolean = false,
    @SerialName("max_volume_now") val maxVolumeNow: Int = 100,
)

@Serializable
data class LibrarySource(val id: String = "", val name: String = "", val kind: String = "local", val writable: Boolean = false)

@Serializable
data class LibraryItem(
    val id: String = "",
    val title: String = "",
    val container: Boolean = false,
    val artist: String? = null,
    val album: String? = null,
)

@Serializable
data class QueueTrack(val id: String = "", val title: String = "", val artist: String? = null)

@Serializable
data class QueueState(
    val active: Boolean = false,
    val position: Int = 0,
    val tracks: List<QueueTrack> = emptyList(),
    val shuffle: Boolean = false,
    val repeat: String = "off",
)
