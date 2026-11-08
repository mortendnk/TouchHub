package io.github.mortendnk.touchhub

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import dagger.hilt.android.AndroidEntryPoint
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.data.AppSettings
import io.github.mortendnk.touchhub.ui.TouchHubTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import javax.inject.Inject

@AndroidEntryPoint
class MainActivity : ComponentActivity() {
    @Inject lateinit var settings: SettingsRepository
    @Inject lateinit var repo: SpeakerRepository
    @Inject lateinit var selection: Selection
    @Inject lateinit var messages: Messages

    /** Tab requested by a deep link or shortcut. */
    private val openTab = MutableStateFlow<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        setContent {
            val s by settings.settings.collectAsStateWithLifecycle(initialValue = null)
            val tab by openTab.collectAsStateWithLifecycle()
            TouchHubTheme(dynamicColor = s?.dynamicColor ?: true) {
                AppRoot(settings = s ?: AppSettings(), openTab = tab, onTabOpened = { openTab.value = null })
            }
        }
        handle(intent)
    }

    @androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
    override fun onStart() {
        super.onStart()
        // Connecting a controller starts the media session (notification,
        // lock screen, volume keys) for the selected speaker.
        if (controller == null) {
            val token = androidx.media3.session.SessionToken(this, android.content.ComponentName(this, io.github.mortendnk.touchhub.media.PlaybackService::class.java))
            controller = androidx.media3.session.MediaController.Builder(this, token).buildAsync()
        }
    }

    override fun onDestroy() {
        controller?.let { androidx.media3.session.MediaController.releaseFuture(it) }
        controller = null
        super.onDestroy()
    }

    private var controller: com.google.common.util.concurrent.ListenableFuture<androidx.media3.session.MediaController>? = null

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handle(intent)
    }

    private fun handle(intent: Intent?) {
        if (intent?.action == android.provider.MediaStore.INTENT_ACTION_MEDIA_PLAY_FROM_SEARCH) {
            val query = intent.getStringExtra(android.app.SearchManager.QUERY).orEmpty()
            lifecycleScope.launch { playFromSearch(query) }
            return
        }
        val uri = intent?.data ?: return
        if (uri.scheme != "touchhub") return
        lifecycleScope.launch { handleDeepLink(uri) }
    }

    /**
     * touchhub://preset/3?device=Esszimmer, touchhub://scene/TV-Modus,
     * touchhub://play?device=Esszimmer, touchhub://open/radio
     */
    private suspend fun handleDeepLink(uri: Uri) {
        when (uri.host) {
            "open" -> openTab.value = uri.pathSegments.firstOrNull()
            "preset" -> {
                val slot = uri.pathSegments.firstOrNull()?.toIntOrNull() ?: return
                val device = awaitDevice(uri.getQueryParameter("device")) ?: return messages.show(getString(R.string.error_no_device))
                selection.pick(device.deviceId)
                messages.run { repo.playPreset(device.deviceId, slot) }
            }
            "play" -> {
                val device = awaitDevice(uri.getQueryParameter("device")) ?: return
                messages.run { repo.togglePlay(device.deviceId) }
            }
            "scene" -> {
                val name = uri.pathSegments.firstOrNull() ?: return
                messages.run {
                    val c = withTimeoutOrNull(5_000) { while (repo.server() == null) kotlinx.coroutines.delay(200); repo.server() }
                        ?: error(getString(R.string.needs_server))
                    val scene = c.api.scenes().firstOrNull { it.name.equals(name, true) } ?: error(getString(R.string.error_no_scene, name))
                    val res = c.api.runScene(scene.id)
                    messages.show(if (res.ok) getString(R.string.scene_done, scene.name) else getString(R.string.scene_failed, scene.name))
                }
            }
        }
    }

    /** Voice search: a favorite station by name, else resume the selected speaker. */
    private suspend fun playFromSearch(query: String) {
        val device = awaitDevice(null) ?: return
        messages.run {
            val favorites = repo.server()?.api?.stations(favorites = true) ?: repo.cachedFavorites()
            val station = favorites.firstOrNull { query.isNotBlank() && it.name.contains(query, ignoreCase = true) }
            if (station != null) repo.playStation(device.deviceId, station.id) else repo.togglePlay(device.deviceId)
        }
    }

    /** Waits briefly for the device list (the app may just have started). */
    private suspend fun awaitDevice(ref: String?) = withTimeoutOrNull(6_000) {
        var d = selection.find(ref)
        while (d == null) {
            repo.devices.first { it.isNotEmpty() }
            kotlinx.coroutines.delay(200)
            d = selection.find(ref)
        }
        d
    }
}
