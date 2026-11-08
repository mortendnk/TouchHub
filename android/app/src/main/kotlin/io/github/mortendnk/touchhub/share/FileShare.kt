package io.github.mortendnk.touchhub.share

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import dagger.hilt.android.qualifiers.ApplicationContext
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.device.LocalFileServer
import io.github.mortendnk.touchhub.device.SoundTouchClient
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.util.phoneIp
import kotlinx.coroutines.sync.withLock
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Serves one audio file from the phone to a speaker. The server lives as
 * long as the app process (the media session keeps it alive) and is
 * replaced by the next file.
 */
@Singleton
class FileShare @Inject constructor(@ApplicationContext private val context: Context) {
    private var server: LocalFileServer? = null
    private val lock = kotlinx.coroutines.sync.Mutex()

    suspend fun play(d: Device, uri: Uri) = lock.withLock {
        val cr = context.contentResolver
        val size = cr.query(uri, arrayOf(OpenableColumns.SIZE), null, null, null)?.use { c -> if (c.moveToFirst()) c.getLong(0) else -1L } ?: -1L
        server?.close()
        val s = LocalFileServer(cr.getType(uri) ?: "audio/mpeg", size) { cr.openInputStream(uri) ?: error("cannot open file") }
        server = s
        val ip = phoneIp(context) ?: error(context.getString(R.string.error_no_wifi))
        SoundTouchClient(d.host, d.httpPort).playUrl(s.url(ip))
    }
}
