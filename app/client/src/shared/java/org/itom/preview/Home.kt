package org.itom.preview

import androidx.compose.animation.*
import androidx.compose.animation.core.*
import androidx.compose.foundation.border
import androidx.compose.foundation.selection.selectable
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.util.Locale

internal val Mint = Color(0xFF35D995)
internal val SoftMint = Color(0xFF76D8BA)
internal val Dark = darkColorScheme(primary = Mint, onPrimary = Color(0xFF06251C), secondary = SoftMint,
    background = Color(0xFF090D10), onBackground = Color(0xFFE6EDF3), surface = Color(0xFF151B1E), surfaceContainer = Color(0xFF171E21),
    surfaceVariant = Color(0xFF20292B), onSurface = Color(0xFFE6EDF3), onSurfaceVariant = Color(0xFFB2BDCA), error = Color(0xFFFF9DA7), primaryContainer = Color(0xFF183D32), onPrimaryContainer = Color(0xFFD8F6E9), secondaryContainer = Color(0xFF253B33), onSecondaryContainer = Color(0xFFD8F6E9), tertiaryContainer = Color(0xFF273631), onTertiaryContainer = Color(0xFFE6EDF3), inverseSurface = Color(0xFFE6EDF3), inverseOnSurface = Color(0xFF15201C))


internal val LocalRussian = compositionLocalOf { false }
private val ru = mapOf(
    "Use VPN on Wi-Fi networks" to "VPN в сетях Wi-Fi", "Use VPN on mobile networks" to "VPN в мобильных сетях",
    "Connect automatically" to "Автоматическое подключение", "Permit UDP traffic" to "Разрешить трафик UDP",
    "Share VPN with hotspot devices" to "VPN для устройств точки доступа", "Block traffic if VPN fails" to "Блокировать трафик при сбое VPN",
    "Check internet availability" to "Проверять доступность интернета", "Resume when restrictions return" to "Возобновить при ограничениях",
    "Preferences only · engine unavailable" to "Только настройки · движок недоступен",
    "Home" to "Главная", "Profiles" to "Профили", "Rules" to "Правила", "Settings" to "Настройки",
    "Diagnostics" to "Диагностика", "Network" to "Сеть", "Hotspot traffic through VPN" to "Трафик точки доступа через VPN", "VPN kill switch" to "Блокировка без VPN", "Saved preferences · enforcement unavailable" to "Настройки сохранены · защита недоступна", "Network monitoring" to "Мониторинг сети", "Pause on normal networks" to "Пауза в обычной сети", "Notification layout" to "Вид уведомления", "No internet" to "Нет интернета", "Whitelists" to "Белые списки", "Normal" to "Обычная сеть", "Uncertain" to "Не определено",
    "Active profile" to "Активный профиль", "Disconnected" to "Отключено", "Connecting" to "Подключение",
    "Connect" to "Подключить", "Disconnect" to "Отключить", "Cancel" to "Отмена", "Download" to "Загрузка", "Upload" to "Отдача", "Latency" to "Задержка", "Network activity" to "Активность сети",
    "No profile selected" to "Профиль не выбран", "New profile" to "Новый профиль", "Import from clipboard" to "Импорт из буфера", "Name" to "Название", "Server label" to "Название сервера",
    "Save" to "Сохранить", "Edit" to "Изменить", "Delete" to "Удалить", "Duplicate" to "Дублировать", "Select" to "Выбрать", "Selected" to "Выбран",
    "Destination rules" to "Правила назначения", "New rule" to "Новое правило", "App policies" to "Правила приложений", "Search apps" to "Поиск приложений",
    "Connection" to "Подключение", "Auto-connect preference" to "Автоподключение",
    "Allow UDP preference" to "Разрешить UDP", "Trace logging preference" to "Трассировка", "Copy summary" to "Копировать сводку", "Share summary" to "Поделиться сводкой",
    "No destination rules" to "Нет правил назначения", "No profiles" to "Нет профилей", "Back" to "Назад",
    "Destination" to "Назначение", "Domain" to "Домен", "Port" to "Порт", "CIDR" to "CIDR", "Type" to "Тип", "Policy" to "Политика", "Remove override" to "Сбросить правило",
    "Invalid link" to "Неверная ссылка", "Clipboard is empty" to "Буфер обмена пуст", "Clipboard unavailable" to "Буфер обмена недоступен", "Import unavailable" to "Импорт недоступен", "Copied" to "Скопировано", "Copy failed" to "Не удалось скопировать", "Service" to "Сервис", "Unavailable" to "Недоступен", "Local port" to "Локальный порт", "Traffic" to "Трафик", "TCP streams" to "TCP потоки", "IMAP sockets" to "IMAP сокеты", "Connected" to "Подключено", "Connection failed" to "Ошибка подключения", "Connection unavailable" to "Подключение недоступно", "Transport is not installed." to "Транспорт не установлен.", "Transport unavailable" to "Транспорт недоступен", "Select a profile" to "Выберите профиль", "Tap to cancel" to "Нажмите для отмены", "Tap to retry" to "Нажмите для повтора", "Import a server profile to get started." to "Импортируйте профиль сервера.", "Auto-connect" to "Автоподключение", "Allow UDP" to "Разрешить UDP", "Export diagnostics" to "Экспорт диагностики", "Auto" to "Авто", "Block" to "Блок", "Close" to "Закрыть", "Edit rule" to "Изменить правило", "Rule type" to "Тип правила", "Profile" to "Профиль", "Server" to "Сервер", "Other profiles" to "Другие профили", "Delete profile" to "Удалить профиль", "Wi-Fi and mobile" to "Wi-Fi и мобильная сеть", "Resolvers and fallback" to "Резолверы и резерв", "Local proxy preferences" to "Параметры локального прокси", "Display preferences" to "Параметры уведомлений", "Metrics and trace export" to "Метрики и экспорт логов",
    "Direct" to "Напрямую", "Blocking" to "Блокировка", "Russian sites" to "Российские сайты", "Russian IP addresses" to "Российские IP-адреса", "Russian applications" to "Российские приложения", "Automatic app detection" to "Автоопределение приложений", "Ads and trackers" to "Реклама и трекеры", "Malicious sites" to "Вредоносные сайты", "HaGeZi threat list" to "HaGeZi · список угроз", "Applications" to "Приложения", "Automatic" to "Автоматически", "Configured" to "Настроенные", "All" to "Все", "Custom rules" to "Свои правила", "Server profiles" to "Профили серверов", "Profile details" to "Сведения о профиле", "Account health" to "Состояние аккаунтов", "Capacity estimate" to "Оценка пропускной способности", "Unknown" to "Неизвестно"
)
@Composable internal fun tr(s: String): String = if (LocalRussian.current) ru[s] ?: s else s

internal enum class Page(val label: String) { Home("Home"), Profiles("Profiles"), Rules("Rules"), Settings("Settings"), Networks("Network"), Dns("DNS"), Socks("SOCKS5"), Notifications("Notifications"), Diagnostics("Diagnostics"), Applications("Applications"), CustomBlock("Block"), CustomVPN("VPN"), CustomDirect("Direct") }
internal val LocalUiMotion = compositionLocalOf { false }

@Composable internal fun GlassNavigation(tabs: List<Page>, selected:Page, motion:Boolean, navigate:(Page)->Unit) {
    val scheme=MaterialTheme.colorScheme
    val shape=RoundedCornerShape(28.dp)
    BoxWithConstraints(Modifier.navigationBarsPadding().padding(horizontal=16.dp,vertical=8.dp).fillMaxWidth()
        .height(68.dp).clip(shape).background(Brush.verticalGradient(listOf(scheme.surfaceVariant.copy(alpha=.94f),scheme.surface.copy(alpha=.92f))))
        .border(1.dp,scheme.onSurface.copy(alpha=.22f),shape).padding(5.dp)) {
        val width=maxWidth/4
        val position by animateDpAsState(width*tabs.indexOf(selected),animationSpec=if(motion) tween(270,easing=FastOutSlowInEasing) else snap(),label="nav")
        Box(Modifier.offset(x=position).width(width).fillMaxHeight().clip(RoundedCornerShape(23.dp))
            .background(scheme.primary.copy(alpha=.10f)).border(1.dp,scheme.primary.copy(alpha=.60f),RoundedCornerShape(23.dp)))
        Row(Modifier.fillMaxSize()) {
            tabs.forEach { p ->
                val color by androidx.compose.animation.animateColorAsState(if(p==selected) scheme.primary else scheme.onSurfaceVariant,animationSpec=if(motion)tween(220) else snap(),label="nav tint")
                Column(Modifier.weight(1f).fillMaxHeight().selectable(selected=p==selected,onClick={navigate(p)},role=Role.Tab),horizontalAlignment=Alignment.CenterHorizontally,verticalArrangement=Arrangement.Center) {
                    Glyph(when(p){Page.Home->Mark.Home;Page.Profiles->Mark.Server;Page.Rules->Mark.Routes;else->Mark.Settings},color,Modifier.size(24.dp))
                    Text(tr(p.label),fontSize=11.sp,color=color,maxLines=1)
                }
            }
        }
    }
}

@Composable internal fun StateLabel(state: LinkState) = tr(when(state) {LinkState.Idle->"Disconnected";LinkState.Starting->"Connecting";LinkState.Connected->"Connected";LinkState.Stopping->"Disconnecting";LinkState.Failed->"Connection failed"})
@Composable internal fun Home(data: LocalData,connection:ConnectionPresentation,orbitPhase:MutableFloatState,atmospherePhase:MutableFloatState,foreground:Boolean,toggle:()->Unit,simulation:Boolean,field:FieldView?,liveSubtitle:String?=null) {
    val state=connection.state
    val dnsState=connection.dnsState
    val profile=data.profiles.firstOrNull{it.id==data.selected}
    val connected=state==LinkState.Connected
    val scheme=MaterialTheme.colorScheme
    val accent=when(state){LinkState.Connected->scheme.primary;LinkState.Failed->scheme.error;else->scheme.onSurface}
    val rtt=connection.rttMs
    val sockets=connection.sockets
    val action=field?.title ?: tr(if(profile==null) "Select a profile" else if(connected) "Disconnect" else if(state==LinkState.Starting) "Cancel" else "Connect")
    val motion=foreground
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val compact=maxHeight<540.dp
        val narrow=maxWidth<310.dp
        val tiny=maxHeight<410.dp
        val gap=if(tiny)4.dp else if(compact)8.dp else 12.dp
        Column(Modifier.fillMaxSize().padding(bottom=4.dp),verticalArrangement=Arrangement.spacedBy(gap)) {
            // Reserve the bottom cards first. The orbit receives the remaining viewport, never a fixed height.
            BoxWithConstraints(Modifier.weight(1f).fillMaxWidth(),contentAlignment=Alignment.Center) {
                val diameter=minOf(maxWidth,maxHeight)
                val interaction=remember { MutableInteractionSource() }
                val pressed by interaction.collectIsPressedAsState()
                val pressScale by animateFloatAsState(if(pressed&&motion) .965f else 1f,animationSpec=if(motion)tween(150,easing=FastOutSlowInEasing) else snap(),label="planet press")
                OrbitScene(state,dnsState,profile?.dnsConfigured==true,motion,orbitPhase,atmospherePhase,Modifier.size(diameter).scale(pressScale).clip(CircleShape)
                    .semantics{contentDescription=action}.clickable(interactionSource=interaction,indication=null,enabled=state!=LinkState.Stopping,role=Role.Button,onClick=toggle))
            }
            val statusInset = when {
                tiny -> 2.dp
                compact -> 8.dp
                else -> (maxHeight * .032f).coerceIn(16.dp, 32.dp)
            }
            val subtitle = liveSubtitle ?: field?.subtitle ?: tr(when (state) {
                LinkState.Connected -> if (simulation) "Simulation" else "Connected"
                LinkState.Starting -> "Tap to cancel"
                LinkState.Stopping -> "Disconnecting"
                LinkState.Failed -> "Tap to retry"
                else -> if (profile != null && simulation) "Simulation · tap to connect"
                    else if (profile != null) "Transport unavailable" else "Select a profile"
            })
            Column(Modifier.fillMaxWidth().padding(bottom = statusInset),
                horizontalAlignment = Alignment.CenterHorizontally) {
                AnimatedContent(targetState = state, modifier = Modifier.fillMaxWidth(),
                    contentAlignment = Alignment.Center,
                    transitionSpec = { if (motion) fadeIn(tween(220)) togetherWith fadeOut(tween(160))
                        else EnterTransition.None togetherWith ExitTransition.None }, label = "status") { s ->
                    Text(field?.title ?: StateLabel(s), modifier = Modifier.fillMaxWidth(),
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center, color = accent,
                        fontWeight = FontWeight.Normal, fontSize = if (compact) 22.sp else 26.sp,
                        lineHeight = if (compact) 28.sp else 32.sp, maxLines = 1)
                }
                if (subtitle.isNotBlank()) {
                    Text(subtitle, modifier = Modifier.fillMaxWidth(), color = scheme.onSurfaceVariant,
                        textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                        style = MaterialTheme.typography.bodySmall, maxLines = 1)
                }
            }
            Row(horizontalArrangement=Arrangement.spacedBy(10.dp)) {
                Metric(tr("Download"),connection.downloadMbps,motion,compact,Mark.Down,Modifier.weight(1f))
                Metric(tr("Upload"),connection.uploadMbps,motion,compact,Mark.Up,Modifier.weight(1f))
            }
            Card(modifier=Modifier.fillMaxWidth(),shape=RoundedCornerShape(24.dp),border=BorderStroke(1.dp,scheme.onSurface.copy(alpha=.21f)),
                colors=CardDefaults.cardColors(containerColor=scheme.surface.copy(alpha=.96f),contentColor=scheme.onSurface)) {
                val dnsConfigured=profile?.dnsConfigured==true
                val valueSize=if(compact || narrow) 14.sp else 16.sp
                val rttSize=if(narrow)13.sp else valueSize
                val valueHeight=if(compact || narrow)16.sp else 18.sp
                val headerStyle=MaterialTheme.typography.labelMedium.copy(
                    fontSize=if(narrow)11.sp else 13.sp,lineHeight=16.sp)
                Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min)
                    .padding(horizontal=8.dp,vertical=if(compact)10.dp else 12.dp),
                    verticalAlignment=Alignment.CenterVertically) {
                    Column(Modifier.weight(1.3f),horizontalAlignment=Alignment.CenterHorizontally,
                        verticalArrangement=Arrangement.spacedBy(3.dp)) {
                        Text(if(dnsConfigured)"RTT" else "IMAP RTT",style=headerStyle,color=scheme.onSurfaceVariant,maxLines=1)
                        Column(horizontalAlignment=Alignment.CenterHorizontally) {
                            TransportRtt(if(dnsConfigured)"IMAP" else null,rtt,connection.network,rttSize,valueHeight)
                            if(dnsConfigured) TransportRtt("DNS",connection.dnsRttMs,connection.network,rttSize,valueHeight)
                        }
                    }
                    Box(Modifier.width(1.dp).fillMaxHeight().padding(vertical=4.dp).background(scheme.onSurface.copy(alpha=.22f)))
                    Column(Modifier.weight(1.05f),horizontalAlignment=Alignment.CenterHorizontally,
                        verticalArrangement=Arrangement.spacedBy(3.dp)) {
                        Text(tr("TCP streams"),style=headerStyle,color=scheme.onSurfaceVariant,maxLines=1)
                        Text(connection.streams.toString(),fontFamily=FontFamily.Monospace,fontSize=if(narrow)16.sp else 19.sp,lineHeight=22.sp,maxLines=1)
                    }
                    Box(Modifier.width(1.dp).fillMaxHeight().padding(vertical=4.dp).background(scheme.onSurface.copy(alpha=.22f)))
                    Column(Modifier.weight(1.45f),horizontalAlignment=Alignment.CenterHorizontally,
                        verticalArrangement=Arrangement.spacedBy(3.dp)) {
                        Text(tr("IMAP sockets"),style=headerStyle,color=scheme.onSurfaceVariant,maxLines=1)
                        Text(sockets.label, color = healthColor(sockets.health), fontFamily = FontFamily.Monospace,
                            modifier = Modifier.semantics {
                                contentDescription = "${sockets.connected} active, ${sockets.allocated ?: "unknown"} targeted, ${sockets.available ?: "unknown"} maximum IMAP sockets"
                            }, fontSize = if (narrow || sockets.label.length >= 12) 13.sp else valueSize,
                            lineHeight = 20.sp, maxLines = 1)
                    }
                }
            }
        }
    }
}
/** Keep both transport RTT lines typographically identical and color only the measured value. */
@Composable private fun TransportRtt(label:String?,rtt:Int?,network:PreviewNetwork,size:androidx.compose.ui.unit.TextUnit,lineHeight:androidx.compose.ui.unit.TextUnit) {
    val scheme=MaterialTheme.colorScheme
    val valueColor=healthColor(rttHealth(rtt,network))
    val display=androidx.compose.ui.text.buildAnnotatedString {
        if(label!=null) {
            pushStyle(androidx.compose.ui.text.SpanStyle(color=scheme.onSurfaceVariant))
            append(label)
            append(" ")
            pop()
        }
        append(rtt?.let{"$it ms"} ?: "—")
    }
    Text(display,color=valueColor,fontSize=size,lineHeight=lineHeight,maxLines=1,
        softWrap=false,textAlign=androidx.compose.ui.text.style.TextAlign.Center)
}

@Composable private fun Metric(name:String,value:Double?,motion:Boolean,compact:Boolean,mark:Mark,modifier:Modifier=Modifier) {
    val scheme=MaterialTheme.colorScheme
    val v by animateFloatAsState((value ?: 0.0).toFloat(),animationSpec=if(motion)tween(450) else snap(),label="rate")
    Card(modifier,shape=RoundedCornerShape(24.dp),border=BorderStroke(1.dp,scheme.onSurface.copy(alpha=.21f)),colors=CardDefaults.cardColors(containerColor=scheme.surface.copy(alpha=.96f),contentColor=scheme.onSurface)) {
        Column(Modifier.padding(if(compact)10.dp else 14.dp),verticalArrangement=Arrangement.spacedBy(if(compact)4.dp else 8.dp)){
            Row(verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(6.dp)) {
                Glyph(mark,scheme.onSurfaceVariant,Modifier.size(17.dp)); Text(name,style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant,maxLines=1)
            }
            Row(verticalAlignment=Alignment.Bottom){Text(if(value==null)"—" else "%.1f".format(Locale.ROOT,v),fontFamily=FontFamily.Monospace,fontSize=if(compact)22.sp else 27.sp,maxLines=1,modifier=Modifier.weight(1f));Text("Mbps",style=MaterialTheme.typography.labelSmall,color=scheme.onSurfaceVariant)}
            val neutral=scheme.onSurfaceVariant.copy(alpha=.25f)
            Canvas(Modifier.fillMaxWidth().height(if(compact)14.dp else 22.dp)) {
                drawLine(neutral,Offset(0f,size.height*.8f),Offset(size.width,size.height*.8f),1.dp.toPx())
            }
        }
    }
}

@Composable internal fun healthColor(health:HealthLevel):Color {
    val scheme=MaterialTheme.colorScheme
    return when(health) {
        HealthLevel.Unknown->scheme.onSurfaceVariant
        HealthLevel.Good->Color(0xFF49DB91)
        HealthLevel.Warning->Color(0xFFFFCF64)
        HealthLevel.Critical->Color(0xFFFF747D)
    }
}
