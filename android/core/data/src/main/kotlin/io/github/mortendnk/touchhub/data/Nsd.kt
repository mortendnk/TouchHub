package io.github.mortendnk.touchhub.data

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.os.Build
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import java.util.concurrent.Executors
import javax.inject.Inject
import javax.inject.Singleton

/** A service found via mDNS. */
data class FoundService(val name: String, val host: String, val port: Int)

/** mDNS browsing with Android's NsdManager. */
@Singleton
class NsdBrowser @Inject constructor(@ApplicationContext private val context: Context) {
    private val nsd get() = context.getSystemService(Context.NSD_SERVICE) as NsdManager

    /** Emits the growing list of resolved services of [type], e.g. "_touchhub._tcp". */
    fun browse(type: String): Flow<List<FoundService>> = callbackFlow {
        val found = linkedMapOf<String, FoundService>()
        val executor = Executors.newSingleThreadExecutor()

        fun resolved(info: NsdServiceInfo) {
            val host = hostOf(info) ?: return
            found[info.serviceName] = FoundService(info.serviceName, host, info.port)
            trySend(found.values.toList())
        }

        val listener = object : NsdManager.DiscoveryListener {
            override fun onDiscoveryStarted(serviceType: String) = Unit
            override fun onDiscoveryStopped(serviceType: String) = Unit
            override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
                close()
            }
            override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) = Unit
            override fun onServiceLost(info: NsdServiceInfo) {
                found.remove(info.serviceName)
                trySend(found.values.toList())
            }

            override fun onServiceFound(info: NsdServiceInfo) {
                resolve(info, executor) { resolved(it) }
            }
        }

        nsd.discoverServices(type, NsdManager.PROTOCOL_DNS_SD, listener)
        awaitClose {
            runCatching { nsd.stopServiceDiscovery(listener) }
            executor.shutdown()
        }
    }

    @Suppress("DEPRECATION")
    private fun resolve(info: NsdServiceInfo, executor: java.util.concurrent.Executor, done: (NsdServiceInfo) -> Unit) {
        if (Build.VERSION.SDK_INT >= 34) {
            nsd.registerServiceInfoCallback(
                info,
                executor,
                object : NsdManager.ServiceInfoCallback {
                    override fun onServiceInfoCallbackRegistrationFailed(errorCode: Int) = Unit
                    override fun onServiceUpdated(serviceInfo: NsdServiceInfo) {
                        done(serviceInfo)
                        runCatching { nsd.unregisterServiceInfoCallback(this) }
                    }
                    override fun onServiceLost() = Unit
                    override fun onServiceInfoCallbackUnregistered() = Unit
                },
            )
        } else {
            nsd.resolveService(
                info,
                object : NsdManager.ResolveListener {
                    override fun onResolveFailed(serviceInfo: NsdServiceInfo, errorCode: Int) = Unit
                    override fun onServiceResolved(serviceInfo: NsdServiceInfo) = done(serviceInfo)
                },
            )
        }
    }

    @Suppress("DEPRECATION")
    private fun hostOf(info: NsdServiceInfo): String? =
        if (Build.VERSION.SDK_INT >= 34) {
            info.hostAddresses.firstOrNull { it is java.net.Inet4Address }?.hostAddress ?: info.hostAddresses.firstOrNull()?.hostAddress
        } else {
            info.host?.hostAddress
        }
}
