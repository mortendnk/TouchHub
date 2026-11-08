package io.github.mortendnk.touchhub

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.LibraryMusic
import androidx.compose.material.icons.outlined.Radio
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Speaker
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.windowsizeclass.ExperimentalMaterial3WindowSizeClassApi
import androidx.compose.material3.windowsizeclass.WindowWidthSizeClass
import androidx.compose.material3.windowsizeclass.calculateWindowSizeClass
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.activity.compose.LocalActivity
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import dagger.hilt.android.lifecycle.HiltViewModel
import io.github.mortendnk.touchhub.data.AppSettings
import io.github.mortendnk.touchhub.data.Mode
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.feature.manage.ManageScreen
import io.github.mortendnk.touchhub.feature.manage.MigrationScreen
import io.github.mortendnk.touchhub.feature.manage.SettingsScreen
import io.github.mortendnk.touchhub.feature.manage.WifiSetupScreen
import io.github.mortendnk.touchhub.feature.onboarding.OnboardingScreen
import io.github.mortendnk.touchhub.feature.radio.RadioScreen
import io.github.mortendnk.touchhub.feature.scenes.ScenesScreen
import io.github.mortendnk.touchhub.feature.speakers.SpeakersScreen
import javax.inject.Inject

@HiltViewModel
class MainViewModel @Inject constructor(val repo: SpeakerRepository, val messages: Messages) : ViewModel()

private data class Tab(val route: String, val label: Int, val icon: ImageVector)

private val tabs = listOf(
    Tab("speakers", R.string.nav_speakers, Icons.Outlined.Speaker),
    Tab("radio", R.string.nav_radio, Icons.Outlined.Radio),
    Tab("music", R.string.nav_music, Icons.Outlined.LibraryMusic),
    Tab("scenes", R.string.nav_scenes, Icons.Outlined.AutoAwesome),
    Tab("manage", R.string.nav_manage, Icons.Outlined.Settings),
)

@OptIn(ExperimentalMaterial3WindowSizeClassApi::class)
@Composable
fun AppRoot(settings: AppSettings, openTab: String?, onTabOpened: () -> Unit, vm: MainViewModel = hiltViewModel()) {
    if (settings.mode == Mode.UNSET) {
        OnboardingScreen()
        return
    }

    val nav = rememberNavController()
    val snackbar = remember { SnackbarHostState() }
    val status by vm.repo.status.collectAsStateWithLifecycle()
    val activity = LocalActivity.current
    val wide = activity != null && calculateWindowSizeClass(activity).widthSizeClass != WindowWidthSizeClass.Compact
    val backStack by nav.currentBackStackEntryAsState()
    val route = backStack?.destination?.route

    LaunchedEffect(Unit) { vm.messages.flow.collect { snackbar.showSnackbar(it) } }
    LaunchedEffect(openTab) {
        if (openTab != null && tabs.any { it.route == openTab }) {
            nav.navigate(openTab) { popUpTo(nav.graph.findStartDestination().id) { saveState = true }; launchSingleTop = true; restoreState = true }
            onTabOpened()
        }
    }

    fun go(r: String) = nav.navigate(r) {
        popUpTo(nav.graph.findStartDestination().id) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbar) },
        bottomBar = {
            if (!wide) {
                Column {
                if (route != "settings" && route != "migration" && route != "wifi") io.github.mortendnk.touchhub.player.MiniPlayer()
                NavigationBar {
                    tabs.forEach { t ->
                        NavigationBarItem(
                            selected = route == t.route,
                            onClick = { go(t.route) },
                            icon = { Icon(t.icon, contentDescription = null) },
                            label = { Text(stringResource(t.label), maxLines = 1) },
                        )
                    }
                }
                }
            }
        },
    ) { padding ->
        Row(Modifier.fillMaxSize().padding(padding)) {
            if (wide) {
                NavigationRail {
                    tabs.forEach { t ->
                        NavigationRailItem(
                            selected = route == t.route,
                            onClick = { go(t.route) },
                            icon = { Icon(t.icon, contentDescription = null) },
                            label = { Text(stringResource(t.label)) },
                        )
                    }
                }
            }
            Column(Modifier.fillMaxSize()) {
                if (settings.mode == Mode.SERVER && !status.serverReachable) {
                    Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) {
                        Text(
                            stringResource(R.string.server_unreachable_direct),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.error,
                        )
                    }
                }
                NavHost(nav, startDestination = "speakers", modifier = Modifier.fillMaxSize()) {
                    composable("speakers") { SpeakersScreen(wide = wide) }
                    composable("radio") { RadioScreen() }
                    composable("music") { io.github.mortendnk.touchhub.feature.music.MusicScreen() }
                    composable("scenes") { ScenesScreen() }
                    composable("manage") {
                        ManageScreen(
                            onSettings = { nav.navigate("settings") },
                            onMigration = { nav.navigate("migration") },
                            onWifiSetup = { nav.navigate("wifi") },
                        )
                    }
                    composable("settings") { SettingsScreen(onBack = { nav.popBackStack() }) }
                    composable("migration") { MigrationScreen(onBack = { nav.popBackStack() }) }
                    composable("wifi") { WifiSetupScreen(onBack = { nav.popBackStack() }) }
                }
            }
        }
    }
}
