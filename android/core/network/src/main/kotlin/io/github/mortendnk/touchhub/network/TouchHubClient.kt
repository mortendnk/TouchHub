package io.github.mortendnk.touchhub.network

import io.github.mortendnk.touchhub.model.Event
import io.github.mortendnk.touchhub.model.TouchHubJson
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import retrofit2.HttpException
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.util.concurrent.TimeUnit

/** Connection to one TouchHub server. */
class TouchHubClient(
    baseUrl: String,
    private val apiKey: String,
    base: OkHttpClient = OkHttpClient(),
) {
    val baseUrl: String = baseUrl.trimEnd('/')

    private val http: OkHttpClient = base.newBuilder()
        .addInterceptor(Interceptor { chain -> chain.proceed(chain.request().newBuilder().header("X-API-Key", apiKey).build()) })
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(150, TimeUnit.SECONDS) // migrations take up to two minutes
        .pingInterval(30, TimeUnit.SECONDS)
        .build()

    val api: TouchHubApi = Retrofit.Builder()
        .baseUrl("${this.baseUrl}/api/v1/")
        .client(http)
        .addConverterFactory(TouchHubJson.asConverterFactory("application/json".toMediaType()))
        .build()
        .create(TouchHubApi::class.java)

    /** Live events; the flow ends with an exception when the socket fails. */
    fun events(): Flow<Event> = callbackFlow {
        val url = this@TouchHubClient.baseUrl.replaceFirst("http", "ws") + "/api/v1/events"
        val ws = http.newWebSocket(
            Request.Builder().url(url).build(),
            object : WebSocketListener() {
                override fun onMessage(webSocket: WebSocket, text: String) {
                    runCatching { TouchHubJson.decodeFromString(Event.serializer(), text) }.onSuccess { trySend(it) }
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
}

/** Human readable message for API errors ({"error": "..."}). */
fun Throwable.apiMessage(): String {
    if (this is HttpException) {
        val body = response()?.errorBody()?.string().orEmpty()
        val msg = Regex("\"error\"\\s*:\\s*\"([^\"]*)\"").find(body)?.groupValues?.get(1)
        return msg ?: "HTTP ${code()}"
    }
    return message ?: toString()
}
