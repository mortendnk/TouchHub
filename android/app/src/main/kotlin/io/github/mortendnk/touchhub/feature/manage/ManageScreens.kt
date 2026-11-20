package io.github.mortendnk.touchhub.feature.manage

import android.content.Context
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.ArrowForward
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import dagger.hilt.android.lifecycle.HiltViewModel
import dagger.hilt.android.qualifiers.ApplicationContext
import io.github.mortendnk.touchhub.Messages
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.AppSettings
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.device.SoundTouchClient
import io.github.mortendnk.touchhub.model.Backup
import io.github.mortendnk.touchhub.model.Health
import io.github.mortendnk.touchhub.model.LogEntry
import io.github.mortendnk.touchhub.model.MigrationResult
import io.github.mortendnk.touchhub.model.ScanResult
import io.github.mortendnk.touchhub.network.MigrationRequest
import io.github.mortendnk.touchhub.ui.SafeSlider
import io.github.mortendnk.touchhub.ui.SectionCard
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltViewModel
class ManageViewModel @Inject constructor(
    val repo: SpeakerRepository,
    private val messages: Messages,
    private val selection: Selection,
    private val settingsRepo: SettingsRepository,
    @ApplicationContext private val context: Context,
    private val files: io.github.mortendnk.touchhub.share.FileShare,
) : ViewModel() {
    val status = repo.status
    val devices = repo.devices
    val settings = settingsRepo.settings.stateIn(viewModelScope, SharingStarted.Eagerly, AppSettings())
    val health = MutableStateFlow<Health?>(null)
    val backups = MutableStateFlow<List<Backup>>(emptyList())
    val logs = MutableStateFlow<List<LogEntry>>(emptyList())
    val scan = MutableStateFlow<ScanResult?>(null)
    val migration = MutableStateFlow<MigrationResult?>(null)
    val busy = MutableStateFlow(false)
    val quiet = MutableStateFlow<io.github.mortendnk.touchhub.model.QuietHoursState?>(null)

    fun load() = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch
        health.value = runCatching { api.health() }.getOrNull()
        backups.value = runCatching { api.backups() }.getOrDefault(emptyList())
        logs.value = runCatching { api.logs(100) }.getOrDefault(emptyList())
        quiet.value = runCatching { api.quietHours() }.getOrNull()
    }

    fun addDevice(host: String) = messages.run { repo.addHost(host.trim()) }

    fun setQuietHours(q: io.github.mortendnk.touchhub.model.QuietHours) = messages.run {
        quiet.value = repo.setQuietHours(q)
        messages.show(context.getString(R.string.saved))
    }

    fun backupNow() = messages.run {
        repo.server()?.api?.backupNow() ?: error(SpeakerRepository.NO_SERVER)
        messages.show(context.getString(R.string.backup_done))
        load()
    }

    fun scan(host: String) = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch messages.show(context.getString(R.string.needs_server))
        busy.value = true
        migration.value = null
        scan.value = runCatching { api.scan(MigrationRequest(host)) }.onFailure { messages.show(it.message ?: "") }.getOrNull()
        busy.value = false
    }

    fun migrate(host: String) = viewModelScope.launch {
        val api = repo.server()?.api ?: return@launch
        busy.value = true
        migration.value = runCatching { api.migrate(MigrationRequest(host)) }.onFailure { messages.show(it.message ?: "") }.getOrNull()
        scan.value = runCatching { api.scan(MigrationRequest(host)) }.getOrNull()
        busy.value = false
    }

    /** Plays a file from the phone on the selected speaker (UPnP + local HTTP). */
    fun playFile(uri: Uri) = messages.run {
        val d = selection.current.value ?: error(context.getString(R.string.error_no_device))
        files.play(d, uri)
        messages.show(context.getString(R.string.file_playing, d.name))
    }

    fun setMaxVolume(v: Int) = viewModelScope.launch { settingsRepo.setMaxVolume(v) }
    fun setDynamic(on: Boolean) = viewModelScope.launch { settingsRepo.setDynamicColor(on) }
    fun disconnect() = viewModelScope.launch { settingsRepo.reset() }
    fun useServer(url: String, key: String) = viewModelScope.launch { settingsRepo.useServer(url, key) }

    /** Wi-Fi setup: the phone is connected to the speaker's own access point. */
    fun wifiSetup(ssid: String, password: String) = messages.run {
        // The setup network has no internet, so Android would send the
        // request over mobile data: bind it to the Wi-Fi network.
        val cm = context.getSystemService(android.net.ConnectivityManager::class.java)
        @Suppress("DEPRECATION")
        val wifi = cm.allNetworks.firstOrNull { cm.getNetworkCapabilities(it)?.hasTransport(android.net.NetworkCapabilities.TRANSPORT_WIFI) == true }
        val base = okhttp3.OkHttpClient.Builder().apply { wifi?.let { socketFactory(it.socketFactory) } }.build()
        // The speaker is the gateway of its setup network: 192.168.1.1 on the
        // SoundTouch 30 (first generation), 192.0.2.1 on newer models.
        val gateway = wifi?.let { n -> cm.getLinkProperties(n)?.routes?.firstOrNull { it.isDefaultRoute && it.gateway != null }?.gateway?.hostAddress }
        val hosts = listOfNotNull(gateway, "192.168.1.1", "192.0.2.1").distinct()
        var reached = false
        for (host in hosts) {
            try {
                SoundTouchClient(host, base = base).addWirelessProfile(ssid, password)
                reached = true
            } catch (e: java.net.ConnectException) {
                continue
            } catch (e: java.net.NoRouteToHostException) {
                continue
            } catch (e: java.net.SocketTimeoutException) {
                // A read timeout means the request arrived: the speaker leaves
                // its setup network to try the new one and does not answer.
                if (e.message.orEmpty().contains("connect", ignoreCase = true)) continue
                reached = true
            } catch (e: java.io.IOException) {
                // The speaker answered with an error (wrong data): show it; a
                // dropped connection after sending counts as sent.
                if (e.message.orEmpty().startsWith("/addWirelessProfile")) throw e
                reached = true
            }
            break
        }
        if (!reached) error(context.getString(R.string.wifi_not_reached))
        messages.show(context.getString(R.string.wifi_sent))
    }

}

@Composable
fun ManageScreen(onSettings: () -> Unit, onMigration: () -> Unit, onWifiSetup: () -> Unit, vm: ManageViewModel = hiltViewModel()) {
    val status by vm.status.collectAsStateWithLifecycle()
    val health by vm.health.collectAsStateWithLifecycle()
    val backups by vm.backups.collectAsStateWithLifecycle()
    val logs by vm.logs.collectAsStateWithLifecycle()
    var host by remember { mutableStateOf("") }
    val picker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri -> uri?.let(vm::playFile) }

    LaunchedEffect(status.serverReachable) { vm.load() }

    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        SectionCard(title = stringResource(R.string.connection)) {
            Text(
                when {
                    status.serverReachable -> stringResource(R.string.connected_server, health?.version ?: "")
                    status.direct -> stringResource(R.string.connected_direct)
                    else -> stringResource(R.string.connecting)
                },
            )
            health?.let { Text(stringResource(R.string.health_devices, it.devicesOnline, it.devices), color = MaterialTheme.colorScheme.onSurfaceVariant) }
            NavRow(stringResource(R.string.settings), onSettings)
        }

        SectionCard(title = stringResource(R.string.add_device)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(
                    host, { host = it },
                    label = { Text(stringResource(R.string.ip_address)) },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                    modifier = Modifier.weight(1f),
                )
                TextButton(onClick = { vm.addDevice(host); host = "" }, enabled = host.isNotBlank()) { Text(stringResource(R.string.add)) }
            }
            NavRow(stringResource(R.string.wifi_setup), onWifiSetup)
            if (status.serverReachable) NavRow(stringResource(R.string.migration), onMigration)
        }

        SectionCard(title = stringResource(R.string.play_file)) {
            Text(stringResource(R.string.play_file_hint), color = MaterialTheme.colorScheme.onSurfaceVariant)
            OutlinedButton(onClick = { picker.launch(arrayOf("audio/*")) }, modifier = Modifier.padding(top = 8.dp)) { Text(stringResource(R.string.choose_file)) }
        }

        if (status.serverReachable) {
            QuietHoursCard(vm)
            SectionCard(title = stringResource(R.string.backups), action = { TextButton(onClick = vm::backupNow) { Text(stringResource(R.string.backup_now)) } }) {
                if (backups.isEmpty()) Text(stringResource(R.string.no_backups), color = MaterialTheme.colorScheme.onSurfaceVariant)
                backups.take(8).forEach { b -> Text("#${b.id} · ${b.deviceId} · ${b.reason} · ${b.createdAt.take(16).replace('T', ' ')}", style = MaterialTheme.typography.bodyMedium) }
            }
            SectionCard(title = stringResource(R.string.logs)) {
                logs.take(40).forEach { l ->
                    Text("${l.time.substring(11, 19)} ${l.level} ${l.message} ${l.attrs?.entries?.joinToString(" ") { "${it.key}=${it.value}" }.orEmpty()}", style = MaterialTheme.typography.bodyMedium)
                }
            }
        }
    }
}

@Composable
private fun NavRow(label: String, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(label) },
        trailingContent = { Icon(Icons.AutoMirrored.Outlined.ArrowForward, null) },
        modifier = Modifier.clickable(onClick = onClick),
    )
}

@Composable
private fun SubScreen(title: String, onBack: () -> Unit, content: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Outlined.ArrowBack, stringResource(R.string.back)) }
            Text(title, style = MaterialTheme.typography.titleLarge)
        }
        content()
    }
}

@Composable
fun SettingsScreen(onBack: () -> Unit, vm: ManageViewModel = hiltViewModel()) {
    val s by vm.settings.collectAsStateWithLifecycle()
    var url by remember(s.serverUrl) { mutableStateOf(s.serverUrl) }
    var key by remember(s.apiKey) { mutableStateOf(s.apiKey) }
    SubScreen(stringResource(R.string.settings), onBack) {
        SectionCard(title = stringResource(R.string.onboarding_server)) {
            OutlinedTextField(url, { url = it }, label = { Text(stringResource(R.string.server_address)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
            OutlinedTextField(key, { key = it }, label = { Text(stringResource(R.string.api_key)) }, singleLine = true, visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth().padding(top = 8.dp))
            Button(onClick = { vm.useServer(url, key) }, modifier = Modifier.padding(top = 8.dp), enabled = url.isNotBlank() && key.isNotBlank()) { Text(stringResource(R.string.save)) }
        }
        SectionCard(title = stringResource(R.string.safety)) {
            Text(stringResource(R.string.max_volume_hint, s.maxVolume), color = MaterialTheme.colorScheme.onSurfaceVariant)
            SafeSlider(s.maxVolume, vm::setMaxVolume, stringResource(R.string.max_volume), min = 10, max = 100, step = 5)
        }
        SectionCard(title = stringResource(R.string.appearance)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.dynamic_color), Modifier.weight(1f))
                Switch(checked = s.dynamicColor, onCheckedChange = vm::setDynamic)
            }
        }
        OutlinedButton(onClick = vm::disconnect) { Text(stringResource(R.string.reset_app)) }
    }
}

@Composable
fun MigrationScreen(onBack: () -> Unit, vm: ManageViewModel = hiltViewModel()) {
    val devices by vm.devices.collectAsStateWithLifecycle()
    val scan by vm.scan.collectAsStateWithLifecycle()
    val result by vm.migration.collectAsStateWithLifecycle()
    val busy by vm.busy.collectAsStateWithLifecycle()
    var host by remember { mutableStateOf("") }
    var confirm by remember { mutableStateOf(false) }

    SubScreen(stringResource(R.string.migration), onBack) {
        Text(stringResource(R.string.migration_intro), color = MaterialTheme.colorScheme.onSurfaceVariant)
        devices.filter { it.margeState != "touchhub" }.forEach { d ->
            ListItem(headlineContent = { Text(d.name) }, supportingContent = { Text("${d.host} · ${d.margeState ?: "?"}") }, modifier = Modifier.clickable { host = d.host })
        }
        OutlinedTextField(host, { host = it }, label = { Text(stringResource(R.string.ip_address)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        Button(onClick = { vm.scan(host) }, enabled = host.isNotBlank() && !busy) { Text(stringResource(R.string.check)) }
        scan?.let { s ->
            SectionCard(title = s.report.name.ifEmpty { host }) {
                Text("${s.report.type} · ${s.report.firmware.substringBefore(' ')}")
                Text(stringResource(R.string.migration_state, s.state))
                Text(stringResource(R.string.migration_methods, s.methods.orEmpty().joinToString()))
                s.notes.orEmpty().forEach { Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                if (s.recommended == "usb") Text(stringResource(R.string.migration_usb), color = MaterialTheme.colorScheme.error)
                if (s.state != "touchhub" && s.firmwareOk && s.recommended != "usb") {
                    Button(onClick = { confirm = true }, enabled = !busy, modifier = Modifier.padding(top = 8.dp)) { Text(stringResource(R.string.migrate)) }
                }
            }
        }
        if (busy) Text(stringResource(R.string.migration_running))
        result?.let { r ->
            SectionCard(title = stringResource(R.string.result, r.status)) {
                r.axes.orEmpty().forEach { a -> Text("${if (a.ok) "✓" else "✗"} ${a.name}: ${a.detail}") }
                r.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
            }
        }
    }

    if (confirm) {
        androidx.compose.material3.AlertDialog(
            onDismissRequest = { confirm = false },
            title = { Text(stringResource(R.string.migrate)) },
            text = { Text(stringResource(R.string.migration_confirm)) },
            confirmButton = { TextButton(onClick = { confirm = false; vm.migrate(host) }) { Text(stringResource(R.string.migrate)) } },
            dismissButton = { TextButton(onClick = { confirm = false }) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@Composable
fun WifiSetupScreen(onBack: () -> Unit, vm: ManageViewModel = hiltViewModel()) {
    var ssid by remember { mutableStateOf("") }
    var password by remember { mutableStateOf("") }
    SubScreen(stringResource(R.string.wifi_setup), onBack) {
        Text(stringResource(R.string.wifi_steps), color = MaterialTheme.colorScheme.onSurfaceVariant)
        OutlinedTextField(ssid, { ssid = it }, label = { Text(stringResource(R.string.wifi_ssid)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        OutlinedTextField(password, { password = it }, label = { Text(stringResource(R.string.wifi_password)) }, singleLine = true, visualTransformation = PasswordVisualTransformation(), modifier = Modifier.fillMaxWidth())
        Button(onClick = { vm.wifiSetup(ssid, password) }, enabled = ssid.isNotBlank()) { Text(stringResource(R.string.wifi_send)) }
    }
}


@Composable
private fun QuietHoursCard(vm: ManageViewModel) {
    val state by vm.quiet.collectAsStateWithLifecycle()
    val st = state ?: return
    var q by remember(st) { mutableStateOf(st.quietHours) }
    SectionCard(title = stringResource(R.string.quiet_hours)) {
        Text(stringResource(R.string.quiet_hours_hint), color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (st.active) Text(stringResource(R.string.quiet_active) + ": " + st.maxVolumeNow, color = MaterialTheme.colorScheme.primary)
        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(top = 8.dp)) {
            Text(stringResource(R.string.quiet_hours), Modifier.weight(1f))
            Switch(checked = q.enabled, onCheckedChange = { q = q.copy(enabled = it) })
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(q.start, { q = q.copy(start = it.take(5)) }, label = { Text(stringResource(R.string.quiet_from)) }, singleLine = true, modifier = Modifier.weight(1f))
            OutlinedTextField(q.end, { q = q.copy(end = it.take(5)) }, label = { Text(stringResource(R.string.quiet_to)) }, singleLine = true, modifier = Modifier.weight(1f))
        }
        Text(stringResource(R.string.quiet_max) + ": " + q.maxVolume, modifier = Modifier.padding(top = 8.dp))
        SafeSlider(q.maxVolume, { q = q.copy(maxVolume = it) }, stringResource(R.string.quiet_max))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.quiet_enforce), Modifier.weight(1f))
            Switch(checked = q.enforce, onCheckedChange = { q = q.copy(enforce = it) })
        }
        TextButton(onClick = { vm.setQuietHours(q) }, enabled = q != st.quietHours) { Text(stringResource(R.string.save)) }
    }
}
