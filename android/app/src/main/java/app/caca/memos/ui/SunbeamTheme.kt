package app.caca.memos.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

data class AccentSpec(
    val id: String,
    val labelZh: String,
    val labelEn: String,
    val lightColor: Color,
    val darkColor: Color,
    val lightFg: Color,
    val darkFg: Color,
    val lightSoft: Color,
    val darkSoft: Color,
    val lightInk: Color,
    val darkInk: Color,
    val swatch: Color,
)

val SunbeamAccents = listOf(
    AccentSpec(
        id = "pine",
        labelZh = "墨绿",
        labelEn = "Ink Pine",
        lightColor = Color(0xFF2D5E4C),
        darkColor = Color(0xFF4C9277),
        lightFg = Color(0xFFFAF8F4),
        darkFg = Color(0xFFFAF8F4),
        lightSoft = Color(0x1C2D5E4C),
        darkSoft = Color(0x2E4C9277),
        lightInk = Color(0xFF2D5E4C),
        darkInk = Color(0xFF6BC09F),
        swatch = Color(0xFF2D5E4C),
    ),
    AccentSpec(
        id = "sunbeam",
        labelZh = "日光黄",
        labelEn = "Sunbeam",
        lightColor = Color(0xFFFFCC00),
        darkColor = Color(0xFFFFCC00),
        lightFg = Color(0xFF161412),
        darkFg = Color(0xFF161412),
        lightSoft = Color(0x36FFCC00),
        darkSoft = Color(0x2EFFCC00),
        lightInk = Color(0xFF996E00),
        darkInk = Color(0xFFFFD43B),
        swatch = Color(0xFFFFCC00),
    ),
    AccentSpec(
        id = "cobalt",
        labelZh = "钴蓝",
        labelEn = "Cobalt",
        lightColor = Color(0xFF3A66B0),
        darkColor = Color(0xFF5E8DD6),
        lightFg = Color(0xFFFAF8F4),
        darkFg = Color(0xFFFAF8F4),
        lightSoft = Color(0x1F3A66B0),
        darkSoft = Color(0x2E5E8DD6),
        lightInk = Color(0xFF3A66B0),
        darkInk = Color(0xFF7AA7EB),
        swatch = Color(0xFF3A66B0),
    ),
    AccentSpec(
        id = "iris",
        labelZh = "鸢尾紫",
        labelEn = "Iris",
        lightColor = Color(0xFF6E54A3),
        darkColor = Color(0xFF977BCE),
        lightFg = Color(0xFFFAF8F4),
        darkFg = Color(0xFF161412),
        lightSoft = Color(0x1F6E54A3),
        darkSoft = Color(0x2E977BCE),
        lightInk = Color(0xFF6E54A3),
        darkInk = Color(0xFFB299E3),
        swatch = Color(0xFF6E54A3),
    ),
    AccentSpec(
        id = "vermilion",
        labelZh = "朱砂红",
        labelEn = "Vermilion",
        lightColor = Color(0xFFC2483E),
        darkColor = Color(0xFFDF6B61),
        lightFg = Color(0xFFFAF8F4),
        darkFg = Color(0xFFFAF8F4),
        lightSoft = Color(0x1FC2483E),
        darkSoft = Color(0x2EDF6B61),
        lightInk = Color(0xFFC2483E),
        darkInk = Color(0xFFEB847B),
        swatch = Color(0xFFC2483E),
    ),
)

fun findAccentSpec(id: String): AccentSpec =
    SunbeamAccents.firstOrNull { it.id == id } ?: SunbeamAccents.first()

@Immutable
data class SunbeamPalette(
    val isDark: Boolean,
    val canvas: Color,
    val background: Color,
    val card: Color,
    val text: Color,
    val textMuted: Color,
    val textFaint: Color,
    val border: Color,
    val borderSoft: Color,
    val flat: Color,
    val thumb: Color,
    val navBg: Color,
    val danger: Color,
    val dangerSoft: Color,
    val todo: Color,
    val todoBg: Color,
    val done: Color,
    val doneBg: Color,
    val accent: Color,
    val accentFg: Color,
    val accentSoft: Color,
    val accentInk: Color,
)

val LocalSunbeam = staticCompositionLocalOf {
    buildSunbeamPalette(dark = false, accentId = "pine")
}

fun buildSunbeamPalette(dark: Boolean, accentId: String): SunbeamPalette {
    val acc = findAccentSpec(accentId)
    return if (dark) {
        SunbeamPalette(
            isDark = true,
            canvas = Color(0xFF141210),
            background = Color(0xFF090807),
            card = Color(0xFF23201D),
            text = Color(0xFFFAF8F4),
            textMuted = Color(0xFFBFB9B0),
            textFaint = Color(0xFF8E8880),
            border = Color(0xFF322E2A),
            borderSoft = Color(0x14FFFFFF),
            flat = Color(0x12FFFFFF),
            thumb = Color(0xFF3D3935),
            navBg = Color(0xF5141210),
            danger = Color(0xFFEF6F5C),
            dangerSoft = Color(0x29EF6F5C),
            todo = Color(0xFFFFD43B),
            todoBg = Color(0x2EFFCC00),
            done = Color(0xFF34D37C),
            doneBg = Color(0x2E34D37C),
            accent = acc.darkColor,
            accentFg = acc.darkFg,
            accentSoft = acc.darkSoft,
            accentInk = acc.darkInk,
        )
    } else {
        SunbeamPalette(
            isDark = false,
            canvas = Color(0xFFF3F0E9),
            background = Color(0xFFFAF8F4),
            card = Color(0xFFFFFFFF),
            text = Color(0xFF161412),
            textMuted = Color(0xFF6B6661),
            textFaint = Color(0xFF96918B),
            border = Color(0xFFDED9D0),
            borderSoft = Color(0x14161412),
            flat = Color(0x0D14120E),
            thumb = Color(0xFFFFFFFF),
            navBg = Color(0xF5FAF8F4),
            danger = Color(0xFFD43C24),
            dangerSoft = Color(0x1CD43C24),
            todo = Color(0xFF996E00),
            todoBg = Color(0x38FFCC00),
            done = Color(0xFF1F9D5A),
            doneBg = Color(0x241F9D5A),
            accent = acc.lightColor,
            accentFg = acc.lightFg,
            accentSoft = acc.lightSoft,
            accentInk = acc.lightInk,
        )
    }
}

@Composable
fun CacaSunbeamTheme(
    themeMode: String,
    accentId: String,
    content: @Composable () -> Unit,
) {
    val dark = when (themeMode) {
        "dark" -> true
        "light" -> false
        else -> isSystemInDarkTheme()
    }
    val palette = buildSunbeamPalette(dark = dark, accentId = accentId)
    val colorScheme = if (dark) {
        darkColorScheme(
            primary = palette.accent,
            onPrimary = palette.accentFg,
            background = palette.canvas,
            onBackground = palette.text,
            surface = palette.card,
            onSurface = palette.text,
            surfaceVariant = palette.flat,
            onSurfaceVariant = palette.textMuted,
            outline = palette.border,
            error = palette.danger,
        )
    } else {
        lightColorScheme(
            primary = palette.accent,
            onPrimary = palette.accentFg,
            background = palette.canvas,
            onBackground = palette.text,
            surface = palette.card,
            onSurface = palette.text,
            surfaceVariant = palette.flat,
            onSurfaceVariant = palette.textMuted,
            outline = palette.border,
            error = palette.danger,
        )
    }

    CompositionLocalProvider(LocalSunbeam provides palette) {
        MaterialTheme(colorScheme = colorScheme, content = content)
    }
}
