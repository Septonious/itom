package org.itom.client

import android.provider.Settings
import org.json.JSONObject
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.isActive
import org.itom.domain.*
import kotlin.math.cos
import kotlin.math.sin

@Composable fun HomeScreen(config: PublicConfig, session: SessionSnapshot, angle: () -> Float, onAngle: (Float) -> Unit, toggle: () -> Unit, profiles: () -> Unit) {
    val context = LocalContext.current
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    val preview = LocalInspectionMode.current
    val latestAngle by rememberUpdatedState(angle)
    val latestUpdate by rememberUpdatedState(onAngle)
    val dns = remember(session.transport) { runCatching { JSONObject(session.transport).optJSONObject("DNS") }.getOrNull() }
    val sameProfile = session.profileId == config.selectedProfileId
    val dnsConfigured = if (sameProfile && dns != null) dns.optBoolean("configured") else config.selected?.dnsTransport != null
    val dnsState = if (sameProfile) dns?.optString("state").orEmpty() else ""
    val dnsProbeLabel = if (sameProfile && session.phase == Phase.CONNECTED && dns != null && dns.optString("mode") in setOf("coexistence", "feedback")) {
        val rtt = dns.optLong("probe_rtt_ms", 0L)
        when {
            dnsState == "failed" -> "DNS: failed"
            dnsState == "connecting" -> "DNS: connecting"
            dnsState == "degraded" -> "DNS: degraded"
            dns.optString("mode") == "feedback" && !dns.optBoolean("feedback_admissible") -> "DNS: standby"
            rtt > 0L -> "DNS RTT: $rtt ms"
            else -> "DNS: measuring"
        }
    } else null
    val dnsColor = when {
        session.phase == Phase.OFF -> Muted
        dnsState == "failed" -> Red
        dnsState == "ready" -> Green
        dnsState == "degraded" -> Yellow
        session.phase == Phase.ERROR -> Red
        else -> Blue
    }
    val mailColor = when {
        config.selected?.accounts?.isEmpty() == true || session.phase == Phase.OFF -> Muted
        session.metrics.activeLines >= 8 && !session.metrics.minimumAccountsDegraded -> Green
        session.phase == Phase.CONNECTING -> Blue
        session.metrics.activeLines > 0 -> Yellow
        else -> Red
    }
    val orbiting = dnsConfigured && session.phase in setOf(Phase.CONNECTING, Phase.CONNECTED) && dnsState != "failed"
    LaunchedEffect(orbiting, lifecycle, preview) {
        if (!orbiting || preview) return@LaunchedEffect
        lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) {
            val scale = Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f)
            if (scale <= 0f) return@repeatOnLifecycle
            var previous = 0L
            while (isActive) withFrameNanos { now ->
                if (previous != 0L) latestUpdate(Presentation.orbit(latestAngle(), now - previous, scale))
                previous = now
            }
        }
    }
    val color by animateColorAsState(phaseColor(session.phase), tween(500), label = "connectionColor")
    // Only the hero receives the remaining height. Essential controls and counters stay on screen.
    BoxWithConstraints(Modifier.fillMaxSize().padding(horizontal = 20.dp, vertical = 4.dp)) {
        val availableWidth = maxWidth
        val availableHeight = maxHeight
        val wide = availableWidth >= 540.dp && availableWidth > availableHeight
        val compact = availableHeight < 570.dp || LocalDensity.current.fontScale > 1.2f
        val gap = if (availableHeight < 420.dp) 4.dp else if (compact) 6.dp else 9.dp
        if (wide) {
            Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(22.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(.44f).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(gap)) {
                    ConnectionHero(session, color, mailColor, dnsConfigured, dnsColor, dnsProbeLabel, angle, toggle, Modifier.weight(1f).fillMaxWidth())
                }
                Column(Modifier.weight(.56f), verticalArrangement = Arrangement.spacedBy(gap)) {
                    SpeedCards(session, true)
                    Vitals(config, session, true)
                }
            }
        } else {
            Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(gap)) {
                ConnectionHero(session, color, mailColor, dnsConfigured, dnsColor, dnsProbeLabel, angle, toggle, Modifier.weight(1f).fillMaxWidth())
                Row(Modifier.fillMaxWidth().padding(horizontal = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                    UiLabel("Traffic", Modifier.weight(1f), style = MaterialTheme.typography.labelMedium, color = Muted)
                    UiLabel(if (session.phase == Phase.CONNECTED) "LIVE" else "IDLE", fontSize = 10.sp, color = if (homeAccentEnabled(session.phase)) color else Silver, letterSpacing = 1.sp)
                }
                SpeedCards(session, compact)
                Vitals(config, session, compact)
            }
        }
    }
}

@Composable private fun ConnectionHero(session: SessionSnapshot, color: Color, mailColor: Color, dnsConfigured: Boolean, dnsColor: Color, dnsProbeLabel: String?, angle: () -> Float, toggle: () -> Unit, modifier: Modifier) {
    var showError by remember { mutableStateOf(false) }
    val errorCode = session.error
    val hint = when {
        session.error != null -> "Error details"
        session.phase == Phase.CONNECTING -> startupStatus(session.transport)
        session.phase == Phase.CONNECTED -> "Tap to disconnect"
        session.phase == Phase.ERROR -> "Tap to retry"
        else -> "Tap to connect"
    }
    BoxWithConstraints(modifier) {
        // Capture before entering Row/Column: their DSL scopes hide the outer implicit receiver.
        val availableWidth = maxWidth
        val availableHeight = maxHeight
        val fontScale = LocalDensity.current.fontScale
        val textBudget = (if (dnsProbeLabel != null) 80.dp else 62.dp) * fontScale.coerceAtLeast(1f)
        val horizontal = availableHeight < textBudget + 88.dp
        val compactOrbSize = minOf(availableHeight, availableWidth * .35f).coerceAtLeast(0.dp)
        @Composable fun Label(modifier: Modifier = Modifier) {
            Column(modifier.then(if (session.error != null) Modifier.heightIn(min = 48.dp)
                .clickable(role = Role.Button, onClickLabel = "Error details", onClick = { showError = true }) else Modifier),
                horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(3.dp)) {
                FitText(phaseName(session.phase), Modifier.fillMaxWidth(), color, maxSize = 24, minSize = 14, align = TextAlign.Center)
                UiLabel(hint, color = if (session.error != null) Red else Muted,
                    fontSize = 10.sp, lineHeight = 14.sp, textAlign = TextAlign.Center, maxLines = 1, overflow = TextOverflow.Ellipsis)
                // DNS RTT is now shown with mail RTT in Vitals.
            }
        }
        if (horizontal) {
            Row(Modifier.fillMaxSize(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                PowerOrb(session.phase, color, mailColor, dnsConfigured, dnsColor, angle, toggle, Modifier.size(compactOrbSize))
                Label(Modifier.weight(1f))
            }
        } else {
            val ringSize = minOf(availableWidth, (availableHeight - textBudget).coerceAtLeast(48.dp), 340.dp)
            Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.Center) {
                PowerOrb(session.phase, color, mailColor, dnsConfigured, dnsColor, angle, toggle, Modifier.size(ringSize))
                Label(Modifier.fillMaxWidth())
            }
        }
    }
    if (showError && errorCode != null) AlertDialog(onDismissRequest = { showError = false }, title = { UiLabel("Disconnection reason") },
        text = { Column(verticalArrangement = Arrangement.spacedBy(8.dp)) { DiagnosticCode(errorCode, terminal = true); Text(errorText(errorCode)) } }, confirmButton = { TextButton(onClick = { showError = false }) { UiLabel("OK") } })
}

@Composable private fun PowerOrb(phase: Phase, color: Color, mailColor: Color, dnsConfigured: Boolean, dnsColor: Color, angle: () -> Float, toggle: () -> Unit, modifier: Modifier) {
    val action = when (phase) { Phase.CONNECTING -> "Cancel connection"; Phase.CONNECTED -> "Disconnect"; else -> "Connect" }
    Box(modifier.clip(CircleShape).semantics { contentDescription = action; stateDescription = phaseName(phase) }
        .clickable(role = Role.Button, onClickLabel = action, onClick = toggle), contentAlignment = Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val radius = size.minDimension * .33f
            val glow = size.minDimension * .5f
            // Analytic radial falloff works on minSdk 29 without a full-screen blur layer.
            val intensity = if (phase == Phase.OFF || phase == Phase.CONNECTING) .38f else 1f
            drawCircle(Brush.radialGradient(0f to color.copy(alpha = .015f * intensity),
                .35f to color.copy(alpha = .025f * intensity), .5f to color.copy(alpha = .055f * intensity),
                .62f to color.copy(alpha = .11f * intensity), .7f to color.copy(alpha = .10f * intensity),
                .82f to color.copy(alpha = .045f * intensity), .92f to color.copy(alpha = .01f * intensity),
                1f to Color.Transparent, center = center, radius = glow), glow)
            drawCircle(Brush.radialGradient(listOf(color.copy(alpha = .20f * intensity), Color(0xFF101517)), center, radius), radius * .96f)
            drawCircle(color.copy(alpha = .13f), radius * .89f, style = Stroke(1.dp.toPx()))
            drawCircle(Brush.sweepGradient(listOf(color.copy(alpha = .84f), Color.White.copy(alpha = .86f), color, color.copy(alpha = .74f)), center), radius, style = Stroke(3.5.dp.toPx()))
            drawArc(Color.White.copy(alpha = .56f), 214f, 54f, false,
                center - Offset(radius, radius), androidx.compose.ui.geometry.Size(radius * 2, radius * 2), style = Stroke(1.dp.toPx()))
            // Read the angle during drawing: animation invalidates the canvas, not the whole UI tree.
            if (dnsConfigured) {
            val radians = angle() * Math.PI / 180
            val ball = center + Offset((cos(radians) * radius).toFloat(), (sin(radians) * radius).toFloat())
            val ballRadius = (radius * .10f).coerceIn(5.dp.toPx(), 11.dp.toPx())
            drawCircle(Brush.radialGradient(listOf(dnsColor.copy(alpha = .36f), dnsColor.copy(alpha = .08f), Color.Transparent), ball, ballRadius * 5.5f), ballRadius * 5.5f, ball)
            drawCircle(Background, ballRadius + 2.5.dp.toPx(), ball)
            drawCircle(dnsColor, ballRadius, ball)
            val paint = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG).apply {
                this.color = android.graphics.Color.rgb(245,245,245)
                textSize = ballRadius * 1.30f
                textAlign = android.graphics.Paint.Align.CENTER
                typeface = android.graphics.Typeface.DEFAULT_BOLD
            }
            drawContext.canvas.nativeCanvas.drawText("D", ball.x, ball.y - (paint.ascent() + paint.descent()) / 2f, paint)
            }
        }
        AppIcon(Glyph.MAIL, Modifier.fillMaxSize(.27f), mailColor)
    }
}

@Composable private fun SpeedCards(session: SessionSnapshot, compact: Boolean) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        SpeedCard("Download", session.metrics.downBps, Glyph.DOWN, Blue, session, true, compact, Modifier.weight(1f))
        SpeedCard("Upload", session.metrics.upBps, Glyph.UP, Green, session, false, compact, Modifier.weight(1f))
    }
}

@Composable private fun SpeedCard(label: String, bps: Long, glyph: Glyph, color: Color, session: SessionSnapshot, down: Boolean, compact: Boolean, modifier: Modifier) {
    val rate = Presentation.rate(bps)
    val illumination by animateFloatAsState(if (homeAccentEnabled(session.phase)) 1f else 0f, tween(650), label = "trafficIllumination")
    val displayColor = lerp(Silver, color, illumination)
    InfoCard(modifier, accent = color, accentStrength = illumination, contentPadding = if (compact) 10.dp else 13.dp) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            AppIcon(glyph, Modifier.size(17.dp), displayColor)
            UiLabel(label, color = Muted, style = MaterialTheme.typography.labelSmall, maxLines = 1)
        }
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            FitText(rate.substringBefore(' '), Modifier.weight(1f), color = displayColor, maxSize = if (compact) 26 else 32)
            UiLabel(rate.substringAfter(' '), color = Muted, fontSize = 10.sp, modifier = Modifier.padding(bottom = 2.dp))
        }
        Sparkline(if (session.phase == Phase.CONNECTED) session.history.takeLast(24) else emptyList(), down, displayColor, Modifier.fillMaxWidth().height(if (compact) 12.dp else 21.dp))
    }
}

@Composable private fun Vitals(config: PublicConfig, session: SessionSnapshot, compact: Boolean) {
    val profile = config.profiles.find { it.profileId == session.profileId } ?: config.selected
    val diagnostics = remember(session.transport) { TransportDiagnostics.parse(session.transport) }
    val configured = diagnostics.root.field("ConfiguredAccounts")?.toIntOrNull()?.takeIf { it > 0 }
        ?: profile?.accounts?.count { it.enabled } ?: 0
    val sockets = diagnostics.socketCounts(session.phase, session.metrics.activeLines, configured)
    val color by animateColorAsState(if (!homeAccentEnabled(session.phase)) Silver else if (session.metrics.minimumAccountsDegraded) Red else when (sockets.band) { 1 -> Green; 2 -> Yellow; 3 -> Red; else -> Ink }, tween(500), label = "socketTint")
    val rttTint by animateColorAsState(if (homeAccentEnabled(session.phase)) rttColor(session.metrics.rttMs, session.metrics.networkKind) else Silver, tween(500), label = "rttTint")
    val text = buildAnnotatedString {
        withStyle(SpanStyle(color = color)) { append(sockets.active.toString()) }
        append(" / ${sockets.target?.toString() ?: "—"} / ${sockets.maximum?.toString() ?: "—"}")
    }
    InfoCard(Modifier.fillMaxWidth(), contentPadding = if (compact) 9.dp else 11.dp) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f).padding(horizontal = 3.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(2.dp)) {
                UiLabel("RTT", color = Muted, fontSize = 10.sp)
                if (profile?.dnsTransport != null) {
                    if (session.metrics.imapConfigured) FitText("IMAP ${Presentation.rtt(session.metrics.rttMs)}", Modifier.fillMaxWidth(), rttTint, maxSize = 15, minSize = 9, align = TextAlign.Center)
                    FitText("DNS ${Presentation.rtt(session.metrics.dnsRttMs)}", Modifier.fillMaxWidth(), if (session.phase == Phase.CONNECTED) rttColor(session.metrics.dnsRttMs, session.metrics.networkKind) else Silver, maxSize = 15, minSize = 9, align = TextAlign.Center)
                } else FitText(Presentation.rtt(session.metrics.rttMs), Modifier.fillMaxWidth(), rttTint, maxSize = 21, minSize = 13, align = TextAlign.Center)
            }
            VerticalDivider(Modifier.height(28.dp), color = Outline)
            Vital("TCP streams", session.metrics.tcp.toString(), Ink, Modifier.weight(1f))
            VerticalDivider(Modifier.height(28.dp), color = Outline)
            Column(Modifier.weight(1.65f).padding(horizontal = 3.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                UiLabel("IMAP sockets", color = Muted, fontSize = 10.sp, lineHeight = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                BasicText(text, Modifier.fillMaxWidth().semantics { contentDescription = "${sockets.active} active, ${sockets.target ?: "unknown"} targeted, ${sockets.maximum ?: "unknown"} maximum IMAP sockets" },
                    style = MaterialTheme.typography.bodyLarge.copy(color = Ink, fontWeight = FontWeight.Medium, fontFeatureSettings = "tnum", textAlign = TextAlign.Center, lineHeight = TextUnit.Unspecified),
                    maxLines = 1, overflow = TextOverflow.Ellipsis, autoSize = TextAutoSize.StepBased(minFontSize = 10.sp, maxFontSize = 21.sp, stepSize = 1.sp))
            }
        }
        if (session.metrics.minimumAccountsDegraded) SmallNote("Recovering account capacity (minimum two required)", color = Red)
    }
}

@Composable private fun Vital(label: String, value: String, color: Color, modifier: Modifier) {
    Column(modifier.padding(horizontal = 3.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        UiLabel(label, color = Muted, fontSize = 10.sp, lineHeight = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        FitText(value, Modifier.fillMaxWidth(), color, maxSize = 21, minSize = 13, align = TextAlign.Center)
    }
}

@Composable private fun Sparkline(samples: List<Sample>, download: Boolean, color: Color, modifier: Modifier) {
    Canvas(modifier) {
        if (samples.size < 2) {
            drawLine(color.copy(alpha = .25f), Offset(0f, size.height * .8f), Offset(size.width, size.height * .8f), 1.dp.toPx())
            return@Canvas
        }
        val max = samples.maxOf { if (download) it.downBps else it.upBps }.coerceAtLeast(1).toFloat()
        val path = Path()
        samples.forEachIndexed { i, s ->
            val x = size.width * i / (samples.size - 1)
            val y = size.height * (.9f - (if (download) s.downBps else s.upBps) / max * .75f)
            if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
        }
        val fill = Path().apply { addPath(path); lineTo(size.width, size.height); lineTo(0f, size.height); close() }
        drawPath(fill, Brush.verticalGradient(listOf(color.copy(alpha = .18f), Color.Transparent)))
        drawPath(path, color.copy(alpha = .09f), style = Stroke(6.dp.toPx(), cap = StrokeCap.Round))
        drawPath(path, color, style = Stroke(1.5.dp.toPx(), cap = StrokeCap.Round))
    }
}

@Composable fun TransportChart(session: SessionSnapshot) {
        InfoCard(Modifier.fillMaxWidth()) {
            UiLabel("Throughput", style = MaterialTheme.typography.titleMedium)
            if (session.history.isEmpty()) SmallNote("Data appears after connecting.")
            Canvas(Modifier.fillMaxWidth().height(120.dp)) {
                for (i in 0..3) drawLine(Muted.copy(alpha = .14f), Offset(0f, size.height * i / 3), Offset(size.width, size.height * i / 3), 1.dp.toPx())
                val max = session.history.maxOfOrNull { maxOf(it.downBps, it.upBps) }?.coerceAtLeast(1)?.toFloat() ?: 1f
                fun line(download: Boolean, color: Color) {
                    if (session.history.size < 2) return
                    val path = Path()
                    session.history.forEachIndexed { i, s ->
                        val x = size.width * i / (session.history.size - 1)
                        val y = size.height * (1 - (if (download) s.downBps else s.upBps) / max) * .9f + size.height * .05f
                        if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
                    }
                    drawPath(path, color.copy(alpha = .08f), style = Stroke(8.dp.toPx()))
                    drawPath(path, color, style = Stroke(2.dp.toPx()))
                }
                line(true, Blue); line(false, Green)
            }
            UiLabel("↓ ${Presentation.rate(session.metrics.downBps)}", color = Blue)
            UiLabel("↑ ${Presentation.rate(session.metrics.upBps)}", color = Green)
            SmallNote("RTT ${Presentation.rtt(session.metrics.rttMs)}, TCP ${session.metrics.tcp}, sockets ${Presentation.lanes(session.metrics.activeLines, session.metrics.totalLines, null)}")
        }
}
