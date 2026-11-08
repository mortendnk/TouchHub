package io.github.mortendnk.touchhub.device

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// XML shapes as served by the real ST20 and ST300 (see server/internal/fakedevice/testdata).
class ParserTest {
    private val touchHubPreset =
        "http://192.168.178.109:8000/core02/svc-bmx-adapter-orion/prod/orion/station?data=" +
            "eyJpbWFnZVVybCI6IiIsIm5hbWUiOiJSYWRpbyBCT0IhIiwic3RyZWFtVXJsIjoiaHR0cDovLzE5Mi4xNjguMTc4LjEwOTo4MDAwL3N0cmVhbS9mMGUyODgyYmQyNjYifQ%3D%3D"

    @Test fun nowPlayingRadio() {
        val np = SoundTouchClient.parseNowPlaying(
            """<?xml version="1.0" encoding="UTF-8" ?><nowPlaying deviceID="F45EAB000020" source="LOCAL_INTERNET_RADIO" sourceAccount="">""" +
                """<ContentItem source="LOCAL_INTERNET_RADIO" type="stationurl" location="$touchHubPreset" sourceAccount="" isPresetable="true">""" +
                """<itemName>Radio BOB!</itemName></ContentItem><track>Radio BOB!</track><artist></artist><album></album>""" +
                """<stationName>Radio BOB!</stationName><art artImageStatus="SHOW_DEFAULT_IMAGE" /><playStatus>PLAY_STATE</playStatus>""" +
                """<streamType>RADIO_STREAMING</streamType></nowPlaying>""",
        )
        assertFalse(np.standby)
        assertTrue(np.isPlaying)
        assertEquals("Radio BOB!", np.station)
        assertEquals("f0e2882bd266", np.stationId)
        assertTrue(np.presetable)
    }

    @Test fun nowPlayingStandby() {
        val np = SoundTouchClient.parseNowPlaying(
            """<nowPlaying deviceID="04A316000300" source="STANDBY"><ContentItem source="STANDBY" isPresetable="false" /></nowPlaying>""",
        )
        assertTrue(np.standby)
        assertFalse(np.isPlaying)
        assertNull(np.stationId)
    }

    @Test fun presetsResolveOrionStations() {
        val list = SoundTouchClient.parsePresets(
            """<presets><preset id="1"><ContentItem source="LOCAL_INTERNET_RADIO" type="stationurl" location="$touchHubPreset" isPresetable="true">""" +
                """<itemName>Radio BOB!</itemName></ContentItem></preset>""" +
                """<preset id="3"><ContentItem source="TUNEIN" type="stationurl" location="/v1/playback/station/s24896" isPresetable="true">""" +
                """<itemName>SWR3</itemName></ContentItem></preset></presets>""",
        )
        assertEquals(2, list.size)
        assertEquals("Radio BOB!", list[0].name)
        assertEquals("f0e2882bd266", list[0].stationId)
        assertEquals(3, list[1].slot)
        assertEquals("SWR3", list[1].name)
        assertNull(list[1].stationId)
    }

    @Test fun volumeBassSourcesZone() {
        val v = SoundTouchClient.parseVolume("""<volume deviceID="X"><targetvolume>32</targetvolume><actualvolume>32</actualvolume><muteenabled>false</muteenabled></volume>""")
        assertEquals(32, v.level)
        assertFalse(v.muted)

        val b = SoundTouchClient.parseBass(
            "<bass><targetbass>-3</targetbass><actualbass>-3</actualbass></bass>",
            "<bassCapabilities><bassAvailable>true</bassAvailable><bassMin>-9</bassMin><bassMax>0</bassMax><bassDefault>0</bassDefault></bassCapabilities>",
        )
        assertEquals(-3, b.level)
        assertEquals(-9, b.min)
        assertTrue(b.available)

        val s = SoundTouchClient.parseSources(
            """<sources><sourceItem source="AUX" sourceAccount="AUX" status="READY" isLocal="true">AUX IN</sourceItem>""" +
                """<sourceItem source="PRODUCT" sourceAccount="TV" status="READY" isLocal="true">TV</sourceItem></sources>""",
        )
        assertEquals(listOf("AUX", "PRODUCT"), s.map { it.source })
        assertTrue(s[1].ready)
        assertTrue(SoundTouchClient.profileFor("SoundTouch 300", s).has("tv"))
        assertEquals("st300", SoundTouchClient.profileFor("SoundTouch 300", s).key)

        val z = SoundTouchClient.parseZone(
            """<zone master="F45EAB000020"><member ipaddress="192.168.178.26">04A316000300</member></zone>""",
            "F45EAB000020",
        )
        assertEquals("master", z.role)
        assertEquals("04A316000300", z.members.single().deviceId)
        assertEquals("standalone", SoundTouchClient.parseZone("<zone />", "X").role)
    }

    @Test fun maliciousDoctypeIsRejected() {
        val result = runCatching {
            SoundTouchClient.parseVolume("""<?xml version="1.0"?><!DOCTYPE v [<!ENTITY x SYSTEM "file:///etc/passwd">]><volume><actualvolume>&x;</actualvolume></volume>""")
        }
        assertTrue(result.isFailure)
    }

    @Test fun clockDisplayFromRealSt20() {
        // Captured from the real ST20.
        val c = SoundTouchClient.parseClock("""<?xml version="1.0" encoding="UTF-8" ?><clockDisplay><clockConfig timezoneInfo="Europe/Berlin" userEnable="false" timeFormat="TIME_FORMAT_24HOUR_ID" userOffsetMinute="0" brightnessLevel="70" userUtcTime="0" /></clockDisplay>""")!!
        assertEquals(false, c.enabled)
        assertEquals("24", c.format)
        assertEquals(70, c.brightness)
        assertEquals("Europe/Berlin", c.timeZone)
    }

    @Test fun st30SeriesOneHasNoBluetooth() {
        val noBt = SoundTouchClient.profileFor("SoundTouch 30", listOf(io.github.mortendnk.touchhub.model.SourceStatus(source = "AUX", status = "READY")))
        assertTrue("bluetooth" !in noBt.features.orEmpty())
        assertTrue("clock_display" in noBt.features.orEmpty())
        val withBt = SoundTouchClient.profileFor("SoundTouch 20", listOf(io.github.mortendnk.touchhub.model.SourceStatus(source = "BLUETOOTH", status = "UNAVAILABLE")))
        assertTrue("bluetooth" in withBt.features.orEmpty())
    }
}
