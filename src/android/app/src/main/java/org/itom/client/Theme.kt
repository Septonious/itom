package org.itom.client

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

val Blue = Color(0xFF6ACDFF)
val ActionBlue = Color(0xFF6ACDFF)
val Green = Color(0xFF37E5B0)
val Yellow = Color(0xFFFFCF67)
val Red = Color(0xFFFF6685)
val Ink = Color(0xFFF3F7FF)
val Muted = Color(0xFFB0BED2)
val Panel = Color(0xFF131B26)
val Background = Color(0xFF080C12)
val OnAccent = Color(0xFF04121F)
val Violet = Color(0xFFB893FF)
val Outline = Color(0xFF71849A)

@Composable fun ItomSwitch(checked: Boolean, onCheckedChange: (Boolean) -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Switch(checked = checked, onCheckedChange = onCheckedChange, modifier = modifier, enabled = enabled,
        colors = SwitchDefaults.colors(
            checkedThumbColor = Color(0xFF05291D), checkedTrackColor = Green, checkedBorderColor = Green,
            uncheckedThumbColor = Muted, uncheckedTrackColor = Color(0xFF182337), uncheckedBorderColor = Outline,
            disabledCheckedThumbColor = Color(0xFF91C2AC), disabledCheckedTrackColor = Color(0xFF244C3D),
            disabledUncheckedThumbColor = Muted.copy(alpha = .4f), disabledUncheckedTrackColor = Color(0xFF101827)))
}

fun phaseColor(p: Phase) = when (p) { Phase.OFF -> Color(0xFF8193A4); Phase.CONNECTING -> Yellow; Phase.CONNECTED -> Green; Phase.ERROR -> Red }
fun phaseName(p: Phase) = when (p) { Phase.OFF -> "Disconnected"; Phase.CONNECTING -> "Connecting"; Phase.CONNECTED -> "Connected"; Phase.ERROR -> "Disconnected due to an error" }
fun routeName(action: RouteAction) = when (action) { RouteAction.VPN -> "VPN"; RouteAction.BLOCK -> "Block"; RouteAction.DIRECT -> "Direct" }
fun routeColor(action: RouteAction) = when (action) { RouteAction.VPN -> Blue; RouteAction.BLOCK -> Red; RouteAction.DIRECT -> Green }
fun rttColor(ms: Int?, kind: NetworkKind?) = when (Presentation.networkRttBand(ms, kind)) { 1 -> Green; 2 -> Yellow; 3 -> Red; else -> Muted }
fun appModeName(mode: AppMode) = when (mode) { AppMode.ALL -> "All applications use VPN"; AppMode.EXCLUDE_SELECTED -> "Selected applications bypass VPN"; AppMode.INCLUDE_SELECTED -> "Only selected applications use VPN" }

@Composable fun ItomTheme(content: @Composable () -> Unit) {
    // Keep Android's font scale; the removed in-app multiplier is no longer applied.
    MaterialTheme(
        colorScheme = darkColorScheme(primary = Blue, onPrimary = OnAccent, secondary = Green, onSecondary = OnAccent, tertiary = Violet, onTertiary = OnAccent,
            background = Background, surface = Panel, onBackground = Ink, onSurface = Ink,
            surfaceVariant = Color(0xFF182337), onSurfaceVariant = Muted, outline = Outline,
            outlineVariant = Outline.copy(alpha = .6f), error = Red, onError = OnAccent,
            primaryContainer = Color(0xFF10324C), onPrimaryContainer = Ink,
            secondaryContainer = Color(0xFF153D35), onSecondaryContainer = Ink,
            tertiaryContainer = Color(0xFF153D35), onTertiaryContainer = Ink,
            inverseSurface = Color(0xFF1B293E), inverseOnSurface = Ink, inversePrimary = Blue),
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

@Composable fun ItomBackdrop(content: @Composable BoxScope.() -> Unit) {
    Box(Modifier.fillMaxSize().background(Background).drawBehind {
        drawRect(Brush.verticalGradient(listOf(Color(0xFF0B1320), Background)))
        val radius = size.maxDimension.coerceAtLeast(1f) * .7f
        drawCircle(Brush.radialGradient(listOf(Blue.copy(alpha = .045f), Color.Transparent), Offset(size.width, 0f), radius), radius, Offset(size.width, 0f))
    }, content = content)
}

// Shared layout rhythm for every regular screen. Minimum heights, not fixed
// heights: Android font scaling and the platform touch target are preserved.
internal val PageInset = 16.dp
internal val SectionGap = 12.dp
internal val CardInset = 14.dp
internal val ControlGap = 8.dp
internal val OptionMinHeight = 56.dp

@Composable fun PageColumn(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = PageInset, vertical = ControlGap), verticalArrangement = Arrangement.spacedBy(SectionGap), content = content)
}

@Composable fun InfoCard(
    modifier: Modifier = Modifier, accent: Color? = null, contentPadding: Dp = CardInset,
    onClick: (() -> Unit)? = null, content: @Composable ColumnScope.() -> Unit
) {
    val shape = RoundedCornerShape(22.dp)
    Column(modifier.clip(shape)
        .background(Brush.linearGradient(listOf(accent?.copy(alpha = .12f) ?: Color(0xFF131E30), Color(0xFF0D1421))))
        .border(1.dp, Brush.linearGradient(listOf(accent?.copy(alpha = .48f) ?: Color(0xFF3B4D67), Outline.copy(alpha = .55f))), shape)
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
