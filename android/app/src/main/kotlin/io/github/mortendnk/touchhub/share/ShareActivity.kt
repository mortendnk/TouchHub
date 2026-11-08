package io.github.mortendnk.touchhub.share

import androidx.core.net.toUri
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ListItem
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import dagger.hilt.android.AndroidEntryPoint
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.network.apiMessage
import io.github.mortendnk.touchhub.ui.TouchHubTheme
import kotlinx.coroutines.launch
import javax.inject.Inject

/**
 * "Send to SoundTouch": a shared Spotify link opens Spotify (playback then
 * goes through Spotify Connect), a shared audio URL plays through the
 * TouchHub stream proxy (or directly via UPnP), a shared audio file is
 * served from the phone.
 */
@AndroidEntryPoint
class ShareActivity : ComponentActivity() {
    @Inject lateinit var repo: SpeakerRepository
    @Inject lateinit var files: FileShare

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val text = intent.getStringExtra(Intent.EXTRA_TEXT)
        @Suppress("DEPRECATION")
        val stream: Uri? = intent.getParcelableExtra(Intent.EXTRA_STREAM)
        val url = text?.let { Regex("https?://\\S+").find(it)?.value }

        if (url != null && url.contains("open.spotify.com")) {
            // Spotify plays via Spotify Connect on the speaker; hand the link to Spotify.
            startActivity(Intent(Intent.ACTION_VIEW, url.toUri()).setPackage("com.spotify.music").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            toast(getString(R.string.share_spotify))
            finish()
            return
        }

        setContent {
            val devices by repo.devices.collectAsStateWithLifecycle()
            TouchHubTheme {
                AlertDialog(
                    onDismissRequest = { finish() },
                    title = { Text(stringResource(R.string.share_title)) },
                    text = {
                        Column {
                            Text(url ?: stream?.lastPathSegment.orEmpty(), Modifier.padding(bottom = 8.dp))
                            if (devices.isEmpty()) Text(stringResource(R.string.no_devices))
                            devices.filter { it.online }.forEach { d ->
                                ListItem(headlineContent = { Text(d.name) }, modifier = Modifier.clickable { send(d, url, stream) })
                            }
                        }
                    },
                    confirmButton = { TextButton(onClick = { finish() }) { Text(stringResource(R.string.cancel)) } },
                )
            }
        }
    }

    private fun send(d: Device, url: String?, stream: Uri?) {
        lifecycleScope.launch {
            runCatching {
                when {
                    url != null -> repo.playUrl(d.deviceId, url)
                    stream != null -> files.play(d, stream)
                }
            }.onSuccess { toast(getString(R.string.share_sent, d.name)) }
                .onFailure { toast(it.apiMessage()) }
            finish()
        }
    }

    private fun toast(msg: String) = android.widget.Toast.makeText(applicationContext, msg, android.widget.Toast.LENGTH_SHORT).show()

}
