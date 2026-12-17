package com.httpsms.ui.theme

import android.app.Activity
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.platform.LocalView
import androidx.core.view.WindowCompat

// Saubhagya AI palette, the same tokens as the web dashboard and the
// Saubhagya AI phone app: forest green, marigold accent, warm cream canvas.
val SgPrimary = Color(0xFF0B3B2E)      // forest
val SgPrimary2 = Color(0xFF14684F)     // forest-2, links and active states
val SgPrimarySoft = Color(0xFFE8F2EE)  // forest-50
val SgCanvas = Color(0xFFFBF8F3)       // cream
val SgInk = Color(0xFF0B1F18)
val SgMuted = Color(0xFF55635D)        // ink-2
val SgGold = Color(0xFFF5B83D)         // marigold
val SgGoldSoft = Color(0xFFFEF6E4)     // marigold-50
val SgGoldInk = Color(0xFF7A5410)
val SgSuccess = Color(0xFF14684F)
val SgSuccessSoft = Color(0xFFE8F2EE)
val SgLine = Color(0xFFE7E2D9)
val SgLive = Color(0xFF22C55E)

/** Colours that the Material scheme has no slot for. */
data class SgExtraColors(
    val hero: Color,
    val onHero: Color,
    val onHeroMuted: Color,
    val gold: Color,
    val onGold: Color,
)

private val LightExtras = SgExtraColors(
    hero = SgPrimary,
    onHero = Color.White,
    onHeroMuted = Color(0xFFB9D6CB),
    gold = SgGold,
    onGold = SgInk,
)

private val DarkExtras = SgExtraColors(
    hero = Color(0xFF0F4A3A),
    onHero = Color.White,
    onHeroMuted = Color(0xFFB9D6CB),
    gold = SgGold,
    onGold = SgInk,
)

val LocalSgColors = staticCompositionLocalOf { LightExtras }

private val LightColorScheme = lightColorScheme(
    primary = SgPrimary,
    onPrimary = Color.White,
    primaryContainer = SgPrimarySoft,
    onPrimaryContainer = SgPrimary,
    secondary = SgSuccess,
    onSecondary = Color.White,
    secondaryContainer = SgSuccessSoft,
    onSecondaryContainer = SgSuccess,
    tertiary = SgGoldInk,
    onTertiary = Color.White,
    tertiaryContainer = SgGoldSoft,
    onTertiaryContainer = SgGoldInk,
    background = SgCanvas,
    onBackground = SgInk,
    surface = Color.White,
    onSurface = SgInk,
    surfaceVariant = Color(0xFFF3EFE8),
    onSurfaceVariant = SgMuted,
    surfaceContainerHighest = Color(0xFFE7E2D9),
    outline = Color(0xFFD5CEC2),
    outlineVariant = SgLine,
    error = Color(0xFFB42318),
    errorContainer = Color(0xFFFEF3F2),
    onErrorContainer = Color(0xFFB42318),
)

private val DarkColorScheme = darkColorScheme(
    primary = Color(0xFF7FD4AC),
    onPrimary = Color(0xFF00382A),
    primaryContainer = Color(0xFF123F33),
    onPrimaryContainer = Color(0xFFBDEBD5),
    secondary = Color(0xFF7FD4AC),
    onSecondary = Color(0xFF00382A),
    secondaryContainer = Color(0xFF123F33),
    onSecondaryContainer = Color(0xFFBDEBD5),
    tertiary = SgGold,
    onTertiary = Color(0xFF3F2B05),
    tertiaryContainer = Color(0xFF4A3510),
    onTertiaryContainer = Color(0xFFFCDDA0),
    background = Color(0xFF0B1512),
    onBackground = Color(0xFFEDF2EF),
    surface = Color(0xFF14201C),
    onSurface = Color(0xFFEDF2EF),
    surfaceVariant = Color(0xFF1D2B26),
    onSurfaceVariant = Color(0xFFA9B8B1),
    surfaceContainerHighest = Color(0xFF2A3A34),
    outline = Color(0xFF3F524A),
    outlineVariant = Color(0xFF24332E),
    error = Color(0xFFFFB4AB),
    errorContainer = Color(0xFF4A1512),
    onErrorContainer = Color(0xFFFFB4AB),
)

@Composable
fun HttpSmsTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit
) {
    // Brand colours are fixed: Material You dynamic colour is off on purpose.
    val colorScheme = if (darkTheme) DarkColorScheme else LightColorScheme
    val extras = if (darkTheme) DarkExtras else LightExtras

    val view = LocalView.current
    if (!view.isInEditMode) {
        SideEffect {
            val window = (view.context as Activity).window
            @Suppress("DEPRECATION")
            window.statusBarColor = colorScheme.background.toArgb()
            WindowCompat.getInsetsController(window, view).isAppearanceLightStatusBars = !darkTheme
        }
    }

    androidx.compose.runtime.CompositionLocalProvider(LocalSgColors provides extras) {
        MaterialTheme(
            colorScheme = colorScheme,
            typography = Typography,
        ) {
            // Text on plain backgrounds (not inside a Surface) must follow the theme too, or it
            // stays black in dark mode.
            androidx.compose.runtime.CompositionLocalProvider(
                androidx.compose.material3.LocalContentColor provides colorScheme.onBackground,
                content = content,
            )
        }
    }
}
