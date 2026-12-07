package org.itom.client

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.itom.domain.*

@Composable fun HomeScreen(config: PublicConfig, session: SessionSnapshot, toggle: () -> Unit, profiles: () -> Unit) {
    val color by animateColorAsState(phaseColor(session.phase), label = "connectionColor")
    var showError by remember { mutableStateOf(false) }
    val profile = config.profiles.find { it.profileId == session.profileId } ?: config.selected
    val active = session.phase == Phase.CONNECTED || session.phase == Phase.CONNECTING
    PageColumn {
        TonalPanel(Modifier.fillMaxWidth(), accent = color, contentPadding = 20.dp) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        StateMark(color)
                        UiLabel("CONNECTION", color = Muted, fontSize = 11.sp, fontWeight = FontWeight.SemiBold)
                    }
                    FitText(phaseName(session.phase), Modifier.fillMaxWidth(), color, maxSize = 29, minSize = 18)
                    if (session.phase == Phase.CONNECTING) SmallNote(startupStatus(session.transport))
                    else if (session.error != null) TextButton(onClick = { showError = true }, contentPadding = PaddingValues(0.dp)) { UiLabel("View error", color = Red) }
                    else if (active) SmallNote(profile?.name ?: "VPN")
                    else SmallNote(if (profile == null) "Import a server profile to get started." else "Your server is ready to connect.")
                }
                SignalMark(color, session.phase, Modifier.size(88.dp))
            }
            Spacer(Modifier.height(12.dp))
            if (active) OutlinedButton(onClick = toggle, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp), shape = RoundedCornerShape(17.dp),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = Ink), border = androidx.compose.foundation.BorderStroke(1.dp, Outline)) {
                UiLabel(if (session.phase == Phase.CONNECTING) "Cancel" else "Disconnect")
            } else PrimaryButton(if (session.phase == Phase.ERROR) "Reconnect" else "Connect", toggle, Modifier.fillMaxWidth())
        }
        ListSection("Server") {
            NavigationRow(Glyph.SERVERS, profile?.name ?: "Select a profile", "", profiles)
        }
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            UiLabel("Traffic", color = Muted, style = MaterialTheme.typography.titleMedium)
            SpeedCards(session, true)
        }
        Vitals(config, session, true)
    }
    val errorCode = session.error
    if (showError && errorCode != null) AlertDialog(onDismissRequest = { showError = false }, title = { UiLabel("Connection error") },
        text = { Column(verticalArrangement = Arrangement.spacedBy(8.dp)) { DiagnosticCode(errorCode, terminal = true); Text(errorText(errorCode)) } },
        confirmButton = { TextButton(onClick = { showError = false }) { UiLabel("Close") } })
}

/** An abstract mail link, the only illustrative element on the dashboard.
 * Static except for a native progress indicator while connecting. */
@Composable private fun SignalMark(color: Color, phase: Phase, modifier: Modifier) {
    val glow by animateFloatAsState(if (phase == Phase.CONNECTED) .72f else .30f, label = "connectionGlow")
    Box(modifier, contentAlignment = Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val r = size.minDimension * .46f
            drawCircle(Brush.radialGradient(listOf(color.copy(alpha = glow), color.copy(alpha = .11f), Color.Transparent), radius = r), radius = r)
            drawCircle(Brush.linearGradient(listOf(Color.White.copy(alpha = .7f), color.copy(alpha = .1f), color.copy(alpha = .6f))), radius = r * .86f, style = Stroke(1.5.dp.toPx()))
            drawCircle(color.copy(alpha = .30f), radius = r * .67f, style = Stroke(1.dp.toPx()))
        }
        Box(Modifier.size(48.dp).glassSurface(color, 24.dp), contentAlignment = Alignment.Center) {
            AppIcon(Glyph.MAIL, Modifier.size(26.dp), color)
        }
        if (phase == Phase.CONNECTING) CircularProgressIndicator(Modifier.fillMaxSize(), color = color, strokeWidth = 2.dp)
    }
}

@Composable private fun SpeedCards(session: SessionSnapshot, compact: Boolean) {
    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        SpeedCard("Download", session.metrics.downBps, Glyph.DOWN, Blue, session, true, compact, Modifier.weight(1f))
        SpeedCard("Upload", session.metrics.upBps, Glyph.UP, Green, session, false, compact, Modifier.weight(1f))
    }
}

@Composable private fun SpeedCard(label: String, bps: Long, glyph: Glyph, color: Color, session: SessionSnapshot, down: Boolean, compact: Boolean, modifier: Modifier) {
    val rate = Presentation.rate(bps)
    TonalPanel(modifier, accent = color, contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
            AppIcon(glyph, Modifier.size(17.dp), color)
            UiLabel(label, color = Muted, style = MaterialTheme.typography.labelSmall, maxLines = 1)
        }
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            FitText(rate.substringBefore(' '), Modifier.weight(1f), color = color, maxSize = 32)
            UiLabel(rate.substringAfter(' '), color = Muted, fontSize = 11.sp, modifier = Modifier.padding(bottom = 3.dp))
        }
        Sparkline(session.history.takeLast(24), down, color, Modifier.fillMaxWidth().height(38.dp))
    }
}

@Composable private fun Vitals(config: PublicConfig, session: SessionSnapshot, compact: Boolean) {
    val profile = config.profiles.find { it.profileId == session.profileId } ?: config.selected
    val diagnostics = remember(session.transport) { TransportDiagnostics.parse(session.transport) }
    val configured = diagnostics.root.field("ConfiguredAccounts")?.toIntOrNull()?.takeIf { it > 0 }
        ?: profile?.accounts?.count { it.enabled } ?: 0
    val sockets = diagnostics.socketCounts(session.phase, session.metrics.activeLines, configured)
    val color = if (session.metrics.minimumAccountsDegraded) Red else when (sockets.band) { 1 -> Green; 2 -> Yellow; 3 -> Red; else -> Ink }
    val text = buildAnnotatedString {
        withStyle(SpanStyle(color = color)) { append(sockets.active.toString()) }
        append(" / ${sockets.target?.toString() ?: "—"} / ${sockets.maximum?.toString() ?: "—"}")
    }
    TonalPanel(Modifier.fillMaxWidth(), contentPadding = if (compact) 10.dp else 14.dp) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Vital("RTT", Presentation.rtt(session.metrics.rttMs), rttColor(session.metrics.rttMs, session.metrics.networkKind), Modifier.weight(1f))
            VerticalDivider(Modifier.height(28.dp), color = Separator)
            Vital("TCP streams", session.metrics.tcp.toString(), Ink, Modifier.weight(1f))
            VerticalDivider(Modifier.height(28.dp), color = Separator)
            Column(Modifier.weight(1.65f).padding(horizontal = 3.dp), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(4.dp)) {
                UiLabel("IMAP sockets", color = Muted, fontSize = 10.sp, lineHeight = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                BasicText(text, Modifier.fillMaxWidth().semantics { contentDescription = "${sockets.active} active, ${sockets.target ?: "unknown"} targeted, ${sockets.maximum ?: "unknown"} maximum IMAP sockets" },
                    style = MaterialTheme.typography.bodyLarge.copy(color = Ink, fontWeight = FontWeight.Medium, fontFeatureSettings = "tnum", textAlign = TextAlign.Center, lineHeight = TextUnit.Unspecified),
                    maxLines = 1, overflow = TextOverflow.Ellipsis, autoSize = TextAutoSize.StepBased(minFontSize = 10.sp, maxFontSize = 21.sp, stepSize = 1.sp))
            }
        }
        if (session.metrics.minimumAccountsDegraded) SmallNote("Recovering account capacity", color = Red)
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
        TonalPanel(Modifier.fillMaxWidth()) {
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
