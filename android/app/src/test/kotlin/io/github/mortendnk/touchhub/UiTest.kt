package io.github.mortendnk.touchhub

import android.app.Application
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.click
import androidx.compose.ui.test.swipeRight
import androidx.compose.ui.unit.dp
import androidx.room.Room
import androidx.test.core.app.ApplicationProvider
import androidx.work.testing.WorkManagerTestInitHelper
import androidx.compose.material.icons.outlined.Speaker
import androidx.compose.material3.NavigationBarItem
import com.github.takahirom.roborazzi.captureRoboImage
import io.github.mortendnk.touchhub.data.CacheDatabase
import io.github.mortendnk.touchhub.data.NsdBrowser
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.feature.speakers.DeviceDetail
import io.github.mortendnk.touchhub.feature.speakers.SpeakersViewModel
import io.github.mortendnk.touchhub.model.BassState
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.ModelProfile
import io.github.mortendnk.touchhub.model.NowPlaying
import io.github.mortendnk.touchhub.model.Preset
import io.github.mortendnk.touchhub.model.SourceStatus
import io.github.mortendnk.touchhub.model.VolumeState
import io.github.mortendnk.touchhub.model.ZoneState
import io.github.mortendnk.touchhub.ui.SafeSlider
import io.github.mortendnk.touchhub.ui.TouchHubTheme
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(application = Application::class, qualifiers = "de-w411dp-h891dp-xxhdpi")
class UiTest {
    @get:Rule val compose = createComposeRule()

    /** D24: a tap on the track must never change the volume, a drag of the knob does. */
    @Test fun volumeSliderIgnoresTapsAndFollowsDrags() {
        val commits = mutableListOf<Int>()
        compose.setContent {
            TouchHubTheme {
                SafeSlider(30, { commits += it }, "Lautstärke", Modifier.width(300.dp))
            }
        }

        // Tap near the right end of the track (would be ~95 % on a plain slider).
        compose.onNodeWithContentDescription("Lautstärke").performTouchInput { click(centerRight.copy(x = width * 0.95f)) }
        compose.mainClock.advanceTimeBy(500)
        compose.waitForIdle()
        assertTrue("tap changed the volume: $commits", commits.isEmpty())

        // Drag from the knob (at 30 %) a little to the right.
        compose.onNodeWithContentDescription("Lautstärke").performTouchInput {
            swipeRight(startX = width * 0.30f, endX = width * 0.45f, durationMillis = 300)
        }
        compose.mainClock.advanceTimeBy(500)
        compose.waitForIdle()
        assertTrue("drag did not commit", commits.isNotEmpty())
        val last = commits.last()
        assertTrue("drag result $last should be a moderate raise", last in 35..55)
    }

    private val st300 = Device(
        deviceId = "04A316000300",
        name = "Wohnzimmer",
        type = "SoundTouch 300",
        host = "192.168.178.26",
        online = true,
        profile = ModelProfile("st300", "SoundTouch 300", listOf("volume", "presets", "tv")),
        sources = listOf(SourceStatus("PRODUCT", "TV", "READY"), SourceStatus("LOCAL_INTERNET_RADIO", null, "READY")),
        nowPlaying = NowPlaying(source = "LOCAL_INTERNET_RADIO", status = "PLAY_STATE", standby = false, station = "Radio BOB!", streamTitle = "AC/DC - Thunderstruck"),
        volume = VolumeState(18, false),
        bass = BassState(available = false),
        presets = listOf(
            Preset(1, "LOCAL_INTERNET_RADIO", name = "Radio BOB!"),
            Preset(2, "LOCAL_INTERNET_RADIO", name = "Sunshine Live"),
            Preset(3, "LOCAL_INTERNET_RADIO", name = "DR P3"),
            Preset(4, "LOCAL_INTERNET_RADIO", name = "NDR 90,3"),
            Preset(6, "LOCAL_INTERNET_RADIO", name = "bigFM"),
        ),
        zone = ZoneState("standalone"),
    )

    private fun viewModel(): Pair<SpeakersViewModel, SpeakerRepository> {
        val ctx = ApplicationProvider.getApplicationContext<Application>()
        WorkManagerTestInitHelper.initializeTestWorkManager(ctx)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val db = Room.inMemoryDatabaseBuilder(ctx, CacheDatabase::class.java).allowMainThreadQueries().build()
        val settings = SettingsRepository(ctx)
        val repo = SpeakerRepository(settings, db.dao(), NsdBrowser(ctx), scope)
        val selection = Selection(repo, settings, scope)
        val vm = SpeakersViewModel(repo, selection, Messages(scope), settings, androidx.work.WorkManager.getInstance(ctx))
        return vm to repo
    }

    private fun deviceScreen(dark: Boolean, name: String) {
        val (vm, repo) = viewModel()
        repo.showForTest(listOf(st300))
        compose.setContent {
            TouchHubTheme(darkTheme = dark) {
                Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                    DeviceDetail(st300, vm)
                }
            }
        }
        // Now playing and preset 1.
        compose.onAllNodesWithText("Radio BOB!").assertCountEquals(2) // now playing and preset 1
        compose.onNodeWithText("AC/DC - Thunderstruck").assertExists()
        compose.onNodeWithText("Sunshine Live").assertExists()
        compose.onNodeWithText("Leer").assertExists() // preset 5
        compose.onRoot().captureRoboImage("build/outputs/roborazzi/$name.png")
    }

    @Test fun deviceScreenLight() = deviceScreen(dark = false, name = "device_light")

    @Test fun deviceScreenDark() = deviceScreen(dark = true, name = "device_dark")

    @Test fun deepLinkFindsDevicesByName() {
        val (_, repo) = viewModel()
        repo.showForTest(listOf(st300, st300.copy(deviceId = "F45EAB000020", name = "Esszimmer")))
        val ctx = ApplicationProvider.getApplicationContext<Application>()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val selection = Selection(repo, SettingsRepository(ctx), scope)
        assertEquals("F45EAB000020", selection.find("esszimmer")?.deviceId)
        assertEquals("04A316000300", selection.find("Wohn")?.deviceId)
    }

    @Test fun miniPlayerDark() {
        val ctx = ApplicationProvider.getApplicationContext<Application>()
        val (_, repo) = viewModel()
        repo.showForTest(listOf(st300))
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Unconfined)
        val player = io.github.mortendnk.touchhub.player.PlayerViewModel(repo, Selection(repo, SettingsRepository(ctx), scope), Messages(scope))
        compose.setContent {
            TouchHubTheme(darkTheme = true) {
                Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                    androidx.compose.foundation.layout.Column {
                        androidx.compose.foundation.layout.Spacer(Modifier.weight(1f))
                        io.github.mortendnk.touchhub.player.MiniPlayer(player)
                        androidx.compose.material3.NavigationBar {
                            listOf("Hören", "Radio", "Musik", "Räume", "Verwalten").forEachIndexed { i, label ->
                                NavigationBarItem(
                                    selected = i == 0, onClick = {},
                                    icon = { androidx.compose.material3.Icon(androidx.compose.material.icons.Icons.Outlined.Speaker, null) },
                                    label = { androidx.compose.material3.Text(label, maxLines = 1) },
                                )
                            }
                        }
                    }
                }
            }
        }
        compose.onNodeWithText("Radio BOB!").assertExists()
        compose.onRoot().captureRoboImage("build/outputs/roborazzi/mini_player_dark.png")
    }
}
