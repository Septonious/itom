package org.itom.client

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.blur
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.itom.domain.*

val Blue = Color(0xFF53C8FF)
val ActionBlue = Color(0xFF85DEFF)
val Green = Color(0xFF27E6A0)
val Yellow = Color(0xFFFFC34F)
val Red = Color(0xFFFF5555)
val Ink = Color(0xFFF8FAFB)
val Muted = Color(0xFFB8C0C6)
val Panel = Color(0xFF121619)
val Background = Color(0xFF080A0C)
val OnAccent = Color(0xFF06101C)
val Silver = Color(0xFFD0D5DA)
val Outline = Color(0xFF78858D)

@Composable fun ItomSwitch(checked: Boolean, onCheckedChange: (Boolean) -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Switch(checked = checked, onCheckedChange = onCheckedChange, modifier = modifier, enabled = enabled,
        colors = SwitchDefaults.colors(
            checkedThumbColor = Color(0xFF05291D), checkedTrackColor = Green, checkedBorderColor = Green,
            uncheckedThumbColor = Muted, uncheckedTrackColor = Color(0xFF1C2227), uncheckedBorderColor = Outline,
            disabledCheckedThumbColor = Color(0xFF91C2AC), disabledCheckedTrackColor = Color(0xFF193E36),
            disabledUncheckedThumbColor = Muted.copy(alpha = .4f), disabledUncheckedTrackColor = Color(0xFF12181B)))
}

internal fun homeAccentEnabled(p: Phase) = p == Phase.CONNECTED
fun phaseColor(p: Phase) = when (p) { Phase.OFF, Phase.CONNECTING -> Silver; Phase.CONNECTED -> Green; Phase.ERROR -> Red }
fun phaseName(p: Phase) = when (p) { Phase.OFF -> "Disconnected"; Phase.CONNECTING -> "Connecting"; Phase.CONNECTED -> "Connected"; Phase.ERROR -> "Disconnected due to an error" }
fun routeName(action: RouteAction) = when (action) { RouteAction.VPN -> "VPN"; RouteAction.BLOCK -> "Block"; RouteAction.DIRECT -> "Direct" }
fun routeColor(action: RouteAction) = when (action) { RouteAction.VPN -> Blue; RouteAction.BLOCK -> Red; RouteAction.DIRECT -> Green }
fun rttColor(ms: Int?, kind: NetworkKind?) = when (Presentation.networkRttBand(ms, kind)) { 1 -> Green; 2 -> Yellow; 3 -> Red; else -> Muted }
fun appModeName(mode: AppMode) = when (mode) { AppMode.ALL -> "All applications use VPN"; AppMode.EXCLUDE_SELECTED -> "Selected applications bypass VPN"; AppMode.INCLUDE_SELECTED -> "Only selected applications use VPN" }

@Composable fun ItomTheme(content: @Composable () -> Unit) {
    // Keep Android's font scale; the removed in-app multiplier is no longer applied.
    MaterialTheme(
        colorScheme = darkColorScheme(primary = Blue, onPrimary = OnAccent, secondary = Green, onSecondary = OnAccent, tertiary = ActionBlue, onTertiary = OnAccent,
            background = Background, surface = Panel, onBackground = Ink, onSurface = Ink,
            surfaceVariant = Color(0xFF1C2227), onSurfaceVariant = Muted, outline = Outline,
            outlineVariant = Outline.copy(alpha = .6f), surfaceTint = Color.Transparent, error = Red, onError = OnAccent,
            primaryContainer = Color(0xFF123458), onPrimaryContainer = Ink,
            secondaryContainer = Color(0xFF0D3932), onSecondaryContainer = Ink,
            tertiaryContainer = Color(0xFF0D3932), onTertiaryContainer = Ink,
            inverseSurface = Color(0xFF232B30), inverseOnSurface = Ink, inversePrimary = Blue,
            surfaceDim = Background, surfaceBright = Color(0xFF303A40),
            surfaceContainerLowest = Background, surfaceContainerLow = Color(0xFF101518),
            surfaceContainer = Panel, surfaceContainerHigh = Color(0xFF1E262A),
            surfaceContainerHighest = Color(0xFF293339), scrim = Color.Black,
            errorContainer = Color(0xFF451D1D), onErrorContainer = Color(0xFFFFCCCC)),
        shapes = Shapes(small = RoundedCornerShape(12.dp), medium = RoundedCornerShape(18.dp), large = RoundedCornerShape(24.dp)),
        typography = Typography(
            headlineSmall = TextStyle(fontSize = 24.sp, lineHeight = 30.sp, fontWeight = FontWeight.Medium),
            titleLarge = TextStyle(fontSize = 22.sp, lineHeight = 28.sp, fontWeight = FontWeight.Medium),
            titleMedium = TextStyle(fontSize = 16.sp, lineHeight = 22.sp, fontWeight = FontWeight.Medium),
            bodyLarge = TextStyle(fontSize = 15.sp, lineHeight = 22.sp),
            bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 20.sp),
            bodySmall = TextStyle(fontSize = 12.sp, lineHeight = 17.sp),
            labelLarge = TextStyle(fontSize = 14.sp, lineHeight = 19.sp, fontWeight = FontWeight.Medium),
            labelMedium = TextStyle(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium),
            labelSmall = TextStyle(fontSize = 11.sp, lineHeight = 14.sp, fontWeight = FontWeight.Medium)
        ), content = {
            // Gradient panels are Columns, not Surfaces: establish their inherited text color explicitly.
            CompositionLocalProvider(LocalContentColor provides Ink, content = content)
        }
    )
}

@Composable fun ItomBackdrop(homePhase: Phase? = null, content: @Composable BoxScope.() -> Unit) {
    val illumination by animateFloatAsState(if (homePhase == null || homeAccentEnabled(homePhase)) 1f else 0f, tween(650), label = "backdropIllumination")
    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Color(0xFF101416), Background, Color(0xFF0C1012))))) {
        // Only a static, decorative ambient-light layer is blurred. Controls retain their RC16 geometry.
        // On API 29/30 the analytic gradients remain the fallback.
        Canvas(Modifier.matchParentSize().blur(28.dp)) {
            val r = size.width.coerceAtLeast(1f) * .77f
            val top = Offset(size.width * .92f, size.height * .10f)
            val bottom = Offset(size.width * .10f, size.height * .81f)
            drawCircle(Brush.radialGradient(listOf(Blue.copy(alpha = .13f * illumination), Color.Transparent), center = top, radius = r), r, top)
            drawCircle(Brush.radialGradient(listOf(Green.copy(alpha = .07f * illumination), Color.Transparent), center = bottom, radius = r), r, bottom)
        }
        content()
    }
}

// Shared layout rhythm for every regular screen. Minimum heights, not fixed
// heights: Android font scaling and the platform touch target are preserved.
internal val PageInset = 16.dp
internal val SectionGap = 10.dp
internal val CardInset = 12.dp
internal val ControlGap = 6.dp
internal val OptionMinHeight = 52.dp

@Composable fun PageColumn(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = PageInset, vertical = ControlGap), verticalArrangement = Arrangement.spacedBy(SectionGap), content = content)
}

@Composable fun InfoCard(
    modifier: Modifier = Modifier, accent: Color? = null, contentPadding: Dp = CardInset,
    onClick: (() -> Unit)? = null, accentStrength: Float = 1f,
    content: @Composable ColumnScope.() -> Unit
) {
    val shape = RoundedCornerShape(22.dp)
    // Mix pigment into an opaque slate base rather than fading to black.
    // The full card retains its accent, matching the existing icon badges.
    val strength = if (accent == null) 0f else accentStrength.coerceIn(0f, 1f)
    val hue = accent ?: Silver
    Column(modifier.clip(shape)
        .background(Brush.linearGradient(listOf(
            lerp(Color(0xFF1A2024), hue, .27f * strength),
            lerp(Color(0xFF151B1F), hue, .16f * strength),
            lerp(Color(0xFF12171A), hue, .10f * strength))))
        .border(1.dp, Brush.linearGradient(listOf(
            lerp(Outline.copy(alpha = .58f), hue.copy(alpha = .72f), strength),
            lerp(Outline.copy(alpha = .30f), hue.copy(alpha = .46f), strength),
            lerp(Outline.copy(alpha = .22f), hue.copy(alpha = .32f), strength))), shape)
        .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
        .padding(contentPadding), verticalArrangement = Arrangement.spacedBy(ControlGap), content = content)
}

/** Regular UI labels occupy exactly one line. Keep the unshortened text in
 * Compose semantics; explicit content views (messages, logs, dialogs) use Text. */
@Composable fun UiLabel(
    text: String, modifier: Modifier = Modifier, color: Color = Color.Unspecified,
    fontSize: TextUnit = TextUnit.Unspecified, fontWeight: FontWeight? = null,
    fontFamily: FontFamily? = null, letterSpacing: TextUnit = TextUnit.Unspecified,
    textAlign: TextAlign? = null, lineHeight: TextUnit = TextUnit.Unspecified,
    maxLines: Int = 1, overflow: TextOverflow = TextOverflow.Ellipsis,
    style: TextStyle = LocalTextStyle.current
) {
    Text(text = text, modifier = modifier, color = color, fontSize = fontSize,
        fontWeight = fontWeight, fontFamily = fontFamily, letterSpacing = letterSpacing,
        textAlign = textAlign, lineHeight = lineHeight, maxLines = 1,
        softWrap = false, overflow = TextOverflow.Ellipsis, style = style)
}

/** Long explanatory notes stay one line in the main UI. Tap an ellipsized
 * note for its complete text, rather than losing important configuration help. */
@Composable fun SmallNote(text: String, modifier: Modifier = Modifier, color: Color = Muted, reveal: Boolean = true) {
    var clipped by remember(text) { mutableStateOf(false) }
    var expanded by remember(text) { mutableStateOf(false) }
    val interactive = reveal && clipped
    Text(text, modifier = modifier.then(if (interactive) Modifier.clickable(onClickLabel = "Read full note") { expanded = true } else Modifier),
        color = color, style = MaterialTheme.typography.bodySmall, maxLines = 1, softWrap = false,
        overflow = TextOverflow.Ellipsis, onTextLayout = { clipped = it.hasVisualOverflow || (it.lineCount > 0 && it.isLineEllipsized(0)) })
    if (expanded) AlertDialog(onDismissRequest = { expanded = false }, title = { UiLabel("Information") },
        text = { Text(text, style = MaterialTheme.typography.bodyMedium) }, confirmButton = { TextButton(onClick = { expanded = false }) { UiLabel("Close") } })
}

/** Identical min-height, alignment and gaps for all toggle rows. */
@Composable fun OptionRow(title: String, checked: Boolean, change: (Boolean) -> Unit, subtitle: String? = null, enabled: Boolean = true) {
    Row(Modifier.fillMaxWidth().heightIn(min = OptionMinHeight),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(ControlGap)) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            UiLabel(title, style = MaterialTheme.typography.bodyMedium)
            if (subtitle != null) SmallNote(subtitle, reveal = false)
        }
        ItomSwitch(checked, change, enabled = enabled)
    }
}

/** Bounded, single-line labels adapt locally without changing the system font scale. */
@Composable fun FitText(text: String, modifier: Modifier = Modifier, color: Color = Ink, maxSize: Int = 28, minSize: Int = 14, align: TextAlign = TextAlign.Start) {
    BasicText(text, modifier, style = MaterialTheme.typography.bodyLarge.copy(color = color, fontWeight = FontWeight.Medium,
        fontFeatureSettings = "tnum", textAlign = align, lineHeight = TextUnit.Unspecified), maxLines = 1, overflow = TextOverflow.Ellipsis,
        autoSize = TextAutoSize.StepBased(minFontSize = minSize.sp, maxFontSize = maxSize.sp, stepSize = 1.sp))
}
