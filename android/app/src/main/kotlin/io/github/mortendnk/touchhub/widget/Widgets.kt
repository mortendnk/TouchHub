package io.github.mortendnk.touchhub.widget

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.glance.GlanceId
import androidx.glance.GlanceModifier
import androidx.glance.GlanceTheme
import androidx.glance.action.ActionParameters
import androidx.glance.action.actionParametersOf
import androidx.glance.action.clickable
import androidx.glance.appwidget.GlanceAppWidget
import androidx.glance.appwidget.GlanceAppWidgetReceiver
import androidx.glance.appwidget.action.ActionCallback
import androidx.glance.appwidget.action.actionRunCallback
import androidx.glance.appwidget.action.actionStartActivity
import androidx.glance.appwidget.cornerRadius
import androidx.glance.appwidget.provideContent
import androidx.glance.appwidget.updateAll
import androidx.glance.background
import androidx.glance.layout.Alignment
import androidx.glance.layout.Column
import androidx.glance.layout.Row
import androidx.glance.layout.Spacer
import androidx.glance.layout.fillMaxSize
import androidx.glance.layout.fillMaxWidth
import androidx.glance.layout.height
import androidx.glance.layout.padding
import androidx.glance.layout.width
import androidx.glance.text.FontWeight
import androidx.glance.text.Text
import androidx.glance.text.TextStyle
import dagger.hilt.EntryPoint
import dagger.hilt.InstallIn
import dagger.hilt.android.EntryPointAccessors
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import io.github.mortendnk.touchhub.MainActivity
import io.github.mortendnk.touchhub.R
import io.github.mortendnk.touchhub.Selection
import io.github.mortendnk.touchhub.data.SpeakerRepository
import io.github.mortendnk.touchhub.model.Device
import io.github.mortendnk.touchhub.model.Scene
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.FlowPreview
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import javax.inject.Inject
import javax.inject.Singleton

@EntryPoint
@InstallIn(SingletonComponent::class)
interface WidgetEntryPoint {
    fun selection(): Selection
    fun repo(): SpeakerRepository
}

private fun entry(context: Context) = EntryPointAccessors.fromApplication(context.applicationContext, WidgetEntryPoint::class.java)

/** Keeps the home screen widgets in step with the selected speaker. */
@Singleton
class Widgets @Inject constructor(@ApplicationContext private val context: Context, private val selection: Selection) {
    @OptIn(FlowPreview::class)
    fun start(scope: CoroutineScope) {
        scope.launch {
            selection.current
                .map { d -> listOf(d?.deviceId, d?.name, d?.nowPlaying?.station, d?.nowPlaying?.streamTitle, d?.nowPlaying?.isPlaying, d?.volume?.level, d?.presets?.map { it.name }) }
                .distinctUntilChanged()
                .debounce(500)
                .collect {
                    runCatching {
                        NowPlayingWidget().updateAll(context)
                        PresetsWidget().updateAll(context)
                    }
                }
        }
    }
}

private val keyDevice = ActionParameters.Key<String>("device")
private val keyAction = ActionParameters.Key<String>("action")
private val keyArg = ActionParameters.Key<String>("arg")

/** Runs a widget button on the speaker. */
class WidgetAction : ActionCallback {
    override suspend fun onAction(context: Context, glanceId: GlanceId, parameters: ActionParameters) {
        val e = entry(context)
        val repo = e.repo()
        val id = parameters[keyDevice] ?: e.selection().current.value?.deviceId ?: return
        val arg = parameters[keyArg].orEmpty()
        runCatching {
            when (parameters[keyAction]) {
                "toggle" -> repo.togglePlay(id)
                "up" -> repo.stepVolume(id, 2)
                "down" -> repo.stepVolume(id, -2)
                "preset" -> repo.playPreset(id, arg.toInt())
                "scene" -> repo.server()?.api?.runScene(arg.toLong())
            }
        }
    }
}

private fun act(action: String, device: String?, arg: String = "") = actionRunCallback<WidgetAction>(
    actionParametersOf(keyAction to action, keyDevice to (device ?: ""), keyArg to arg),
)

@Composable
private fun Button(label: String, modifier: GlanceModifier = GlanceModifier, onClick: androidx.glance.action.Action) {
    Text(
        label,
        modifier = modifier
            .background(GlanceTheme.colors.primaryContainer)
            .cornerRadius(12.dp)
            .padding(horizontal = 12.dp, vertical = 8.dp)
            .clickable(onClick),
        style = TextStyle(color = GlanceTheme.colors.onPrimaryContainer, fontWeight = FontWeight.Medium, fontSize = 14.sp),
        maxLines = 1,
    )
}

@Composable
private fun Frame(content: @Composable () -> Unit) {
    Column(
        GlanceModifier.fillMaxSize().background(GlanceTheme.colors.widgetBackground).cornerRadius(20.dp).padding(12.dp),
        verticalAlignment = Alignment.Top,
    ) { content() }
}

class NowPlayingWidget : GlanceAppWidget() {
    override suspend fun provideGlance(context: Context, id: GlanceId) {
        val d = entry(context).selection().current.value
        provideContent { GlanceTheme { NowPlaying(context, d) } }
    }

    @Composable
    private fun NowPlaying(context: Context, d: Device?) {
        Frame {
            if (d == null) {
                Text(context.getString(R.string.no_devices), modifier = GlanceModifier.clickable(actionStartActivity(android.content.Intent(context, MainActivity::class.java))))
                return@Frame
            }
            val np = d.nowPlaying
            val title = if (np == null || np.standby) context.getString(R.string.standby) else np.station ?: np.itemName ?: np.source
            Text(d.name, style = TextStyle(color = GlanceTheme.colors.onSurfaceVariant, fontSize = 12.sp), modifier = GlanceModifier.clickable(actionStartActivity(android.content.Intent(context, MainActivity::class.java))))
            Text(title, style = TextStyle(color = GlanceTheme.colors.onSurface, fontWeight = FontWeight.Bold, fontSize = 16.sp), maxLines = 1)
            np?.streamTitle?.let { Text(it, style = TextStyle(color = GlanceTheme.colors.onSurfaceVariant, fontSize = 13.sp), maxLines = 1) }
            Spacer(GlanceModifier.height(8.dp))
            Row(GlanceModifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Button(if (np?.isPlaying == true) "❚❚" else "▶", onClick = act("toggle", d.deviceId))
                Spacer(GlanceModifier.width(8.dp))
                Button("−", onClick = act("down", d.deviceId))
                Text(" ${d.volume?.level ?: "–"} ", style = TextStyle(color = GlanceTheme.colors.onSurface))
                Button("+", onClick = act("up", d.deviceId))
            }
        }
    }
}

class PresetsWidget : GlanceAppWidget() {
    override suspend fun provideGlance(context: Context, id: GlanceId) {
        val d = entry(context).selection().current.value
        provideContent {
            GlanceTheme {
                Frame {
                    Text(d?.name ?: context.getString(R.string.no_devices), style = TextStyle(color = GlanceTheme.colors.onSurfaceVariant, fontSize = 12.sp))
                    for (row in 0 until 2) {
                        Row(GlanceModifier.fillMaxWidth().padding(top = 6.dp)) {
                            for (col in 1..3) {
                                val slot = row * 3 + col
                                val name = d?.preset(slot)?.name ?: "–"
                                Button("$slot ${name.take(10)}", GlanceModifier.defaultWeight(), onClick = act("preset", d?.deviceId, "$slot"))
                                if (col < 3) Spacer(GlanceModifier.width(6.dp))
                            }
                        }
                    }
                }
            }
        }
    }
}

class ScenesWidget : GlanceAppWidget() {
    override suspend fun provideGlance(context: Context, id: GlanceId) {
        val scenes: List<Scene> = runCatching { entry(context).repo().server()?.api?.scenes() }.getOrNull().orEmpty()
        provideContent {
            GlanceTheme {
                Frame {
                    Text(context.getString(R.string.scenes), style = TextStyle(color = GlanceTheme.colors.onSurfaceVariant, fontSize = 12.sp))
                    if (scenes.isEmpty()) Text(context.getString(R.string.no_scenes), style = TextStyle(color = GlanceTheme.colors.onSurface))
                    scenes.take(4).forEach { s ->
                        Spacer(GlanceModifier.height(6.dp))
                        Button(s.name, GlanceModifier.fillMaxWidth(), onClick = act("scene", null, "${s.id}"))
                    }
                }
            }
        }
    }
}

class NowPlayingWidgetReceiver : GlanceAppWidgetReceiver() {
    override val glanceAppWidget: GlanceAppWidget = NowPlayingWidget()
}

class PresetsWidgetReceiver : GlanceAppWidgetReceiver() {
    override val glanceAppWidget: GlanceAppWidget = PresetsWidget()
}

class ScenesWidgetReceiver : GlanceAppWidgetReceiver() {
    override val glanceAppWidget: GlanceAppWidget = ScenesWidget()
}
