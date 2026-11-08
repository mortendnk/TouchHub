package io.github.mortendnk.touchhub.device

import io.github.mortendnk.touchhub.model.BassState
import io.github.mortendnk.touchhub.model.BluetoothSettings
import io.github.mortendnk.touchhub.model.ClockSettings
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.ModelProfile
import io.github.mortendnk.touchhub.model.NetworkSettings
import io.github.mortendnk.touchhub.model.NowPlaying
import io.github.mortendnk.touchhub.model.Preset
import io.github.mortendnk.touchhub.model.ResolvedStation
import io.github.mortendnk.touchhub.model.SourceStatus
import io.github.mortendnk.touchhub.model.SpeakerSettings
import io.github.mortendnk.touchhub.model.VolumeState
import io.github.mortendnk.touchhub.model.ZoneMember
import io.github.mortendnk.touchhub.model.ZoneState
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.util.Base64
import java.util.concurrent.TimeUnit

/**
 * Direct control of one speaker through its own XML API (port 8090). Used in
 * direct mode, when no TouchHub server is reachable.
 */
class SoundTouchClient(
    val host: String,
    val port: Int = 8090,
    base: OkHttpClient = OkHttpClient(),
) {
    private val http = base.newBuilder()
        .connectTimeout(3, TimeUnit.SECONDS)
        .readTimeout(5, TimeUnit.SECONDS)
        .build()

    private val xmlType = "application/xml".toMediaType()

    private suspend fun get(path: String): String = withContext(Dispatchers.IO) {
        http.newCall(Request.Builder().url("http://$host:$port$path").build()).execute().use { r ->
            if (!r.isSuccessful) throw IOException("$path: HTTP ${r.code}")
            r.body?.string().orEmpty()
        }
    }

    private suspend fun post(path: String, body: String): String = withContext(Dispatchers.IO) {
        val req = Request.Builder().url("http://$host:$port$path").post(body.toRequestBody(xmlType)).build()
        http.newCall(req).execute().use { r ->
            val text = r.body?.string().orEmpty()
            if (!r.isSuccessful || text.contains("<errors")) throw IOException("$path: ${r.code} ${text.take(200)}")
            text
        }
    }

    /** Reads everything needed for the device screen. */
    suspend fun read(): Device {
        val info = Xml.parse(get("/info"))
        val id = info.attr("deviceID").orEmpty()
        val type = info.text("type").orEmpty()
        val np = runCatching { parseNowPlaying(get("/now_playing")) }.getOrNull()
        val volume = runCatching { parseVolume(get("/volume")) }.getOrNull()
        val bass = runCatching { parseBass(get("/bass"), runCatching { get("/bassCapabilities") }.getOrNull()) }.getOrNull()
        val presets = runCatching { parsePresets(get("/presets")) }.getOrDefault(emptyList())
        val sources = runCatching { parseSources(get("/sources")) }.getOrNull()
        val zone = runCatching { parseZone(get("/getZone"), id) }.getOrNull()
        val firmware = info.child("components")?.children("component")
            ?.firstOrNull { it.text("componentCategory") == "SCM" }?.text("softwareVersion")

        return Device(
            deviceId = id,
            name = info.text("name").orEmpty(),
            type = type,
            host = host,
            httpPort = port,
            online = true,
            firmware = firmware,
            margeUrl = info.text("margeURL"),
            profile = profileFor(type, sources),
            sources = sources,
            nowPlaying = np,
            volume = volume,
            bass = bass,
            presets = presets,
            zone = zone,
        )
    }

    suspend fun nowPlaying(): NowPlaying = parseNowPlaying(get("/now_playing"))

    suspend fun setVolume(level: Int) {
        post("/volume", "<volume>${level.coerceIn(0, 100)}</volume>")
    }

    suspend fun setBass(level: Int) {
        post("/bass", "<bass>$level</bass>")
    }

    /** Press and release a remote key (POWER, PRESET_1, PLAY_PAUSE, ...). */
    suspend fun key(key: String) {
        post("/key", """<key state="press" sender="Gabbo">$key</key>""")
        post("/key", """<key state="release" sender="Gabbo">$key</key>""")
    }

    suspend fun selectSource(source: String, account: String?) {
        val acc = account?.let { """ sourceAccount="${Xml.escape(it)}"""" }.orEmpty()
        post("/select", """<ContentItem source="${Xml.escape(source)}"$acc></ContentItem>""")
    }

    /** Replays the content item of a preset slot (same as pressing the button). */
    suspend fun playPreset(slot: Int) = key("PRESET_$slot")

    /** Stores what is playing now on a preset slot (same as holding the button). */
    suspend fun storeCurrentAsPreset(slot: Int) {
        val np = get("/now_playing")
        val start = np.indexOf("<ContentItem")
        if (start < 0) throw IOException("nothing presetable is playing")
        val close = np.indexOf("</ContentItem>", start)
        val item = if (close >= 0) {
            np.substring(start, close + "</ContentItem>".length)
        } else {
            np.substring(start, np.indexOf("/>", start) + 2)
        }
        post("/storePreset", """<preset id="$slot">$item</preset>""")
    }

    suspend fun setName(name: String) {
        post("/name", "<name>${Xml.escape(name)}</name>")
    }

    /** Makes this speaker the master of a zone with the given members (deviceId to IP). */
    suspend fun setZone(masterId: String, members: Map<String, String>) {
        val body = buildString {
            append("""<zone master="$masterId" senderIPAddress="$host">""")
            members.forEach { (id, ip) -> append("""<member ipaddress="$ip">$id</member>""") }
            append("</zone>")
        }
        post("/setZone", body)
    }

    suspend fun removeZoneSlave(masterId: String, memberId: String, memberIp: String) {
        post("/removeZoneSlave", """<zone master="$masterId"><member ipaddress="$memberIp">$memberId</member></zone>""")
    }

    /** Plays any http:// URL through UPnP AVTransport (port 8091); needs no cloud. */
    suspend fun playUrl(url: String, upnpPort: Int = 8091) = withContext(Dispatchers.IO) {
        require(url.startsWith("http://")) { "speakers only play plain http:// URLs" }
        val service = "urn:schemas-upnp-org:service:AVTransport:1"
        fun soap(action: String, inner: String) {
            val envelope = """<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" """ +
                """s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:$action xmlns:u="$service">$inner</u:$action></s:Body></s:Envelope>"""
            val req = Request.Builder().url("http://$host:$upnpPort/AVTransport/Control")
                .header("SOAPAction", "\"$service#$action\"")
                .post(envelope.toRequestBody("text/xml; charset=\"utf-8\"".toMediaType()))
                .build()
            http.newCall(req).execute().use { r -> if (!r.isSuccessful) throw IOException("$action: HTTP ${r.code}") }
        }
        soap("SetAVTransportURI", "<InstanceID>0</InstanceID><CurrentURI>${Xml.escape(url)}</CurrentURI><CurrentURIMetaData></CurrentURIMetaData>")
        soap("Play", "<InstanceID>0</InstanceID><Speed>1</Speed>")
    }

    // Speaker settings and Bluetooth for direct mode. Only GETs known to be
    // plain reads are used besides /enterBluetoothPairing and
    // /clearBluetoothPaired, which are actions by design (see DEVICE-NOTES.md).

    suspend fun bluetooth(action: String) {
        when (action) {
            "pair" -> get("/enterBluetoothPairing")
            "clear" -> get("/clearBluetoothPaired")
            "select" -> selectSource("BLUETOOTH", null)
            else -> error("unknown Bluetooth action")
        }
    }

    suspend fun settings(profile: ModelProfile): SpeakerSettings {
        val sources = runCatching { parseSources(get("/sources")) }.getOrDefault(emptyList())
        val clock = if ("clock_display" in profile.features.orEmpty()) runCatching { parseClock(get("/clockDisplay")) }.getOrNull() else null
        val autoOff = runCatching { Xml.parse(get("/systemtimeout")).text("powersaving_enabled") == "true" }.getOrNull()
        val aux = sources.firstOrNull { it.source == "AUX" }?.label
        val btSources = sources.filter { it.source == "BLUETOOTH" }
        val bt = if (btSources.isEmpty()) {
            null
        } else {
            val mac = runCatching { Xml.parse(get("/bluetoothInfo")).attr("BluetoothMACAddress") }.getOrNull()
            val np = runCatching { nowPlaying() }.getOrNull()
            BluetoothSettings(mac = mac, ready = btSources.any { it.ready }, active = np?.source == "BLUETOOTH")
        }
        val net = runCatching { networkInfo() }.getOrDefault(emptyMap())
        return SpeakerSettings(
            clock = clock,
            autoOff = autoOff,
            auxName = aux,
            bluetooth = bt,
            network = net["ip"]?.let { NetworkSettings(ssid = net["ssid"], signal = net["signal"], ip = it, mac = net["mac"]) },
        )
    }

    suspend fun setClock(enabled: Boolean? = null, format24: Boolean? = null) {
        val attrs = buildList {
            if (enabled != null) add("userEnable=\"$enabled\"")
            if (format24 != null) add("timeFormat=\"" + (if (format24) "TIME_FORMAT_24HOUR_ID" else "TIME_FORMAT_12HOUR_ID") + "\"")
        }.joinToString(" ")
        post("/clockDisplay", "<clockDisplay><clockConfig $attrs /></clockDisplay>")
    }

    suspend fun setClockTimeNow() {
        post("/clockTime", "<clockTime utcTime=\"${System.currentTimeMillis() / 1000}\" />")
    }

    suspend fun setAutoOff(on: Boolean) {
        post("/systemtimeout", "<systemtimeout><powersaving_enabled>$on</powersaving_enabled></systemtimeout>")
    }

    suspend fun renameAux(name: String) {
        post("/nameSource", "<ContentItem source=\"AUX\" sourceAccount=\"AUX\"><itemName>${Xml.escape(name)}</itemName></ContentItem>")
    }

    /** Wi-Fi setup in AP mode: the speaker's own access point serves this API. */
    suspend fun addWirelessProfile(ssid: String, password: String, security: String = "wpa_or_wpa2") {
        post(
            "/addWirelessProfile",
            """<AddWirelessProfile timeout="30"><profile ssid="${Xml.escape(ssid)}" password="${Xml.escape(password)}" securityType="$security"></profile></AddWirelessProfile>""",
        )
    }

    suspend fun networkInfo(): Map<String, String> {
        val root = Xml.parse(get("/networkInfo"))
        val out = linkedMapOf<String, String>()
        root.child("interfaces")?.children("interface")?.forEach { i ->
            i.attr("name")?.let { out["interface"] = it }
            i.attr("macAddress")?.let { out["mac"] = it }
            i.attr("ipAddress")?.let { out["ip"] = it }
            i.attr("ssid")?.let { out["ssid"] = it }
            i.attr("signal")?.let { out["signal"] = it }
            i.attr("frequencyKHz")?.let { out["frequency"] = "${(it.toLongOrNull() ?: 0) / 1000} MHz" }
        }
        return out
    }

    companion object {
        fun parseClock(xml: String): ClockSettings? {
            val c = Xml.parse(xml).child("clockConfig") ?: return null
            val format = when (c.attr("timeFormat")) {
                "TIME_FORMAT_12HOUR_ID" -> "12"
                "TIME_FORMAT_AUTO_ID" -> "auto"
                else -> "24"
            }
            return ClockSettings(
                enabled = c.attr("userEnable") == "true",
                format = format,
                brightness = c.attr("brightnessLevel")?.toIntOrNull() ?: 70,
                timeZone = c.attr("timezoneInfo"),
            )
        }

        fun parseNowPlaying(xml: String): NowPlaying {
            val e = Xml.parse(xml)
            val source = e.attr("source").orEmpty()
            val ci = e.child("ContentItem")
            val location = ci?.attr("location")
            val station = location?.let { resolveOrion(it) }
            return NowPlaying(
                source = source,
                sourceAccount = e.attr("sourceAccount"),
                status = e.text("playStatus"),
                standby = source == "STANDBY",
                itemName = ci?.text("itemName"),
                station = e.text("stationName"),
                track = e.text("track"),
                artist = e.text("artist"),
                album = e.text("album"),
                artUrl = e.text("art") ?: station?.imageUrl,
                location = location,
                presetable = ci?.attr("isPresetable") == "true",
                stationId = station?.streamUrl?.let { stationIdFromStream(it) },
            )
        }

        fun parseVolume(xml: String): VolumeState {
            val e = Xml.parse(xml)
            return VolumeState(
                level = e.text("actualvolume")?.toIntOrNull() ?: 0,
                muted = e.text("muteenabled") == "true",
            )
        }

        fun parseBass(xml: String, capsXml: String?): BassState {
            val level = Xml.parse(xml).text("actualbass")?.toIntOrNull() ?: 0
            val caps = capsXml?.let { Xml.parse(it) }
            return BassState(
                level = level,
                min = caps?.text("bassMin")?.toIntOrNull() ?: 0,
                max = caps?.text("bassMax")?.toIntOrNull() ?: 0,
                default = caps?.text("bassDefault")?.toIntOrNull() ?: 0,
                available = caps?.text("bassAvailable") == "true",
            )
        }

        fun parsePresets(xml: String): List<Preset> = Xml.parse(xml).children("preset").mapNotNull { p ->
            val slot = p.attr("id")?.toIntOrNull() ?: return@mapNotNull null
            val ci = p.child("ContentItem") ?: return@mapNotNull null
            val location = ci.attr("location")
            val station = location?.let { resolveOrion(it) }
            Preset(
                slot = slot,
                source = ci.attr("source").orEmpty(),
                type = ci.attr("type"),
                name = station?.name ?: ci.text("itemName").orEmpty(),
                location = location,
                station = station,
                stationId = station?.streamUrl?.let { stationIdFromStream(it) },
            )
        }

        fun parseSources(xml: String): List<SourceStatus> = Xml.parse(xml).children("sourceItem").map { s ->
            SourceStatus(
                source = s.attr("source").orEmpty(),
                account = s.attr("sourceAccount"),
                status = s.attr("status").orEmpty(),
                label = s.textContent?.trim()?.takeIf { it.isNotEmpty() },
            )
        }

        fun parseZone(xml: String, self: String): ZoneState {
            val e = Xml.parse(xml)
            val master = e.attr("master") ?: return ZoneState("standalone")
            return ZoneState(
                role = if (master == self) "master" else "member",
                master = master,
                members = e.children("member").map { ZoneMember(it.textContent.trim(), it.attr("ipaddress")) },
            )
        }

        /** Decodes the base64 JSON station of an orion preset location. */
        fun resolveOrion(location: String): ResolvedStation? {
            val data = Regex("[?&]data=([^&]+)").find(location)?.groupValues?.get(1) ?: return null
            val raw = java.net.URLDecoder.decode(data, "UTF-8")
            val bytes = runCatching { Base64.getDecoder().decode(raw) }
                .recoverCatching { Base64.getUrlDecoder().decode(raw) }
                .getOrNull() ?: return null
            val json = runCatching {
                io.github.mortendnk.touchhub.model.TouchHubJson.parseToJsonElement(String(bytes)) as kotlinx.serialization.json.JsonObject
            }.getOrNull() ?: return null
            fun str(k: String) = (json[k] as? kotlinx.serialization.json.JsonPrimitive)?.content?.trim()?.takeIf { it.isNotEmpty() }
            val stream = str("streamUrl") ?: return null
            return ResolvedStation(name = str("name"), streamUrl = stream, imageUrl = str("imageUrl"))
        }

        fun stationIdFromStream(url: String): String? =
            Regex("^https?://[^/]+/stream/([0-9a-f]+)$").find(url)?.groupValues?.get(1)

        fun profileFor(type: String, sources: List<SourceStatus>?): ModelProfile {
            val t = type.lowercase()
            val key = when {
                "300" in t -> "st300"
                "soundtouch 10" in t -> "st10"
                "soundtouch 20" in t -> "st20"
                "soundtouch 30" in t -> "st30"
                "portable" in t -> "portable"
                "wave" in t -> "wave"
                else -> "generic"
            }
            val features = mutableListOf("volume", "presets", "zones", "upnp")
            sources.orEmpty().forEach {
                when {
                    it.source == "AUX" -> features += "aux"
                    it.source == "BLUETOOTH" -> features += "bluetooth"
                    it.source == "PRODUCT" && it.account == "TV" -> features += "tv"
                }
            }
            if (key != "st300") features += "bass"
            if (key == "st20" || key == "st30") features += "clock_display"
            return ModelProfile(key = key, name = type, features = features.distinct())
        }
    }
}
