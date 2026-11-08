package io.github.mortendnk.touchhub.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import coil3.compose.SubcomposeAsyncImage
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

/** Rounded card used for every section. */
@Composable
fun SectionCard(
    modifier: Modifier = Modifier,
    title: String? = null,
    action: (@Composable () -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.large,
        color = MaterialTheme.colorScheme.surface,
        border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(Modifier.padding(16.dp)) {
            if (title != null || action != null) {
                Row(Modifier.fillMaxWidth().padding(bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (title != null) {
                        Text(title, style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
                    }
                    action?.invoke()
                }
            }
            content()
        }
    }
}

/**
 * Value slider that only moves when its thumb is dragged, relative to where
 * the drag started. A tap on the track does nothing: a stray touch must never
 * make a speaker loud (same rule as the web UI, see D24).
 */
@Composable
fun SafeSlider(
    value: Int,
    onCommit: (Int) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    min: Int = 0,
    max: Int = 100,
    step: Int = 1,
    enabled: Boolean = true,
) {
    var local by remember { mutableFloatStateOf(value.toFloat()) }
    var dragging by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    var commitJob by remember { mutableStateOf<Job?>(null) }
    val commit by rememberUpdatedState(onCommit)

    LaunchedEffect(value) { if (!dragging) local = value.toFloat() }

    fun snapped(v: Float): Int {
        val s = step.coerceAtLeast(1)
        return (min + ((v - min) / s).roundToInt() * s).coerceIn(min, max)
    }

    fun schedule(v: Int) {
        commitJob?.cancel()
        commitJob = scope.launch {
            delay(150)
            commit(v)
        }
    }

    val accent = MaterialTheme.colorScheme.primary
    val track = MaterialTheme.colorScheme.surfaceVariant
    val thumbSize = 28.dp
    val density = LocalDensity.current

    BoxWithConstraints(
        modifier
            .fillMaxWidth()
            .height(Tokens.touchTarget)
            .semantics {
                contentDescription = label
                progressBarRangeInfo = ProgressBarRangeInfo(local, min.toFloat()..max.toFloat(), ((max - min) / step.coerceAtLeast(1)).coerceAtLeast(1) - 1)
                if (enabled) {
                    setProgress { target ->
                        val v = snapped(target)
                        local = v.toFloat()
                        schedule(v)
                        true
                    }
                }
            },
        contentAlignment = Alignment.CenterStart,
    ) {
        val widthPx = with(density) { maxWidth.toPx() }
        val fraction = if (max == min) 0f else ((local - min) / (max - min)).coerceIn(0f, 1f)

        Box(Modifier.fillMaxWidth().height(10.dp).clip(CircleShape).background(track))
        Box(Modifier.fillMaxWidth(fraction).height(10.dp).clip(CircleShape).background(if (enabled) accent else track))

        val thumbPx = with(density) { thumbSize.toPx() }
        val x = (fraction * widthPx - thumbPx / 2).coerceIn(0f, (widthPx - thumbPx).coerceAtLeast(0f))
        Box(
            Modifier
                .offset { IntOffset(x.roundToInt(), 0) }
                .size(Tokens.touchTarget)
                .offset((-8).dp, 0.dp)
                .pointerInput(enabled, widthPx, min, max) {
                    if (!enabled) return@pointerInput
                    var start = 0f
                    var acc = 0f
                    detectHorizontalDragGestures(
                        onDragStart = {
                            dragging = true
                            start = local
                            acc = 0f
                        },
                        onDragEnd = { dragging = false },
                        onDragCancel = { dragging = false },
                    ) { change, dx ->
                        change.consume()
                        acc += dx
                        val v = snapped(start + acc / widthPx * (max - min))
                        if (v.toFloat() != local) {
                            local = v.toFloat()
                            schedule(v)
                        }
                    }
                },
            contentAlignment = Alignment.Center,
        ) {
            Box(
                Modifier
                    .size(thumbSize)
                    .clip(CircleShape)
                    .background(MaterialTheme.colorScheme.surface)
                    .border(2.dp, if (enabled) accent else track, CircleShape),
            )
        }
    }
}

/** Station or cover art with a monogram fallback. */
@Composable
fun StationArt(url: String?, name: String, size: Dp, modifier: Modifier = Modifier) {
    val shape = RoundedCornerShape(if (size > 80.dp) Tokens.radiusCard else Tokens.radiusTile)
    Box(
        modifier
            .size(size)
            .clip(shape)
            .background(MaterialTheme.colorScheme.primaryContainer),
        contentAlignment = Alignment.Center,
    ) {
        val monogram: @Composable () -> Unit = {
            Text(
                monogram(name),
                color = MaterialTheme.colorScheme.onPrimaryContainer,
                fontWeight = FontWeight.SemiBold,
                style = MaterialTheme.typography.titleLarge.copy(fontSize = MaterialTheme.typography.titleLarge.fontSize * (size.value / 64f)),
            )
        }
        if (url.isNullOrBlank()) {
            monogram()
        } else {
            SubcomposeAsyncImage(
                model = url,
                contentDescription = null,
                contentScale = ContentScale.Fit,
                modifier = Modifier.fillMaxSize(),
                loading = { monogram() },
                error = { monogram() },
            )
        }
    }
}

fun monogram(name: String): String =
    name.split(Regex("\\s+")).filter { it.firstOrNull()?.isLetterOrDigit() == true }.take(2)
        .joinToString("") { it.first().uppercase() }.ifEmpty { "♪" }

/** Small status pill. */
@Composable
fun Pill(text: String, color: androidx.compose.ui.graphics.Color, modifier: Modifier = Modifier) {
    Box(
        modifier
            .clip(CircleShape)
            .background(color.copy(alpha = 0.15f))
            .padding(horizontal = 10.dp, vertical = 3.dp),
    ) {
        Text(text, color = color, style = MaterialTheme.typography.labelMedium)
    }
}
