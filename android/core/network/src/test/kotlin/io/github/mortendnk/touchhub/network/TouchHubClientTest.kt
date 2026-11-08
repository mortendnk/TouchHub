package io.github.mortendnk.touchhub.network

import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class TouchHubClientTest {
    private val server = MockWebServer()

    @Before fun start() = server.start()

    @After fun stop() = server.shutdown()

    // Shape of GET /api/v1/devices from the real server (ST20, shortened).
    private val devicesJson = """
        [{"device_id":"F45EAB000020","name":"SoundTouch Esszimmer","type":"SoundTouch 20","host":"192.168.178.88","http_port":8090,
          "online":true,"live":true,"last_seen":"2026-11-08T03:00:00Z","firmware":"27.0.6.46330.5043500 epdbuild","firmware_ok":true,
          "marge_state":"touchhub","profile":{"key":"st20","name":"SoundTouch 20","features":["volume","presets","bass","aux"]},
          "sources":[{"source":"AUX","account":"AUX","status":"READY"}],
          "now_playing":{"source":"LOCAL_INTERNET_RADIO","status":"PLAY_STATE","standby":false,"station":"Radio BOB!","presetable":true,
            "station_id":"f0e2882bd266","stream_title":"Artist - Song","unknown_field":1},
          "volume":{"level":32,"muted":false},"bass":{"level":0,"min":-9,"max":0,"default":0,"available":true},
          "presets":[{"slot":1,"source":"LOCAL_INTERNET_RADIO","name":"Radio BOB!","station_id":"f0e2882bd266"}],
          "zone":{"role":"standalone"},"telnet_reachable":true,"ssh_open":true}]
    """.trimIndent()

    @Test fun devicesAreDecodedAndKeyIsSent() = runBlocking {
        server.enqueue(MockResponse().setBody(devicesJson).setHeader("Content-Type", "application/json"))
        val c = TouchHubClient(server.url("/").toString(), "th_test")

        val list = c.api.devices()

        val req = server.takeRequest()
        assertEquals("/api/v1/devices", req.path)
        assertEquals("th_test", req.getHeader("X-API-Key"))
        val d = list.single()
        assertEquals("SoundTouch Esszimmer", d.name)
        assertTrue(d.nowPlaying!!.isPlaying)
        assertFalse(d.standby)
        assertEquals("Artist - Song", d.nowPlaying!!.streamTitle)
        assertEquals("Radio BOB!", d.preset(1)!!.name)
        assertTrue(d.profile.has("bass"))
        assertEquals(-9, d.bass!!.min)
    }

    @Test fun errorsCarryTheServerMessage() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(400).setBody("""{"error":"bad request: slot must be 1 to 6"}"""))
        val c = TouchHubClient(server.url("/").toString(), "k")

        val e = runCatching { c.api.playPreset("X", 9) }.exceptionOrNull()!!

        assertEquals("bad request: slot must be 1 to 6", e.apiMessage())
    }

    @Test fun eventsStreamDecodesDeviceState() = runBlocking {
        server.enqueue(
            MockResponse().withWebSocketUpgrade(object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    webSocket.send("""{"type":"device.state","device_id":"F45EAB000020","data":{"device_id":"F45EAB000020","name":"Esszimmer"},"time":"2026-11-08T03:00:00Z"}""")
                    webSocket.close(1000, "done")
                }
            }),
        )
        val c = TouchHubClient(server.url("/").toString(), "k")

        val e = c.events().first()

        assertEquals("device.state", e.type)
        assertEquals("F45EAB000020", e.deviceId)
        assertEquals("/api/v1/events", server.takeRequest().path)
    }
}
