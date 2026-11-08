package io.github.mortendnk.touchhub.device

import java.io.InputStream
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.UUID
import kotlin.concurrent.thread

/**
 * A tiny HTTP server that serves one file to a speaker (for "play a file from
 * the phone"). It answers only the random path it hands out and stops with
 * [close]. Range requests are not supported; speakers stream from the start.
 */
class LocalFileServer(
    private val mimeType: String,
    private val length: Long,
    private val open: () -> InputStream,
) : AutoCloseable {
    private val server = ServerSocket(0, 4, InetAddress.getByName("0.0.0.0"))
    private val token = UUID.randomUUID().toString()

    @Volatile private var running = true

    val port: Int get() = server.localPort

    /** URL for the speaker, given the phone's LAN address. */
    fun url(phoneIp: String): String = "http://$phoneIp:$port/$token"

    init {
        thread(name = "touchhub-fileserver", isDaemon = true) {
            while (running) {
                val socket = runCatching { server.accept() }.getOrNull() ?: break
                thread(isDaemon = true) { serve(socket) }
            }
        }
    }

    private fun serve(socket: Socket) = socket.use { s ->
        val requestLine = s.getInputStream().bufferedReader().readLine().orEmpty()
        val parts = requestLine.split(" ")
        val out = s.getOutputStream()
        if (parts.size < 2 || parts[1] != "/$token") {
            out.write("HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n".toByteArray())
            return
        }
        val head = parts[0] == "HEAD"
        val header = buildString {
            append("HTTP/1.1 200 OK\r\n")
            append("Content-Type: $mimeType\r\n")
            if (length >= 0) append("Content-Length: $length\r\n")
            append("Connection: close\r\n\r\n")
        }
        out.write(header.toByteArray())
        if (!head) runCatching { open().use { it.copyTo(out) } }
        out.flush()
    }

    override fun close() {
        running = false
        runCatching { server.close() }
    }
}
