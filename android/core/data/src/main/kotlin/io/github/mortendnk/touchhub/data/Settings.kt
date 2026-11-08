package io.github.mortendnk.touchhub.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.core.stringSetPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import javax.inject.Inject
import javax.inject.Singleton

/** How the app reaches the speakers. */
enum class Mode { UNSET, SERVER, DIRECT }

data class AppSettings(
    val mode: Mode = Mode.UNSET,
    val serverUrl: String = "",
    val apiKey: String = "",
    val favoriteDeviceId: String = "",
    val directHosts: Set<String> = emptySet(),
    /** Cap for every volume the app sets in direct mode (the server has its own). */
    val maxVolume: Int = 100,
    val dynamicColor: Boolean = false,
) {
    val serverConfigured: Boolean get() = mode == Mode.SERVER && serverUrl.isNotBlank() && apiKey.isNotBlank()
}

private val Context.store: DataStore<Preferences> by preferencesDataStore("touchhub")

@Singleton
class SettingsRepository @Inject constructor(@ApplicationContext private val context: Context) {
    private object K {
        val mode = stringPreferencesKey("mode")
        val url = stringPreferencesKey("server_url")
        val key = stringPreferencesKey("api_key")
        val favorite = stringPreferencesKey("favorite_device")
        val hosts = stringSetPreferencesKey("direct_hosts")
        val maxVolume = intPreferencesKey("max_volume")
        val dynamic = booleanPreferencesKey("dynamic_color")
    }

    val settings: Flow<AppSettings> = context.store.data.map { p ->
        AppSettings(
            mode = p[K.mode]?.let { runCatching { Mode.valueOf(it) }.getOrNull() } ?: Mode.UNSET,
            serverUrl = p[K.url].orEmpty(),
            apiKey = p[K.key].orEmpty(),
            favoriteDeviceId = p[K.favorite].orEmpty(),
            directHosts = p[K.hosts].orEmpty(),
            maxVolume = p[K.maxVolume] ?: 100,
            dynamicColor = p[K.dynamic] ?: false,
        )
    }

    suspend fun current(): AppSettings = settings.first()

    suspend fun useServer(url: String, apiKey: String) = context.store.edit {
        it[K.mode] = Mode.SERVER.name
        it[K.url] = normalizeUrl(url)
        it[K.key] = apiKey.trim()
    }

    suspend fun useDirect() = context.store.edit { it[K.mode] = Mode.DIRECT.name }

    suspend fun setFavorite(deviceId: String) = context.store.edit { it[K.favorite] = deviceId }

    suspend fun addDirectHost(host: String) = context.store.edit { it[K.hosts] = it[K.hosts].orEmpty() + host.trim() }

    suspend fun setMaxVolume(v: Int) = context.store.edit { it[K.maxVolume] = v.coerceIn(10, 100) }

    suspend fun setDynamicColor(on: Boolean) = context.store.edit { it[K.dynamic] = on }

    suspend fun reset() = context.store.edit { it.clear() }

    companion object {
        fun normalizeUrl(input: String): String {
            var u = input.trim().trimEnd('/')
            if (!u.startsWith("http://") && !u.startsWith("https://")) u = "http://$u"
            if (Regex("^http://[^/:]+$").matches(u)) u += ":8000"
            return u
        }
    }
}
