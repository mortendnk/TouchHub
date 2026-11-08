package io.github.mortendnk.touchhub.tile

import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import dagger.hilt.android.AndroidEntryPoint
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SpeakerRepository
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import javax.inject.Inject

/** Quick settings tile: play/pause on the favorite (or selected) speaker. */
@AndroidEntryPoint
class PlayPauseTileService : TileService() {
    @Inject lateinit var selection: Selection
    @Inject lateinit var repo: SpeakerRepository
    @Inject lateinit var messages: Messages

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var watch: Job? = null

    override fun onStartListening() {
        watch = scope.launch {
            selection.current.collect { d ->
                val tile = qsTile ?: return@collect
                tile.label = d?.name ?: getString(io.github.mortendnk.touchhub.R.string.tile_label)
                if (android.os.Build.VERSION.SDK_INT >= 29) tile.subtitle = d?.nowPlaying?.let { np -> if (np.standby) getString(io.github.mortendnk.touchhub.R.string.standby) else io.github.mortendnk.touchhub.feature.speakers.playingText(this@PlayPauseTileService, np) }
                tile.state = when {
                    d == null || !d.online -> Tile.STATE_UNAVAILABLE
                    d.nowPlaying?.isPlaying == true -> Tile.STATE_ACTIVE
                    else -> Tile.STATE_INACTIVE
                }
                tile.updateTile()
            }
        }
    }

    override fun onStopListening() {
        watch?.cancel()
    }

    override fun onClick() {
        val d = selection.current.value ?: return
        messages.run { repo.togglePlay(d.deviceId) }
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }
}
