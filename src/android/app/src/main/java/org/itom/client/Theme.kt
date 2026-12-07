package org.itom.client

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.ui.semantics.Role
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
import androidx.compose.ui.draw.blur
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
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

val Blue = Color(0xFF82D9FF)
val ActionBlue = Color(0xFF8DDFFF)
val Green = Color(0xFF72E9BC)
val Yellow = Color(0xFFF0C56B)
val Red = Color(0xFFFF8490)
val Ink = Color(0xFFF0F2F5)
val Muted = Color(0xFFB7C7E0)
val Panel = Color(0xFF17243B)
val Background = Color(0xFF0C1426)
val OnAccent = Color(0xFF101D32)
val Violet = Color(0xFFC5ACFF)
val Outline = Color(0xFF777E8D)
val Separator = Color(0xFF30343D)
val SelectedSurface = Color(0xFF243B60)

/** Compact visual switch; the entire enclosing row owns the native toggle action. */
@Composable private fun SwitchMark(checked: Boolean, enabled: Boolean) {
    Box(Modifier.size(44.dp, 44.dp), contentAlignment = Alignment.Center) {
        val track by animateColorAsState(if (checked) Blue else Outline.copy(alpha = .55f), label = "switchTrack")
        val thumb by animateDpAsState(if (checked) 17.dp else 3.dp, label = "switchThumb")
        Box(Modifier.size(36.dp, 22.dp).clip(RoundedCornerShape(11.dp))
            .background(track.copy(alpha = if (enabled) 1f else .45f))) {
            Box(Modifier.align(Alignment.CenterStart).offset(x = thumb).size(16.dp)
                .clip(RoundedCornerShape(8.dp)).background(if (checked) OnAccent else Ink))
        }
    }
}

fun phaseColor(p: Phase) = when (p) { Phase.OFF -> Color(0xFF8193A4); Phase.CONNECTING -> Yellow; Phase.CONNECTED -> Green; Phase.ERROR -> Red }
fun phaseName(p: Phase) = when (p) { Phase.OFF -> "Disconnected"; Phase.CONNECTING -> "Connecting"; Phase.CONNECTED -> "Connected"; Phase.ERROR -> "Connection failed" }
fun routeName(action: RouteAction) = when (action) { RouteAction.VPN -> "VPN"; RouteAction.BLOCK -> "Block"; RouteAction.DIRECT -> "Direct" }
fun routeColor(action: RouteAction) = when (action) { RouteAction.VPN -> Blue; RouteAction.BLOCK -> Red; RouteAction.DIRECT -> Green }
fun rttColor(ms: Int?, kind: NetworkKind?) = when (Presentation.networkRttBand(ms, kind)) { 1 -> Green; 2 -> Yellow; 3 -> Red; else -> Muted }
fun appModeName(mode: AppMode) = when (mode) { AppMode.ALL -> "All applications use VPN"; AppMode.EXCLUDE_SELECTED -> "Selected applications bypass VPN"; AppMode.INCLUDE_SELECTED -> "Only selected applications use VPN" }

@Composable fun ItomTheme(content: @Composable () -> Unit) {
    // Keep Android's font scale; the removed in-app multiplier is no longer applied.
    MaterialTheme(
        colorScheme = darkColorScheme(primary = Blue, onPrimary = OnAccent, secondary = Green, onSecondary = OnAccent, tertiary = Violet, onTertiary = OnAccent,
            background = Background, surface = Panel, onBackground = Ink, onSurface = Ink,
            surfaceVariant = Color(0xFF262B34), onSurfaceVariant = Muted, outline = Outline,
            outlineVariant = Separator, error = Red, onError = OnAccent,
            primaryContainer = SelectedSurface, onPrimaryContainer = Ink,
            secondaryContainer = Color(0xFF20352D), onSecondaryContainer = Ink,
            tertiaryContainer = Color(0xFF20352D), onTertiaryContainer = Ink,
            inverseSurface = Color(0xFF303641), inverseOnSurface = Ink, inversePrimary = Blue),
        shapes = Shapes(small = RoundedCornerShape(6.dp), medium = RoundedCornerShape(10.dp), large = RoundedCornerShape(22.dp)),
        typography = Typography(
            headlineSmall = TextStyle(fontSize = 22.sp, lineHeight = 28.sp, fontWeight = FontWeight.Medium),
            titleLarge = TextStyle(fontSize = 20.sp, lineHeight = 26.sp, fontWeight = FontWeight.SemiBold),
            titleMedium = TextStyle(fontSize = 15.sp, lineHeight = 20.sp, fontWeight = FontWeight.Medium),
            bodyLarge = TextStyle(fontSize = 15.sp, lineHeight = 20.sp),
            bodyMedium = TextStyle(fontSize = 14.sp, lineHeight = 19.sp),
            bodySmall = TextStyle(fontSize = 12.sp, lineHeight = 17.sp),
            labelLarge = TextStyle(fontSize = 14.sp, lineHeight = 19.sp, fontWeight = FontWeight.Medium),
            labelMedium = TextStyle(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium),
            labelSmall = TextStyle(fontSize = 11.sp, lineHeight = 14.sp, fontWeight = FontWeight.Medium)
        ), content = {
            // Establish a consistent text color for native tonal lists and surfaces.
            CompositionLocalProvider(LocalContentColor provides Ink, content = content)
        }
    )
}

@Composable fun ItomBackdrop(content: @Composable BoxScope.() -> Unit) {
    Box(Modifier.fillMaxSize().background(Brush.verticalGradient(listOf(Color(0xFF101B37), Background, Color(0xFF151B38))))) {
        // Only the decorative layer is blurred. Text, controls and scrolling remain sharp.
        // On devices without RenderEffect the radial gradients remain a complete fallback.
        Canvas(Modifier.matchParentSize().blur(36.dp)) {
            val r = size.width * .86f
            val top = Offset(size.width * .08f, size.height * .11f)
            val bottom = Offset(size.width * .98f, size.height * .73f)
            drawCircle(Brush.radialGradient(listOf(Color(0xFF2356A0), Color.Transparent), center = top, radius = r), r, top)
            drawCircle(Brush.radialGradient(listOf(Color(0xFF4F327F), Color.Transparent), center = bottom, radius = r), r, bottom)
        }
        content()
    }
}

// Shared liquid-glass treatment: translucent pigment, directional rim and specular edge.
// This is a lightweight native approximation; no screen capture or per-frame backdrop read.
internal fun Modifier.glassSurface(accent: Color? = null, radius: Dp = 22.dp): Modifier {
    val shape = RoundedCornerShape(radius)
    val hue = accent ?: Color(0xFF729CD8)
    return clip(shape)
        .background(Brush.linearGradient(listOf(hue.copy(alpha = if (accent == null) .17f else .24f),
            Color(0xFF17233A).copy(alpha = .87f), Color(0xFF18213B).copy(alpha = .79f))))
        .border(1.dp, Brush.linearGradient(listOf(Color.White.copy(alpha = .27f),
            hue.copy(alpha = .16f), Color.White.copy(alpha = .035f), hue.copy(alpha = .30f))), shape)
}

internal val PageInset = 16.dp
internal val SectionGap = 12.dp
internal val CardInset = 12.dp
internal val ControlGap = 4.dp
internal val OptionMinHeight = 48.dp

@Composable fun PageColumn(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = PageInset, vertical = 4.dp),
        verticalArrangement = Arrangement.spacedBy(SectionGap), content = content)
}

/** A tonal surface for genuinely grouped content, not a decorative outline. */
@Composable fun TonalPanel(
    modifier: Modifier = Modifier, accent: Color? = null, contentPadding: Dp = CardInset,
    onClick: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit
) {
    Column(modifier.glassSurface(accent)
        .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
        .padding(contentPadding), verticalArrangement = Arrangement.spacedBy(ControlGap), content = content)
}

/** Section heading is outside the list, with no redundant containing card. */
@Composable fun ListSection(title: String, content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        UiLabel(title, style = MaterialTheme.typography.titleMedium, color = Muted,
            modifier = Modifier.padding(start = 2.dp))
        Column(Modifier.fillMaxWidth().glassSurface(radius = 18.dp).padding(horizontal = 12.dp), content = content)
    }
}

@Composable fun RowDivider() {
    HorizontalDivider(color = Separator, thickness = 1.dp)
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

/** Explanatory content is readable at any font scale. Keep regular labels short. */
@Composable fun SmallNote(text: String, modifier: Modifier = Modifier, color: Color = Muted, reveal: Boolean = true) {
    Text(text, modifier = modifier, color = color, style = MaterialTheme.typography.bodySmall,
        maxLines = if (reveal) Int.MAX_VALUE else 1, overflow = if (reveal) TextOverflow.Clip else TextOverflow.Ellipsis)
}

/** Identical min-height, alignment and gaps for all toggle rows. */
@Composable fun OptionRow(title: String, checked: Boolean, change: (Boolean) -> Unit, subtitle: String? = null, enabled: Boolean = true) {
    Row(Modifier.fillMaxWidth().heightIn(min = OptionMinHeight).toggleable(value = checked, enabled = enabled, role = Role.Switch, onValueChange = change).padding(vertical = 3.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(ControlGap)) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.Center) {
            UiLabel(title, style = MaterialTheme.typography.bodyLarge)
            if (subtitle != null) SmallNote(subtitle, reveal = false)
        }
        SwitchMark(checked, enabled)
    }
}

/** Bounded, single-line labels adapt locally without changing the system font scale. */
@Composable fun FitText(text: String, modifier: Modifier = Modifier, color: Color = Ink, maxSize: Int = 28, minSize: Int = 14, align: TextAlign = TextAlign.Start) {
    BasicText(text, modifier, style = MaterialTheme.typography.bodyLarge.copy(color = color, fontWeight = FontWeight.Medium,
        fontFeatureSettings = "tnum", textAlign = align, lineHeight = TextUnit.Unspecified), maxLines = 1, overflow = TextOverflow.Ellipsis,
        autoSize = TextAutoSize.StepBased(minFontSize = minSize.sp, maxFontSize = maxSize.sp, stepSize = 1.sp))
}
