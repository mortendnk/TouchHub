package io.github.mortendnk.touchhub.network

import io.github.mortendnk.touchhub.model.Backup
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.Group
import io.github.mortendnk.touchhub.model.Health
import io.github.mortendnk.touchhub.model.LibraryItem
import io.github.mortendnk.touchhub.model.LibrarySource
import io.github.mortendnk.touchhub.model.LogEntry
import io.github.mortendnk.touchhub.model.MigrationResult
import io.github.mortendnk.touchhub.model.QuietHours
import io.github.mortendnk.touchhub.model.QuietHoursState
import io.github.mortendnk.touchhub.model.QueueState
import io.github.mortendnk.touchhub.model.RecentItem
import io.github.mortendnk.touchhub.model.ScanResult
import io.github.mortendnk.touchhub.model.Scene
import io.github.mortendnk.touchhub.model.SceneResult
import io.github.mortendnk.touchhub.model.SpeakerSettings
import io.github.mortendnk.touchhub.model.Station
import io.github.mortendnk.touchhub.model.Timer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query

@Serializable
data class HostRequest(val host: String)

@Serializable
data class VolumeRequest(val level: Int? = null, val delta: Int? = null, val mute: Boolean? = null)

@Serializable
data class LevelRequest(val level: Int)

@Serializable
data class KeyRequest(val key: String)

@Serializable
data class PowerRequest(val on: Boolean)

@Serializable
data class SourceRequest(val source: String, @SerialName("source_account") val sourceAccount: String? = null)

@Serializable
data class NameRequest(val name: String)

@Serializable
data class StationRequest(@SerialName("station_id") val stationId: String)

@Serializable
data class PresetRequest(
    @SerialName("station_id") val stationId: String? = null,
    @SerialName("from_now_playing") val fromNowPlaying: Boolean? = null,
)

@Serializable
data class StationPatch(val name: String? = null, val favorite: Boolean? = null)

@Serializable
data class AudioRequest(@SerialName("audio_mode") val audioMode: String? = null, @SerialName("av_sync_delay") val avSyncDelay: Int? = null)

@Serializable
data class ToneRequest(val bass: Int? = null, val treble: Int? = null)

@Serializable
data class LevelsRequest(val center: Int? = null, val rear: Int? = null)

@Serializable
data class CecRequest(val mode: String)

@Serializable
data class HdmiRequest(val assignment: String)

@Serializable
data class MigrationRequest(val host: String)

@Serializable
data class TvModeRequest(val name: String? = null)

@Serializable
data class OkResponse(val ok: Boolean = true)

@Serializable
data class SettingsRequest(
    @SerialName("clock_enabled") val clockEnabled: Boolean? = null,
    @SerialName("clock_format") val clockFormat: String? = null,
    @SerialName("clock_brightness") val clockBrightness: Int? = null,
    @SerialName("sync_clock") val syncClock: Boolean? = null,
    @SerialName("auto_off") val autoOff: Boolean? = null,
    @SerialName("aux_name") val auxName: String? = null,
    @SerialName("start_volume") val startVolume: Int? = null,
)

@Serializable
data class HandoffRequest(val to: String)

@Serializable
data class BluetoothRequest(val action: String)

@Serializable
data class LibraryPlayRequest(val source: String, val container: String, val item: String? = null)

@Serializable
data class QueueRequest(val action: String)

@Serializable
data class AnnounceRequest(@SerialName("device_ids") val deviceIds: List<String>? = null, val volume: Int? = null)

@Serializable
data class IndexRequest(val index: Int)

@Serializable
data class NotifyRequest(val url: String? = null, val volume: Int? = null)

@Serializable
data class CopyPresetsRequest(val targets: List<String>)

@Serializable
data class CopyPresetsResult(@SerialName("device_id") val deviceId: String = "", val copied: Int = 0, val error: String? = null)

/** TouchHub API v1 (see server/internal/api/openapi.yaml). */
interface TouchHubApi {
    @GET("system/health") suspend fun health(): Health
    @GET("system/logs") suspend fun logs(@Query("limit") limit: Int = 200): List<LogEntry>

    @GET("devices") suspend fun devices(): List<Device>
    @POST("devices") suspend fun addDevice(@Body body: HostRequest): Device
    @POST("devices/{id}/refresh") suspend fun refresh(@Path("id") id: String): Device
    @POST("devices/{id}/volume") suspend fun volume(@Path("id") id: String, @Body body: VolumeRequest): Device
    @POST("devices/{id}/bass") suspend fun bass(@Path("id") id: String, @Body body: LevelRequest): Device
    @POST("devices/{id}/key") suspend fun key(@Path("id") id: String, @Body body: KeyRequest): Device
    @POST("devices/{id}/power") suspend fun power(@Path("id") id: String, @Body body: PowerRequest): Device
    @POST("devices/{id}/source") suspend fun source(@Path("id") id: String, @Body body: SourceRequest): Device
    @POST("devices/{id}/name") suspend fun rename(@Path("id") id: String, @Body body: NameRequest): Device
    @POST("devices/{id}/play") suspend fun play(@Path("id") id: String, @Body body: StationRequest): Device
    @PUT("devices/{id}/presets/{slot}") suspend fun storePreset(@Path("id") id: String, @Path("slot") slot: Int, @Body body: PresetRequest): Device
    @DELETE("devices/{id}/presets/{slot}") suspend fun clearPreset(@Path("id") id: String, @Path("slot") slot: Int): Device
    @POST("devices/{id}/presets/{slot}/play") suspend fun playPreset(@Path("id") id: String, @Path("slot") slot: Int): Device
    @POST("devices/{id}/audio") suspend fun audio(@Path("id") id: String, @Body body: AudioRequest): Device
    @POST("devices/{id}/tone") suspend fun tone(@Path("id") id: String, @Body body: ToneRequest): Device
    @POST("devices/{id}/levels") suspend fun levels(@Path("id") id: String, @Body body: LevelsRequest): Device
    @POST("devices/{id}/cec") suspend fun cec(@Path("id") id: String, @Body body: CecRequest): Device
    @POST("devices/{id}/hdmi") suspend fun hdmi(@Path("id") id: String, @Body body: HdmiRequest): Device
    @GET("devices/{id}/settings") suspend fun settings(@Path("id") id: String): SpeakerSettings
    @PATCH("devices/{id}/settings") suspend fun changeSettings(@Path("id") id: String, @Body body: SettingsRequest): SpeakerSettings
    @POST("devices/{id}/bluetooth") suspend fun bluetooth(@Path("id") id: String, @Body body: BluetoothRequest): Device
    @GET("devices/{id}/recents") suspend fun recents(@Path("id") id: String): List<RecentItem>
    @POST("devices/{id}/recents/play") suspend fun playRecent(@Path("id") id: String, @Body body: IndexRequest): Device
    @POST("devices/{id}/notify") suspend fun notify(@Path("id") id: String, @Body body: NotifyRequest): Device
    @POST("devices/{id}/party") suspend fun party(@Path("id") id: String): Device
    @POST("devices/{id}/handoff") suspend fun handoff(@Path("id") id: String, @Body body: HandoffRequest): Device
    @POST("devices/{id}/presets/copy") suspend fun copyPresets(@Path("id") id: String, @Body body: CopyPresetsRequest): List<CopyPresetsResult>

    @GET("radio/search") suspend fun search(
        @Query("name") name: String?,
        @Query("country") country: String? = null,
        @Query("tag") tag: String? = null,
        @Query("limit") limit: Int = 40,
    ): List<Station>

    @GET("stations") suspend fun stations(@Query("favorites") favorites: Boolean = false): List<Station>
    @POST("stations") suspend fun saveStation(@Body station: Station): Station
    @PATCH("stations/{id}") suspend fun patchStation(@Path("id") id: String, @Body body: StationPatch): Station

    @GET("groups") suspend fun groups(): List<Group>
    @POST("groups") suspend fun createGroup(@Body group: Group): Group
    @DELETE("groups/{id}") suspend fun deleteGroup(@Path("id") id: Long): OkResponse
    @POST("groups/{id}/apply") suspend fun applyGroup(@Path("id") id: Long): Group
    @POST("groups/{id}/dissolve") suspend fun dissolveGroup(@Path("id") id: Long): Group
    @POST("groups/{id}/volume") suspend fun groupVolume(@Path("id") id: Long, @Body body: LevelRequest): Group

    @GET("scenes") suspend fun scenes(): List<Scene>
    @POST("scenes/tv-mode") suspend fun createTvMode(@Body body: TvModeRequest): Scene
    @POST("scenes/{id}/run") suspend fun runScene(@Path("id") id: Long): SceneResult

    @GET("timers") suspend fun timers(): List<Timer>
    @POST("timers") suspend fun createTimer(@Body timer: Timer): Timer
    @DELETE("timers/{id}") suspend fun deleteTimer(@Path("id") id: Long): OkResponse

    @POST("migration/scan") suspend fun scan(@Body body: MigrationRequest): ScanResult
    @POST("migration/start") suspend fun migrate(@Body body: MigrationRequest): MigrationResult
    @GET("backups") suspend fun backups(@Query("device_id") deviceId: String? = null): List<Backup>
    @POST("system/backup") suspend fun backupNow(): OkResponse
    @GET("system/quiet-hours") suspend fun quietHours(): QuietHoursState
    @POST("announce") suspend fun announce(@Body body: AnnounceRequest): Map<String, List<String>>
    @GET("library/sources") suspend fun librarySources(@Query("refresh") refresh: String? = null): List<LibrarySource>
    @GET("library/browse") suspend fun libraryBrowse(@Query("source") source: String, @Query("id") id: String): List<LibraryItem>
    @POST("devices/{id}/library/play") suspend fun libraryPlay(@Path("id") id: String, @Body body: LibraryPlayRequest): Device
    @GET("devices/{id}/queue") suspend fun queue(@Path("id") id: String): QueueState
    @POST("devices/{id}/queue") suspend fun queueAction(@Path("id") id: String, @Body body: QueueRequest): Device
    @PUT("system/quiet-hours") suspend fun setQuietHours(@Body body: QuietHours): QuietHoursState
}
