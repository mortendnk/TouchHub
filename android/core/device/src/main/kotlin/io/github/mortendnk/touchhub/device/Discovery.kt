package io.github.mortendnk.touchhub.device

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.net.DatagramPacket
import java.net.InetAddress
import java.net.MulticastSocket
import java.net.SocketTimeoutException
import java.net.URI

/** SSDP search for SoundTouch speakers (direct mode). Returns host addresses. */
object Ssdp {
    private const val SEARCH = "M-SEARCH * HTTP/1.1\r\n" +
        "HOST: 239.255.255.250:1900\r\n" +
        "MAN: \"ssdp:discover\"\r\n" +
        "MX: 2\r\n" +
        "ST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n"

    suspend fun search(timeoutMs: Int = 3000): Set<String> = withContext(Dispatchers.IO) {
        val found = linkedSetOf<String>()
        MulticastSocket(null as java.net.SocketAddress?).use { socket ->
            socket.reuseAddress = true
            socket.bind(null)
            socket.soTimeout = 400
            val group = InetAddress.getByName("239.255.255.250")
            val data = SEARCH.toByteArray()
            repeat(2) { socket.send(DatagramPacket(data, data.size, group, 1900)) }

            val deadline = System.currentTimeMillis() + timeoutMs
            val buf = ByteArray(2048)
            while (System.currentTimeMillis() < deadline) {
                val packet = DatagramPacket(buf, buf.size)
                try {
                    socket.receive(packet)
                } catch (_: SocketTimeoutException) {
                    continue
                }
                val text = String(packet.data, 0, packet.length)
                val location = Regex("(?im)^location:\\s*(\\S+)").find(text)?.groupValues?.get(1)
                // Other MediaRenderers (TVs, Sonos) answer too; callers confirm
                // each host with /info before showing it.
                if (location != null) {
                    runCatching { URI(location).host }.getOrNull()?.let { found += it }
                }
            }
        }
        found
    }
}

/**
 * The speaker's "gabbo" WebSocket (port 8080). Every message means "state
 * changed"; callers re-read what they show.
 */
fun gabboChanges(host: String, client: OkHttpClient = OkHttpClient(), port: Int = 8080): Flow<Unit> = callbackFlow {
    val ws = client.newWebSocket(
        Request.Builder().url("ws://$host:$port/").header("Sec-WebSocket-Protocol", "gabbo").build(),
        object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                trySend(Unit)
            }

            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                close()
            }

            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                close(t)
            }
        },
    )
    awaitClose { ws.close(1000, null) }
}
