package io.github.mortendnk.touchhub.feature.onboarding

import androidx.core.net.toUri
import android.net.Uri
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Router
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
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
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import dagger.hilt.android.lifecycle.HiltViewModel
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.data.FoundService
import io.github.mortendnk.touchhub.data.NsdBrowser
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.network.TouchHubClient
import io.github.mortendnk.touchhub.network.apiMessage
import io.github.mortendnk.touchhub.ui.SectionCard
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class OnboardingState(
    val url: String = "",
    val key: String = "",
    val busy: Boolean = false,
    val error: String? = null,
)

@HiltViewModel
class OnboardingViewModel @Inject constructor(
    private val settings: SettingsRepository,
    nsd: NsdBrowser,
) : ViewModel() {
    val state = MutableStateFlow(OnboardingState())

    /** TouchHub servers announced via mDNS (_touchhub._tcp). */
    val found = nsd.browse("_touchhub._tcp").catch { emit(emptyList()) }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    fun pick(s: FoundService) = state.update { it.copy(url = "http://${s.host}:${s.port}") }

    fun setUrl(v: String) = state.update { it.copy(url = v, error = null) }

    fun setKey(v: String) = state.update { it.copy(key = v, error = null) }

    /** QR code from the web UI: touchhub://setup?url=...&key=... */
    fun scanned(text: String) {
        val uri = runCatching { text.toUri() }.getOrNull() ?: return
        val url = uri.getQueryParameter("url")
        val key = uri.getQueryParameter("key")
        if (uri.scheme == "touchhub" && url != null && key != null) {
            state.update { it.copy(url = url, key = key, error = null) }
            connect()
        } else {
            state.update { it.copy(error = text) }
        }
    }

    fun connect() {
        val s = state.value
        state.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            val url = SettingsRepository.normalizeUrl(s.url)
            runCatching {
                val c = TouchHubClient(url, s.key.trim())
                c.api.health()
                c.api.devices() // checks the key
            }.onSuccess {
                settings.useServer(url, s.key)
            }.onFailure { e ->
                state.update { it.copy(busy = false, error = e.apiMessage()) }
            }
        }
    }

    fun direct() = viewModelScope.launch { settings.useDirect() }
}

@Composable
fun OnboardingScreen(vm: OnboardingViewModel = hiltViewModel()) {
    val s by vm.state.collectAsStateWithLifecycle()
    val found by vm.found.collectAsStateWithLifecycle()
    val scanner = androidx.activity.compose.rememberLauncherForActivityResult(ScanContract()) { r -> r.contents?.let(vm::scanned) }

    Column(
        Modifier.fillMaxSize().safeDrawingPadding().verticalScroll(rememberScrollState()).padding(20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Column(Modifier.widthIn(max = 520.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Text(stringResource(R.string.onboarding_title), style = MaterialTheme.typography.displaySmall)
            Text(stringResource(R.string.onboarding_intro), color = MaterialTheme.colorScheme.onSurfaceVariant)

            SectionCard(title = stringResource(R.string.onboarding_found)) {
                if (found.isEmpty()) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CircularProgressIndicator(Modifier.padding(end = 12.dp).height(20.dp))
                        Text(stringResource(R.string.onboarding_searching), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                found.forEach { f ->
                    Row(
                        Modifier.fillMaxWidth().clickable { vm.pick(f) }.padding(vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(Icons.Outlined.Router, contentDescription = null)
                        Column(Modifier.padding(start = 12.dp)) {
                            Text(f.name)
                            Text("${f.host}:${f.port}", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }

            SectionCard(title = stringResource(R.string.onboarding_server)) {
                OutlinedTextField(
                    value = s.url,
                    onValueChange = vm::setUrl,
                    label = { Text(stringResource(R.string.server_address)) },
                    placeholder = { Text("192.168.178.109") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(8.dp))
                OutlinedTextField(
                    value = s.key,
                    onValueChange = vm::setKey,
                    label = { Text(stringResource(R.string.api_key)) },
                    singleLine = true,
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.fillMaxWidth(),
                )
                s.error?.let { Text(it, color = MaterialTheme.colorScheme.error, modifier = Modifier.padding(top = 8.dp)) }
                Row(Modifier.padding(top = 12.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = vm::connect, enabled = !s.busy && s.url.isNotBlank() && s.key.isNotBlank()) {
                        Text(stringResource(R.string.connect))
                    }
                    OutlinedButton(onClick = {
                        scanner.launch(ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setBeepEnabled(false).setOrientationLocked(false))
                    }) {
                        Icon(Icons.Outlined.QrCodeScanner, contentDescription = null)
                        Text(stringResource(R.string.scan_qr), Modifier.padding(start = 8.dp))
                    }
                }
            }

            TextButton(onClick = { vm.direct() }, modifier = Modifier.fillMaxWidth()) {
                Text(stringResource(R.string.use_direct_mode))
            }
            Text(stringResource(R.string.direct_mode_hint), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}
