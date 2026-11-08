package io.github.mortendnk.touchhub.ui

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp

/**
 * Colors from server/web/src/design/tokens.json, the design tokens shared
 * with the web UI. Keep both in sync.
 */
object Tokens {
    object Light {
        val bg = Color(0xFFF5F2EC)
        val surface = Color(0xFFFFFFFF)
        val surface2 = Color(0xFFECE8DF)
        val line = Color(0xFFDDD8CC)
        val text = Color(0xFF1B1A17)
        val muted = Color(0xFF69655C)
        val accent = Color(0xFFB9542C)
        val accentSoft = Color(0xFFF3E1D6)
        val onAccent = Color(0xFFFFFFFF)
        val ok = Color(0xFF2C7A57)
        val warn = Color(0xFFA8701A)
        val danger = Color(0xFFAD3434)
    }

    object Dark {
        val bg = Color(0xFF111214)
        val surface = Color(0xFF1A1C1F)
        val surface2 = Color(0xFF23262A)
        val line = Color(0xFF30343A)
        val text = Color(0xFFEBE8E1)
        val muted = Color(0xFF9B968C)
        val accent = Color(0xFFE2794D)
        val accentSoft = Color(0xFF3A261C)
        val onAccent = Color(0xFF1A0F0A)
        val ok = Color(0xFF4FB487)
        val warn = Color(0xFFDCA54B)
        val danger = Color(0xFFE36A6A)
    }

    val radiusTile = 14.dp
    val radiusCard = 22.dp
    val touchTarget = 44.dp
}

/** Status colors that Material 3 has no slot for. */
@Immutable
data class StatusColors(val ok: Color, val warn: Color, val muted: Color, val line: Color)

val LocalStatusColors = staticCompositionLocalOf { StatusColors(Tokens.Light.ok, Tokens.Light.warn, Tokens.Light.muted, Tokens.Light.line) }

private val lightScheme = lightColorScheme(
    primary = Tokens.Light.accent,
    onPrimary = Tokens.Light.onAccent,
    primaryContainer = Tokens.Light.accentSoft,
    onPrimaryContainer = Tokens.Light.accent,
    secondary = Tokens.Light.muted,
    secondaryContainer = Tokens.Light.surface2,
    onSecondaryContainer = Tokens.Light.text,
    tertiary = Tokens.Light.accent,
    background = Tokens.Light.bg,
    onBackground = Tokens.Light.text,
    surface = Tokens.Light.surface,
    onSurface = Tokens.Light.text,
    surfaceVariant = Tokens.Light.surface2,
    onSurfaceVariant = Tokens.Light.muted,
    surfaceContainer = Tokens.Light.surface,
    surfaceContainerHigh = Tokens.Light.surface2,
    surfaceContainerHighest = Tokens.Light.surface2,
    surfaceContainerLow = Tokens.Light.surface,
    surfaceContainerLowest = Tokens.Light.bg,
    surfaceBright = Tokens.Light.surface2,
    surfaceDim = Tokens.Light.bg,
    surfaceTint = Tokens.Light.surface,
    inverseSurface = Tokens.Light.text,
    inverseOnSurface = Tokens.Light.bg,
    inversePrimary = Tokens.Light.accentSoft,
    outline = Tokens.Light.line,
    outlineVariant = Tokens.Light.line,
    error = Tokens.Light.danger,
)

private val darkScheme = darkColorScheme(
    primary = Tokens.Dark.accent,
    onPrimary = Tokens.Dark.onAccent,
    primaryContainer = Tokens.Dark.accentSoft,
    onPrimaryContainer = Tokens.Dark.accent,
    secondary = Tokens.Dark.muted,
    secondaryContainer = Tokens.Dark.surface2,
    onSecondaryContainer = Tokens.Dark.text,
    tertiary = Tokens.Dark.accent,
    background = Tokens.Dark.bg,
    onBackground = Tokens.Dark.text,
    surface = Tokens.Dark.surface,
    onSurface = Tokens.Dark.text,
    surfaceVariant = Tokens.Dark.surface2,
    onSurfaceVariant = Tokens.Dark.muted,
    surfaceContainer = Tokens.Dark.surface,
    surfaceContainerHigh = Tokens.Dark.surface2,
    surfaceContainerHighest = Tokens.Dark.surface2,
    surfaceContainerLow = Tokens.Dark.surface,
    surfaceContainerLowest = Tokens.Dark.bg,
    surfaceBright = Tokens.Dark.surface2,
    surfaceDim = Tokens.Dark.bg,
    surfaceTint = Tokens.Dark.surface,
    inverseSurface = Tokens.Dark.text,
    inverseOnSurface = Tokens.Dark.bg,
    inversePrimary = Tokens.Dark.accentSoft,
    outline = Tokens.Dark.line,
    outlineVariant = Tokens.Dark.line,
    error = Tokens.Dark.danger,
)

private val typography = Typography(
    displaySmall = TextStyle(fontSize = 28.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.02).em),
    titleLarge = TextStyle(fontSize = 22.sp, fontWeight = FontWeight.SemiBold),
    titleMedium = TextStyle(fontSize = 18.sp, fontWeight = FontWeight.SemiBold),
    bodyLarge = TextStyle(fontSize = 16.sp),
    bodyMedium = TextStyle(fontSize = 15.sp),
    labelMedium = TextStyle(fontSize = 12.sp, fontWeight = FontWeight.SemiBold, letterSpacing = 0.06.em),
)

private val shapes = Shapes(
    small = RoundedCornerShape(8.dp),
    medium = RoundedCornerShape(Tokens.radiusTile),
    large = RoundedCornerShape(Tokens.radiusCard),
)

/**
 * TouchHub theme. With [dynamicColor] on Android 12+ the wallpaper colors
 * (Material You) replace the brand colors; layout, type and shapes stay.
 */
@Composable
fun TouchHubTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    dynamicColor: Boolean = false,
    content: @Composable () -> Unit,
) {
    val scheme: ColorScheme = when {
        dynamicColor && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> {
            val ctx = LocalContext.current
            if (darkTheme) dynamicDarkColorScheme(ctx) else dynamicLightColorScheme(ctx)
        }
        darkTheme -> darkScheme
        else -> lightScheme
    }
    val status = if (darkTheme) {
        StatusColors(Tokens.Dark.ok, Tokens.Dark.warn, Tokens.Dark.muted, Tokens.Dark.line)
    } else {
        StatusColors(Tokens.Light.ok, Tokens.Light.warn, Tokens.Light.muted, Tokens.Light.line)
    }

    androidx.compose.runtime.CompositionLocalProvider(LocalStatusColors provides status) {
        MaterialTheme(colorScheme = scheme, typography = typography, shapes = shapes, content = content)
    }
}
