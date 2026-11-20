package io.github.mortendnk.touchhub.media

import androidx.core.net.toUri
import android.app.PendingIntent
import android.content.Intent
import android.net.Uri
import android.os.Looper
import androidx.media3.common.DeviceInfo
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import androidx.media3.common.Player
import androidx.media3.common.SimpleBasePlayer
import androidx.media3.common.util.UnstableApi
import androidx.media3.session.LibraryResult
import androidx.media3.session.MediaLibraryService
import androidx.media3.session.MediaSession
import com.google.common.collect.ImmutableList
import com.google.common.util.concurrent.Futures
import com.google.common.util.concurrent.ListenableFuture
import com.google.common.util.concurrent.SettableFuture
import dagger.hilt.android.AndroidEntryPoint
import io.github.mortendnk.touchhub.MainActivity
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.Station
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import javax.inject.Inject

/**
 * Media session for the selected speaker: notification, lock screen,
 * headset buttons, Wear (through the notification), system volume keys
 * (remote playback) and Android Auto browsing of presets and favorites.
 * Nothing plays on the phone; every command goes to the speaker.
 */
@UnstableApi
@AndroidEntryPoint
class PlaybackService : MediaLibraryService() {
    @Inject lateinit var repo: SpeakerRepository
    @Inject lateinit var selection: Selection
    @Inject lateinit var messages: Messages

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var session: MediaLibrarySession? = null
    private lateinit var player: SpeakerPlayer

    override fun onCreate() {
        super.onCreate()
        player = SpeakerPlayer(Looper.getMainLooper(), this)
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        session = MediaLibrarySession.Builder(this, player, LibraryCallback()).setSessionActivity(open).build()
        scope.launch { selection.current.collect { player.show(it) } }
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo): MediaLibrarySession? = session

    /**
     * The app was swiped away: no notification any more. The speaker keeps
     * playing; the session starts again when the app is opened.
     */
    override fun onTaskRemoved(rootIntent: Intent?) {
        session?.release()
        session = null
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        scope.cancel()
        session?.release()
        player.release()
        super.onDestroy()
    }

    fun command(block: suspend (Device) -> Unit) {
        val d = selection.current.value ?: return
        messages.run { block(d) }
    }

    /** Volume keys: every speaker that plays along moves by the same amount. */
    fun volumeBy(delta: Int) = command { d ->
        repo.playSet(d.deviceId).forEach { id -> repo.stepVolume(id, delta) }
    }

    private inner class LibraryCallback : MediaLibrarySession.Callback {
        private val root = MediaItem.Builder().setMediaId(ROOT)
            .setMediaMetadata(MediaMetadata.Builder().setIsBrowsable(true).setIsPlayable(false).setTitle("TouchHub").build()).build()

        override fun onGetLibraryRoot(session: MediaLibrarySession, browser: MediaSession.ControllerInfo, params: LibraryParams?): ListenableFuture<LibraryResult<MediaItem>> =
            Futures.immediateFuture(LibraryResult.ofItem(root, params))

        override fun onGetChildren(
            session: MediaLibrarySession,
            browser: MediaSession.ControllerInfo,
            parentId: String,
            page: Int,
            pageSize: Int,
            params: LibraryParams?,
        ): ListenableFuture<LibraryResult<ImmutableList<MediaItem>>> {
            val future = SettableFuture.create<LibraryResult<ImmutableList<MediaItem>>>()
            scope.launch {
                val items = when (parentId) {
                    ROOT -> listOf(folder(PRESETS, getString(io.github.mortendnk.touchhub.R.string.presets)), folder(FAVORITES, getString(io.github.mortendnk.touchhub.R.string.favorites)))
                    PRESETS -> selection.current.value?.presets.orEmpty().map { p ->
                        playable("preset:${p.slot}", "${p.slot}  ${p.name}", p.station?.imageUrl)
                    }
                    FAVORITES -> favorites().map { playable("station:${it.id}", it.name, it.imageUrl) }
                    else -> emptyList()
                }
                future.set(LibraryResult.ofItemList(ImmutableList.copyOf(items), params))
            }
            return future
        }

        override fun onAddMediaItems(
            mediaSession: MediaSession,
            controller: MediaSession.ControllerInfo,
            mediaItems: MutableList<MediaItem>,
        ): ListenableFuture<MutableList<MediaItem>> {
            // Android Auto / assistants pick an item: play it on the speaker.
            mediaItems.firstOrNull()?.mediaId?.let { id ->
                command { d ->
                    when {
                        id.startsWith("preset:") -> repo.playPreset(d.deviceId, id.removePrefix("preset:").toInt())
                        id.startsWith("station:") -> repo.playStation(d.deviceId, id.removePrefix("station:"))
                    }
                }
            }
            return Futures.immediateFuture(mediaItems)
        }

        private suspend fun favorites(): List<Station> =
            runCatching { repo.server()?.api?.stations(favorites = true) }.getOrNull() ?: repo.cachedFavorites()

        private fun folder(id: String, title: String) = MediaItem.Builder().setMediaId(id)
            .setMediaMetadata(MediaMetadata.Builder().setTitle(title).setIsBrowsable(true).setIsPlayable(false).build()).build()

        private fun playable(id: String, title: String, art: String?) = MediaItem.Builder().setMediaId(id)
            .setMediaMetadata(
                MediaMetadata.Builder().setTitle(title).setIsBrowsable(false).setIsPlayable(true)
                    .apply { if (art != null) setArtworkUri(art.toUri()) }.build(),
            ).build()
    }

    companion object {
        const val ROOT = "root"
        const val PRESETS = "presets"
        const val FAVORITES = "favorites"
    }
}

/**
 * A Player that mirrors a remote speaker. State comes from [show]; commands
 * are forwarded to the speaker through the service.
 */
@UnstableApi
class SpeakerPlayer(looper: Looper, private val service: PlaybackService) : SimpleBasePlayer(looper) {
    private var device: Device? = null

    fun show(d: Device?) {
        device = d
        invalidateState()
    }

    override fun getState(): State {
        val d = device
        val np = d?.nowPlaying
        val active = d != null && np != null && !np.standby
        val commands = Player.Commands.Builder()
            .addAll(
                Player.COMMAND_PLAY_PAUSE,
                Player.COMMAND_STOP,
                Player.COMMAND_SEEK_TO_NEXT,
                Player.COMMAND_SEEK_TO_PREVIOUS,
                Player.COMMAND_GET_CURRENT_MEDIA_ITEM,
                Player.COMMAND_GET_METADATA,
                Player.COMMAND_GET_DEVICE_VOLUME,
                Player.COMMAND_SET_DEVICE_VOLUME_WITH_FLAGS,
                Player.COMMAND_ADJUST_DEVICE_VOLUME_WITH_FLAGS,
                Player.COMMAND_SET_MEDIA_ITEM,
            ).build()

        val builder = State.Builder()
            .setAvailableCommands(commands)
            .setDeviceInfo(DeviceInfo.Builder(DeviceInfo.PLAYBACK_TYPE_REMOTE).setMinVolume(0).setMaxVolume(100).build())
            .setDeviceVolume(d?.volume?.level ?: 0)
            .setIsDeviceMuted(d?.volume?.muted ?: false)
            .setPlayWhenReady(np?.isPlaying == true, Player.PLAY_WHEN_READY_CHANGE_REASON_REMOTE)
            .setPlaybackState(if (active) Player.STATE_READY else Player.STATE_IDLE)

        if (d != null) {
            val title = when {
                np == null || np.standby -> d.name
                else -> io.github.mortendnk.touchhub.feature.speakers.playingText(service, np)
            }
            val meta = MediaMetadata.Builder()
                .setTitle(title)
                .setArtist(np?.streamTitle ?: np?.artist ?: d.name)
                .setStation(np?.station)
                .apply { np?.artUrl?.let { setArtworkUri(it.toUri()) } }
                .build()
            val item = MediaItemData.Builder(d.deviceId).setMediaItem(MediaItem.Builder().setMediaId(d.deviceId).setMediaMetadata(meta).build()).build()
            builder.setPlaylist(listOf(item)).setCurrentMediaItemIndex(0)
        }
        return builder.build()
    }

    override fun handleSetPlayWhenReady(playWhenReady: Boolean): ListenableFuture<*> {
        service.command { d ->
            val playing = d.nowPlaying?.isPlaying == true
            if (playWhenReady != playing) service.repo.togglePlay(d.deviceId)
        }
        return Futures.immediateVoidFuture()
    }

    override fun handleStop(): ListenableFuture<*> {
        service.command { service.repo.power(it.deviceId, false) }
        return Futures.immediateVoidFuture()
    }

    override fun handleSeek(mediaItemIndex: Int, positionMs: Long, seekCommand: Int): ListenableFuture<*> {
        val key = if (seekCommand == Player.COMMAND_SEEK_TO_PREVIOUS || seekCommand == Player.COMMAND_SEEK_TO_PREVIOUS_MEDIA_ITEM) "PREV_TRACK" else "NEXT_TRACK"
        service.command { service.repo.key(it.deviceId, key) }
        return Futures.immediateVoidFuture()
    }

    // Volume keys: one step per press, never a jump (the repository caps too).
    // In a group every speaker moves by the same amount, the gaps stay.
    override fun handleSetDeviceVolume(deviceVolume: Int, flags: Int): ListenableFuture<*> {
        val cur = device?.volume?.level ?: return Futures.immediateVoidFuture()
        if (deviceVolume != cur) service.volumeBy(deviceVolume - cur)
        return Futures.immediateVoidFuture()
    }

    override fun handleIncreaseDeviceVolume(flags: Int): ListenableFuture<*> {
        service.volumeBy(2)
        return Futures.immediateVoidFuture()
    }

    override fun handleDecreaseDeviceVolume(flags: Int): ListenableFuture<*> {
        service.volumeBy(-2)
        return Futures.immediateVoidFuture()
    }

    override fun handleSetDeviceMuted(muted: Boolean, flags: Int): ListenableFuture<*> {
        service.command { service.repo.setMute(it.deviceId, muted) }
        return Futures.immediateVoidFuture()
    }
}
