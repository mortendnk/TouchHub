package io.github.mortendnk.touchhub

import android.app.Application
import androidx.hilt.work.HiltWorkerFactory
import androidx.work.Configuration
import coil3.ImageLoader
import coil3.PlatformContext
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import dagger.hilt.android.HiltAndroidApp
import io.github.mortendnk.touchhub.data.SettingsRepository
import io.github.mortendnk.touchhub.widget.Widgets
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import okhttp3.Interceptor
import okhttp3.OkHttpClient
import javax.inject.Inject

@HiltAndroidApp
class TouchHubApp : Application(), Configuration.Provider, SingletonImageLoader.Factory {
    @Inject lateinit var workerFactory: HiltWorkerFactory
    @Inject lateinit var settings: SettingsRepository
    @Inject lateinit var widgets: Widgets

    @Volatile private var serverUrl = ""
    @Volatile private var apiKey = ""

    override val workManagerConfiguration: Configuration
        get() = Configuration.Builder().setWorkerFactory(workerFactory).build()

    override fun onCreate() {
        super.onCreate()
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
        scope.launch {
            settings.settings.collect {
                serverUrl = it.serverUrl
                apiKey = it.apiKey
            }
        }
        widgets.start(scope)
    }

    /**
     * Station logos come from the TouchHub server, which wants the API key;
     * the key is only sent to that server, never to other image hosts.
     */
    override fun newImageLoader(context: PlatformContext): ImageLoader {
        if (serverUrl.isEmpty()) runBlocking { settings.settings.first().let { serverUrl = it.serverUrl; apiKey = it.apiKey } }
        val http = OkHttpClient.Builder()
            .addInterceptor(
                Interceptor { chain ->
                    val req = chain.request()
                    if (serverUrl.isNotEmpty() && req.url.toString().startsWith(serverUrl)) {
                        chain.proceed(req.newBuilder().header("X-API-Key", apiKey).build())
                    } else {
                        chain.proceed(req)
                    }
                },
            )
            .build()
        return ImageLoader.Builder(context)
            .components { add(OkHttpNetworkFetcherFactory(callFactory = { http })) }
            .build()
    }
}
