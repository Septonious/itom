package org.itom.preview

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.SystemBarStyle
import android.animation.ValueAnimator
import android.os.PowerManager
import android.content.BroadcastReceiver
import android.content.IntentFilter
import androidx.core.content.ContextCompat
import androidx.compose.ui.window.Dialog
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.animation.*
import androidx.compose.animation.core.*
import androidx.compose.foundation.border
import androidx.compose.foundation.selection.selectable
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.lerp
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.core.graphics.drawable.toBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.stateDescription
import kotlinx.coroutines.withContext
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.util.UUID
import java.util.Locale

class MainActivity : ComponentActivity() {
    private var started by mutableStateOf(false)
    private var resumed by mutableStateOf(false)
    private var focused by mutableStateOf(false)
    private var motionAllowed by mutableStateOf(false)
    private val powerReceiver=object:BroadcastReceiver() {
        override fun onReceive(context:Context,intent:Intent) { refreshMotionPolicy() }
    }

    private fun refreshMotionPolicy() {
        motionAllowed = ValueAnimator.areAnimatorsEnabled() &&
            !getSystemService(PowerManager::class.java).isPowerSaveMode
    }
    override fun onStart() {
        super.onStart()
        ContextCompat.registerReceiver(this,powerReceiver,IntentFilter(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED),ContextCompat.RECEIVER_NOT_EXPORTED)
        refreshMotionPolicy()
        started = true
    }
    override fun onResume() { super.onResume(); refreshMotionPolicy(); resumed = true }
    override fun onPause() { resumed = false; super.onPause() }
    override fun onStop() { started = false; unregisterReceiver(powerReceiver); super.onStop() }
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        focused = hasFocus
        if(hasFocus) refreshMotionPolicy()
    }
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(statusBarStyle=SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
            navigationBarStyle=SystemBarStyle.dark(android.graphics.Color.TRANSPARENT))
        val store = Store(this)
        setContent { PreviewApp(store,started,started && resumed && focused,motionAllowed) }
    }
}

private val Mint = Color(0xFF35D995)
private val SoftMint = Color(0xFF76D8BA)
private val Dark = darkColorScheme(primary = Mint, onPrimary = Color(0xFF06251C), secondary = SoftMint,
    background = Color(0xFF090D10), onBackground = Color(0xFFE6EDF3), surface = Color(0xFF151B1E), surfaceContainer = Color(0xFF171E21),
    surfaceVariant = Color(0xFF20292B), onSurface = Color(0xFFE6EDF3), onSurfaceVariant = Color(0xFFB2BDCA), error = Color(0xFFFF9DA7), primaryContainer = Color(0xFF183D32), onPrimaryContainer = Color(0xFFD8F6E9), secondaryContainer = Color(0xFF253B33), onSecondaryContainer = Color(0xFFD8F6E9), tertiaryContainer = Color(0xFF273631), onTertiaryContainer = Color(0xFFE6EDF3), inverseSurface = Color(0xFFE6EDF3), inverseOnSurface = Color(0xFF15201C))


private val LocalRussian = compositionLocalOf { false }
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
@Composable private fun tr(s: String): String = if (LocalRussian.current) ru[s] ?: s else s

private enum class Page(val label: String) { Home("Home"), Profiles("Profiles"), Rules("Rules"), Settings("Settings"), Networks("Network"), Dns("DNS"), Socks("SOCKS5"), Notifications("Notifications"), Diagnostics("Diagnostics"), Applications("Applications"), CustomBlock("Block"), CustomVPN("VPN"), CustomDirect("Direct") }
private val LocalUiMotion = compositionLocalOf { false }

@Composable private fun PreviewApp(store: Store, started: Boolean, visible: Boolean, motionAllowed: Boolean) {
    val foreground = visible && motionAllowed
    var data by remember { mutableStateOf(variantInitialData(store.read())) }
    var page by remember { mutableStateOf(Page.Home) }
    val orbitPhase = rememberSaveable { mutableFloatStateOf(0f) }
    val atmospherePhase = rememberSaveable { mutableFloatStateOf(0f) }
    val telemetryVisible = visible && (page == Page.Home || page == Page.Diagnostics || page == Page.Notifications)
    val variant = rememberVariantSession(data,started && (telemetryVisible || data.prefs.notifications))
    val connection = variant.connection
    var notice by remember { mutableStateOf(false) }
    val russian = androidx.compose.ui.platform.LocalLocale.current.platformLocale.language == "ru"
    val profile = data.profiles.firstOrNull { it.id == data.selected }
    val update: (LocalData) -> Unit = { data = it; store.write(it) }
    // The clean variant never invents measurements. The simulation variant is isolated in its source set.
    VariantNotification(data,connection,started)
    val tabs = listOf(Page.Home,Page.Profiles,Page.Rules,Page.Settings)
    val rulePages = setOf(Page.Applications,Page.CustomBlock,Page.CustomVPN,Page.CustomDirect)
    val selectedTab = if(page in tabs) page else if(page in rulePages) Page.Rules else Page.Settings
    fun back() { page = if(page in tabs) Page.Home else if(page in rulePages) Page.Rules else Page.Settings }
    BackHandler(page != Page.Home) { back() }
    if(!started) return
    CompositionLocalProvider(LocalRussian provides russian, LocalUiMotion provides foreground) {
        MaterialTheme(colorScheme = Dark) {
            Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
                SpaceBackdrop()
                if(notice) PreviewModal(tr("Connection unavailable"),{notice=false},actions={Button(onClick={notice=false},modifier=Modifier.fillMaxWidth(),shape=RoundedCornerShape(14.dp)){Text(tr("Close"))}}){Text(tr("Transport is not installed."))}
                Scaffold(containerColor = Color.Transparent, contentColor = MaterialTheme.colorScheme.onSurface, bottomBar = {
                    GlassNavigation(tabs, selectedTab, foreground) { page = it }
                }) { padding ->
                    AnimatedContent(targetState=page, modifier=Modifier.fillMaxSize().padding(padding),
                        transitionSpec={
                            if(!foreground) EnterTransition.None togetherWith ExitTransition.None
                            else {
                                val direction=if(targetState.ordinal>=initialState.ordinal) 1 else -1
                                (slideInHorizontally(tween(280)) { it/9*direction } + fadeIn(tween(230))) togetherWith
                                    (slideOutHorizontally(tween(230)) { -it/12*direction } + fadeOut(tween(170)))
                            }
                        },label="screen") { screen ->
                        Column(Modifier.fillMaxSize().padding(horizontal = 18.dp)) {
                            if(screen !in tabs) {
                                Row(Modifier.fillMaxWidth().padding(top=4.dp,bottom=8.dp),verticalAlignment=Alignment.CenterVertically) {
                                    IconButton(onClick={back()}) { Text("‹",fontSize=32.sp,color=MaterialTheme.colorScheme.primary,modifier=Modifier.semantics{contentDescription=if(russian)"Назад" else "Back"}) }
                                    Text(tr(screen.label),fontSize=24.sp,lineHeight=28.sp,fontWeight=FontWeight.Normal,color=MaterialTheme.colorScheme.onSurface,modifier=Modifier.weight(1f))
                                }
                            } else Spacer(Modifier.height(8.dp))
                            when(screen) {
                                Page.Home -> Home(data,connection,orbitPhase,atmospherePhase,foreground && page==Page.Home,{
                                    if (variant.field != null) page = Page.Diagnostics
                                    else if (profile == null) page = Page.Profiles
                                    else if (!variant.toggle()) notice = true
                                }, variant.simulation, variant.field)
                                Page.Profiles -> Profiles(data,update)
                                Page.Rules -> Rules(data,update){page=it}
                                Page.Applications -> ApplicationsPage(data,update)
                                Page.CustomBlock,Page.CustomVPN,Page.CustomDirect -> CustomRules(data,update,when(screen){Page.CustomBlock->Policy.Block;Page.CustomDirect->Policy.Direct;else->Policy.VPN})
                                Page.Settings -> SettingsIndex { page=it }
                                Page.Diagnostics -> if (variant.field != null) {
                                    variant.field.Screen(started && page == Page.Diagnostics)
                                } else Diagnostics(data,connection,update,variant.controls)
                                else -> SettingsDetail(screen,data,connection,update)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable private fun GlassNavigation(tabs: List<Page>, selected:Page, motion:Boolean, navigate:(Page)->Unit) {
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

@Composable private fun Section(name: String) {
    Text(tr(name),Modifier.padding(top=10.dp,bottom=3.dp),style=MaterialTheme.typography.titleMedium,fontWeight=FontWeight.SemiBold)
}
@Composable internal fun Panel(compact:Boolean=false,content: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth(),shape=RoundedCornerShape(24.dp),border=androidx.compose.foundation.BorderStroke(1.dp,MaterialTheme.colorScheme.onSurface.copy(alpha=.18f)),colors=CardDefaults.cardColors(containerColor=MaterialTheme.colorScheme.surface.copy(alpha=.96f),contentColor=MaterialTheme.colorScheme.onSurface)) {
        Column(Modifier.padding(horizontal=if(compact)14.dp else 16.dp,vertical=if(compact)12.dp else 16.dp),verticalArrangement=Arrangement.spacedBy(if(compact)4.dp else 10.dp),content=content)
    }
}
@Composable private fun ScrollPage(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(bottom=18.dp),verticalArrangement=Arrangement.spacedBy(12.dp),content=content)
}
@Composable private fun StateLabel(state: LinkState) = tr(when(state) {LinkState.Idle->"Disconnected";LinkState.Starting->"Connecting";LinkState.Connected->"Connected";LinkState.Stopping->"Disconnecting";LinkState.Failed->"Connection failed"})
@Composable private fun Home(data: LocalData,connection:ConnectionPresentation,orbitPhase:MutableFloatState,atmospherePhase:MutableFloatState,foreground:Boolean,toggle:()->Unit,simulation:Boolean,field:FieldView?) {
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
            Column(Modifier.fillMaxWidth(),horizontalAlignment=Alignment.CenterHorizontally) {
                AnimatedContent(targetState=state,transitionSpec={if(motion) fadeIn(tween(220)) togetherWith fadeOut(tween(160)) else EnterTransition.None togetherWith ExitTransition.None},label="status") { s ->
                    Text(field?.title ?: StateLabel(s),color=accent,fontWeight=FontWeight.Normal,fontSize=if(compact)22.sp else 26.sp,maxLines=1)
                }
                Text(field?.subtitle ?: tr(when(state){LinkState.Connected->if(simulation)"Simulation" else "Connected";LinkState.Starting->"Tap to cancel";LinkState.Stopping->"Disconnecting";LinkState.Failed->"Tap to retry";else->if(profile!=null&&simulation)"Simulation · tap to connect" else if(profile!=null)"Transport unavailable" else "Select a profile"}),color=scheme.onSurfaceVariant,style=MaterialTheme.typography.bodySmall,maxLines=1)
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
                        Text(sockets.label,color=healthColor(sockets.health),fontFamily=FontFamily.Monospace,fontSize=if(sockets.label.length>12)13.sp else valueSize,lineHeight=20.sp,maxLines=1)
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

@Composable private fun Profiles(data:LocalData,update:(LocalData)->Unit) {
    var editing by remember { mutableStateOf<Profile?>(null) }
    var details by remember { mutableStateOf<Profile?>(null) }
    var deleting by remember { mutableStateOf<Profile?>(null) }
    val ctx=LocalContext.current
    val scheme=MaterialTheme.colorScheme
    val selected=data.profiles.firstOrNull{it.id==data.selected}
    ScrollPage {
        if(selected==null) Panel { Row(verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(12.dp)){IconMedallion(Mark.Server);Column(Modifier.weight(1f)){Text(tr("No profiles"),fontSize=17.sp);Text(tr("Import a server profile to get started."),style=MaterialTheme.typography.bodySmall,color=scheme.onSurfaceVariant)}} }
        selected?.let { p ->
            val shape=RoundedCornerShape(26.dp)
            Column(Modifier.fillMaxWidth().clip(shape).background(Brush.linearGradient(listOf(scheme.primary.copy(alpha=.15f),scheme.surface.copy(alpha=.98f))))
                .border(1.dp,scheme.primary.copy(alpha=.55f),shape).padding(14.dp),verticalArrangement=Arrangement.spacedBy(12.dp)) {
                Row(verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(12.dp)) {
                    IconMedallion(Mark.Server)
                    Column(Modifier.weight(1f)){Text(p.name,fontSize=18.sp,color=scheme.onSurface,fontWeight=FontWeight.Medium,maxLines=2,overflow=TextOverflow.Ellipsis)
                        Text(p.endpoint + if(p.dnsConfigured) " · IMAP + DNS" else " · IMAP",style=MaterialTheme.typography.bodySmall,color=scheme.onSurfaceVariant,maxLines=2)}
                    Surface(shape=RoundedCornerShape(12.dp),color=scheme.primary.copy(alpha=.13f),contentColor=scheme.primary) {
                        Text(tr("Selected"),Modifier.padding(horizontal=9.dp,vertical=6.dp),style=MaterialTheme.typography.labelMedium)
                    }
                }
                Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.spacedBy(10.dp)) {
                    OutlinedButton(onClick={editing=p},modifier=Modifier.weight(1f).heightIn(min=48.dp),shape=RoundedCornerShape(16.dp),colors=ButtonDefaults.outlinedButtonColors(contentColor=scheme.onSurface)){Text(tr("Edit"),maxLines=2)}
                    OutlinedButton(onClick={details=p},modifier=Modifier.weight(1f).heightIn(min=48.dp),shape=RoundedCornerShape(16.dp),colors=ButtonDefaults.outlinedButtonColors(contentColor=scheme.onSurface)){Text(tr("Profile details"),maxLines=2)}
                }
            }
        }
        FeedbackButton(
            label=tr("Import from clipboard"),
            feedbackLabel={tr(it)},
            action={
                runCatching {
                    val clipboard=ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                    val clip=clipboard.primaryClip
                    val raw=if(clip!=null&&clip.itemCount>0) clip.getItemAt(0).text?.toString() else null
                    // Do not dereference arbitrary clipboard URIs or retain clipboard contents.
                    if(clip!=null&&clip.itemCount>0&&raw==null) ActionFeedback.InvalidLink
                    else classifyImport(raw)
                }.getOrElse { ActionFeedback.ClipboardUnavailable }
            }
        )
    }
    details?.let{p->
        PreviewModal(tr("Profile details"),{details=null},actions={
            OutlinedButton(onClick={details=null;deleting=p},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp),colors=ButtonDefaults.outlinedButtonColors(contentColor=scheme.error)){Text(tr("Delete"))}
            Button(onClick={details=null},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text(tr("Close"))}
        }) {
            Row(verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(12.dp)){
                IconMedallion(Mark.Server)
                Column(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(2.dp)){
                    Text(p.name,fontSize=18.sp,lineHeight=22.sp,fontWeight=FontWeight.Medium)
                    Text(if(p.dnsConfigured)"IMAP + DNS" else "IMAP",fontSize=12.sp,lineHeight=14.sp,color=scheme.onSurfaceVariant)
                }
                if(data.selected==p.id) Text(tr("Selected"),style=MaterialTheme.typography.labelMedium,color=scheme.primary)
            }
            Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(scheme.surfaceVariant.copy(alpha=.55f)).padding(12.dp),verticalArrangement=Arrangement.spacedBy(3.dp)){
                Text(tr("Server"),style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant)
                Text(p.endpoint,fontSize=15.sp,lineHeight=19.sp)
            }
            if(data.profiles.size>1) {
                Text(tr("Other profiles"),style=MaterialTheme.typography.labelLarge)
                data.profiles.filter{it.id!=p.id}.forEach{other->
                    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp)).border(1.dp,scheme.onSurface.copy(alpha=.16f),RoundedCornerShape(14.dp))
                        .clickable(role=Role.Button){update(data.select(other.id));details=null}.padding(horizontal=12.dp,vertical=10.dp),verticalAlignment=Alignment.CenterVertically){
                        Column(Modifier.weight(1f),verticalArrangement=Arrangement.spacedBy(2.dp)){
                            Text(other.name,fontSize=15.sp,lineHeight=18.sp)
                            Text(other.endpoint,fontSize=12.sp,lineHeight=14.sp,color=scheme.onSurfaceVariant,maxLines=1,overflow=TextOverflow.Ellipsis)
                        }
                        Text(tr("Select"),color=scheme.primary,style=MaterialTheme.typography.labelMedium)
                    }
                }
            }
        }
    }
    editing?.let { p ->
        var name by remember(p.id){mutableStateOf(p.name)}
        var endpoint by remember(p.id){mutableStateOf(p.endpoint)}
        var dns by remember(p.id){mutableStateOf(p.dnsConfigured)}
        PreviewModal(tr(if(data.profiles.any{it.id==p.id}) "Edit" else "New profile"),{editing=null},actions={
            OutlinedButton(onClick={editing=null},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text(tr("Cancel"))}
            Button(enabled=validName(name)&&endpoint.isNotBlank(),onClick={
                val next=p.copy(name=name.trim(),endpoint=endpoint.trim(),dnsConfigured=dns)
                val existing=data.profiles.any{it.id==p.id}
                val items=if(existing) data.profiles.map{if(it.id==p.id)next else it} else data.profiles+next
                update(data.copy(profiles=items,selected=if(existing)data.selected else p.id));editing=null
            },modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text(tr("Save"))}
        }) {
            OutlinedTextField(name,{name=it.take(64)},modifier=Modifier.fillMaxWidth(),label={Text(tr("Name"))},singleLine=true,shape=RoundedCornerShape(16.dp))
            OutlinedTextField(endpoint,{endpoint=it.take(120)},modifier=Modifier.fillMaxWidth(),label={Text(tr("Server label"))},singleLine=true,shape=RoundedCornerShape(16.dp))
            Toggle("DNS configured",dns){dns=it}
        }
    }
    deleting?.let{p->
        PreviewModal(tr("Delete profile"),{deleting=null},actions={
            OutlinedButton(onClick={deleting=null},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text(tr("Cancel"))}
            Button(onClick={update(data.remove(p.id));deleting=null},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp),colors=ButtonDefaults.buttonColors(containerColor=scheme.error,contentColor=scheme.onError)){Text(tr("Delete"))}
        }){Text(p.name,fontSize=16.sp,lineHeight=20.sp)}
    }
}

/** A transient result belongs to the triggering control. Repeated taps restart its timer. */
@Composable private fun FeedbackButton(label:String,feedbackLabel:@Composable (String)->String,action:()->ActionFeedback,mark:Mark?=null,outlined:Boolean=false) {
    val scheme=MaterialTheme.colorScheme
    var feedback by remember { mutableStateOf<ActionFeedback?>(null) }
    var attempt by remember { mutableIntStateOf(0) }
    val shake=remember { Animatable(0f) }
    val interaction=remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val motion=LocalUiMotion.current
    val scale by animateFloatAsState(if(pressed&&motion) .98f else 1f,if(motion)tween(130) else snap(),label="feedback press")
    val error=feedback?.error==true
    val result=feedback
    val currentLabel=if(result!=null) feedbackLabel(result.label) else label
    val start by animateColorAsState(if(error)Color(0xFFB83B4E) else if(outlined)scheme.surface else scheme.secondary,if(motion)tween(140) else snap(),label="feedback start")
    val end by animateColorAsState(if(error)Color(0xFFE06472) else if(outlined)scheme.surface else scheme.primary,if(motion)tween(140) else snap(),label="feedback end")
    val ink by animateColorAsState(if(error)Color.White else if(outlined)scheme.onSurface else scheme.onPrimary,if(motion)tween(140) else snap(),label="feedback ink")
    LaunchedEffect(attempt,motion) {
        if(!motion) {
            shake.snapTo(0f)
            if(feedback!=null){delay(1000L);feedback=null}
        } else if(feedback!=null){
            shake.snapTo(0f)
            if(error) {
                shake.animateTo(0f,keyframes{durationMillis=280; 0f at 0; -1f at 55; 1f at 110; -.6f at 165; .4f at 220; 0f at 280})
                shake.snapTo(0f)
            }
            delay(if(error)1500L else 1000L)
            feedback=null
        }
    }
    val shape=RoundedCornerShape(16.dp)
    Box(Modifier.fillMaxWidth().heightIn(min=if(outlined)48.dp else 54.dp)
        .offset(x=(shake.value*3f).dp).scale(scale).clip(shape)
        .background(Brush.horizontalGradient(listOf(start,end)))
        .then(if(outlined)Modifier.border(1.dp,scheme.onSurface.copy(alpha=.24f),shape) else Modifier)
        .semantics{liveRegion=LiveRegionMode.Polite;stateDescription=currentLabel}
        .clickable(interactionSource=interaction,indication=null,role=Role.Button,onClick={feedback=action();attempt++}),
        contentAlignment=Alignment.Center) {
        AnimatedContent(targetState=currentLabel,transitionSpec={if(motion) fadeIn(tween(130)) togetherWith fadeOut(tween(90)) else EnterTransition.None togetherWith ExitTransition.None},label="button label"){
            Row(Modifier.padding(horizontal=12.dp,vertical=10.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(8.dp)){
                if(mark!=null && it==label) Glyph(mark,ink,Modifier.size(21.dp))
                Text(it,color=ink,fontSize=15.sp,lineHeight=18.sp,maxLines=2,textAlign=androidx.compose.ui.text.style.TextAlign.Center)
            }
        }
    }
}

@Composable private fun PreviewModal(title:String,dismiss:()->Unit,actions:@Composable RowScope.()->Unit,content:@Composable ColumnScope.()->Unit) {
    val scheme=MaterialTheme.colorScheme
    Dialog(onDismissRequest=dismiss) {
        Surface(modifier=Modifier.fillMaxWidth(),shape=RoundedCornerShape(24.dp),color=scheme.surface,contentColor=scheme.onSurface,
            border=BorderStroke(1.dp,scheme.onSurface.copy(alpha=.20f))) {
            Column(Modifier.padding(20.dp).verticalScroll(rememberScrollState()),verticalArrangement=Arrangement.spacedBy(14.dp)) {
                Text(title,fontSize=21.sp,lineHeight=25.sp,fontWeight=FontWeight.Medium)
                Column(Modifier.fillMaxWidth(),verticalArrangement=Arrangement.spacedBy(10.dp),content=content)
                Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.spacedBy(10.dp),verticalAlignment=Alignment.CenterVertically,content=actions)
            }
        }
    }
}

@Composable private fun IconMedallion(mark:Mark) {
    val scheme=MaterialTheme.colorScheme
    Box(Modifier.size(46.dp).clip(CircleShape).background(scheme.primary.copy(alpha=.12f)).border(1.dp,scheme.primary.copy(alpha=.32f),CircleShape),contentAlignment=Alignment.Center){
        Glyph(mark,scheme.primary,Modifier.size(25.dp))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable private fun FlowActions(content:@Composable FlowRowScope.()->Unit){FlowRow(horizontalArrangement=Arrangement.spacedBy(4.dp),content=content)}
@Composable private fun PolicyChoice(policy:Policy,choose:(Policy)->Unit) {
    FlowActions { Policy.entries.forEach { p->FilterChip(selected=p==policy,onClick={choose(p)},label={Text(p.name)}) } }
}
@Composable private fun Rules(data:LocalData,update:(LocalData)->Unit,open:(Page)->Unit) {
    val p=data.prefs
    val scheme=MaterialTheme.colorScheme
    ScrollPage {
        Panel(compact=true) {
            Text(tr("Direct"),fontSize=17.sp,modifier=Modifier.padding(bottom=3.dp))
            RuleToggle("Russian sites","GeoSite · .ru / .рф",p.directSites){update(data.copy(prefs=p.copy(directSites=it)))}
            RuleToggle("Russian IP addresses","GeoIP · IPv4 / IPv6",p.directIPs){update(data.copy(prefs=p.copy(directIPs=it)))}
            RuleToggle("Russian applications","Automatic app detection",p.directApps){update(data.copy(prefs=p.copy(directApps=it)))}
        }
        Panel(compact=true) {
            Text(tr("Blocking"),fontSize=17.sp,modifier=Modifier.padding(bottom=3.dp))
            RuleToggle("Ads and trackers","GeoSite · HaGeZi",p.blockAds){update(data.copy(prefs=p.copy(blockAds=it)))}
            RuleToggle("Malicious sites","HaGeZi threat list",p.blockThreats){update(data.copy(prefs=p.copy(blockThreats=it)))}
        }
        Panel {
            Text(tr("Custom rules"),fontSize=19.sp)
            listOf(Policy.Block to Page.CustomBlock,Policy.VPN to Page.CustomVPN,Policy.Direct to Page.CustomDirect).forEach { (policy,page) ->
                val color=policyTint(policy)
                val shape=RoundedCornerShape(18.dp)
                Row(Modifier.fillMaxWidth().clip(shape).border(1.dp,scheme.onSurface.copy(alpha=.22f),shape)
                    .clickable(role=Role.Button){open(page)}.padding(horizontal=14.dp,vertical=12.dp),verticalAlignment=Alignment.CenterVertically) {
                    Text(policy.name,color=color,modifier=Modifier.weight(1f))
                    Text("${data.rules.count{it.policy==policy}} rules",color=scheme.onSurfaceVariant,style=MaterialTheme.typography.bodySmall)
                    Spacer(Modifier.width(10.dp));Text("›",color=scheme.onSurfaceVariant,fontSize=22.sp)
                }
            }
        }
        EntryCard(Mark.Apps,tr("Applications"),"${data.apps.count{it.value==Policy.Direct}} direct · ${data.apps.count{it.value==Policy.VPN}} VPN · ${data.apps.count{it.value==Policy.Block}} blocked") {open(Page.Applications)}
    }
}

@Composable private fun policyTint(policy:Policy?):Color {
    val scheme=MaterialTheme.colorScheme
    return when(policy){Policy.Block->scheme.error;Policy.Direct->scheme.primary;Policy.VPN->scheme.onSurface;null->scheme.onSurfaceVariant}
}
private data class InstalledApp(val pkg:String,val label:String,val icon:ImageBitmap?)
@Composable private fun ApplicationsPage(data:LocalData,update:(LocalData)->Unit) {
    val ctx=LocalContext.current
    val scheme=MaterialTheme.colorScheme
    var search by remember{mutableStateOf("")}
    var configuredOnly by remember{mutableStateOf(false)}
    var installed by remember{mutableStateOf<List<InstalledApp>?>(null)}
    LaunchedEffect(ctx) {
        installed=withContext(Dispatchers.IO){
            val pm=ctx.packageManager
            pm.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER),0)
                .distinctBy{it.activityInfo.packageName}.map { entry ->
                    val icon=runCatching{entry.loadIcon(pm).toBitmap(96,96).asImageBitmap()}.getOrNull()
                    InstalledApp(entry.activityInfo.packageName,entry.loadLabel(pm).toString(),icon)
                }.sortedWith(compareBy(String.CASE_INSENSITIVE_ORDER){it.label})
        }
    }
    val all=installed.orEmpty()
    val shown=all.filter{(!configuredOnly||it.pkg in data.apps)&&(it.label.contains(search,true)||it.pkg.contains(search,true))}
    Column(Modifier.fillMaxSize(),verticalArrangement=Arrangement.spacedBy(10.dp)) {
        OutlinedTextField(search,{search=it},modifier=Modifier.fillMaxWidth(),singleLine=true,shape=RoundedCornerShape(20.dp),
            placeholder={Text(tr("Search apps"))},leadingIcon={Glyph(Mark.Search,scheme.onSurfaceVariant,Modifier.size(21.dp))},
            trailingIcon={if(search.isNotEmpty())TextButton(onClick={search=""}){Text("×")}})
        Row(verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(8.dp)){
            FilterChip(selected=!configuredOnly,onClick={configuredOnly=false},label={Text(tr("All"))},shape=RoundedCornerShape(20.dp))
            FilterChip(selected=configuredOnly,onClick={configuredOnly=true},label={Text(tr("Configured"))},shape=RoundedCornerShape(20.dp))
            Spacer(Modifier.weight(1f))
            Text(if(installed==null)"…" else "${shown.size}",style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant)
        }
        if(installed==null) Box(Modifier.weight(1f).fillMaxWidth(),contentAlignment=Alignment.Center){CircularProgressIndicator()}
        else if(shown.isEmpty()) Box(Modifier.weight(1f).fillMaxWidth(),contentAlignment=Alignment.Center){Text("No matching applications",color=scheme.onSurfaceVariant)}
        else LazyColumn(Modifier.weight(1f).fillMaxWidth(),verticalArrangement=Arrangement.spacedBy(8.dp),contentPadding=PaddingValues(bottom=10.dp)){
            items(shown,key={it.pkg}){app->
                var menu by remember{mutableStateOf(false)}
                val selected=data.apps[app.pkg]
                val effective=previewAppPolicy(app.pkg,app.label,data.prefs.directApps,selected)
                val tint=policyTint(effective)
                val shape=RoundedCornerShape(19.dp)
                Row(Modifier.fillMaxWidth().clip(shape).background(scheme.surface.copy(alpha=.96f))
                    .border(1.dp,if(selected==null)scheme.onSurface.copy(alpha=.13f) else tint.copy(alpha=.38f),shape)
                    .clickable(role=Role.Button){menu=true}.padding(horizontal=12.dp,vertical=10.dp),
                    horizontalArrangement=Arrangement.spacedBy(10.dp),verticalAlignment=Alignment.CenterVertically) {
                    Box(Modifier.size(40.dp).clip(RoundedCornerShape(12.dp)),contentAlignment=Alignment.Center){
                        if(app.icon!=null) Image(app.icon,contentDescription=null,modifier=Modifier.fillMaxSize())
                        else Glyph(Mark.Apps,scheme.onSurfaceVariant,Modifier.size(26.dp))
                    }
                    Column(Modifier.weight(1f)){
                        Text(app.label,fontSize=15.sp,lineHeight=18.sp,fontWeight=FontWeight.Medium,maxLines=1,overflow=TextOverflow.Ellipsis)
                        Text(app.pkg,color=scheme.onSurfaceVariant,fontSize=11.sp,lineHeight=13.sp,maxLines=1,overflow=TextOverflow.Ellipsis)
                    }
                    Box {
                        Surface(shape=RoundedCornerShape(14.dp),color=tint.copy(alpha=if(selected==null).08f else .14f),contentColor=tint){
                            Row(Modifier.padding(horizontal=10.dp,vertical=8.dp),verticalAlignment=Alignment.CenterVertically){
                                Text(if(selected==null) "${tr("Auto")} • ${tr(effective.name)}" else tr(selected.name),fontSize=12.sp,lineHeight=14.sp,maxLines=1)
                                Spacer(Modifier.width(6.dp));Text("⌄",fontSize=13.sp)
                            }
                        }
                        DropdownMenu(expanded=menu,onDismissRequest={menu=false},shape=RoundedCornerShape(18.dp),containerColor=scheme.surfaceContainer){
                            listOf<Policy?>(null,Policy.VPN,Policy.Direct,Policy.Block).forEach{choice->
                                DropdownMenuItem(text={Text(tr(choice?.name ?: "Automatic"),color=policyTint(choice))},onClick={
                                    menu=false
                                    update(data.copy(apps=if(choice==null)data.apps-app.pkg else data.apps+(app.pkg to choice)))
                                },trailingIcon={if(choice==selected)Text("✓",color=scheme.primary)})
                            }
                        }
                    }
                }
            }
        }
    }
}
@Composable private fun CustomRules(data:LocalData,update:(LocalData)->Unit,policy:Policy) {
    var editing by remember{mutableStateOf<Rule?>(null)}
    val rules=data.rules.filter{it.policy==policy}
    val scheme=MaterialTheme.colorScheme
    ScrollPage {
        rules.forEach { r->
            Panel{
                Row(verticalAlignment=Alignment.CenterVertically){
                    Column(Modifier.weight(1f)){
                        Text(tr(r.kind),color=scheme.onSurfaceVariant,style=MaterialTheme.typography.labelMedium)
                        Text(r.value,fontWeight=FontWeight.Medium)
                    }
                    TextButton(onClick={editing=r}){Text(tr("Edit"))}
                    TextButton(onClick={update(data.copy(rules=data.rules.filterNot{it.id==r.id}))}){Text(tr("Delete"),color=scheme.error)}
                }
            }
        }
        if(rules.isEmpty()) Panel(compact=true) { Text(tr("No destination rules"),modifier=Modifier.padding(vertical=4.dp),color=scheme.onSurfaceVariant,style=MaterialTheme.typography.bodyMedium) }
        Button(onClick={editing=Rule(UUID.randomUUID().toString(),"Domain","",policy)},modifier=Modifier.fillMaxWidth().heightIn(min=50.dp),shape=RoundedCornerShape(18.dp)){Text(tr("New rule"))}
    }
    editing?.let{r->
        var kind by remember(r.id){mutableStateOf(r.kind)}
        var value by remember(r.id){mutableStateOf(r.value)}
        PreviewModal(tr(if(data.rules.any{it.id==r.id}) "Edit rule" else "New rule"),{editing=null},actions={
            OutlinedButton(onClick={editing=null},modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text(tr("Cancel"))}
            Button(enabled=validRule(kind,value),onClick={
                val next=r.copy(kind=kind,value=value.trim())
                update(data.copy(rules=if(data.rules.any{it.id==r.id}) data.rules.map{if(it.id==r.id)next else it} else data.rules+next));editing=null
            },modifier=Modifier.weight(1f),shape=RoundedCornerShape(14.dp)){Text(tr("Save"))}
        }){
            Text(tr(policy.name),color=policyTint(policy),style=MaterialTheme.typography.labelLarge)
            Text(tr("Rule type"),style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant)
            Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.spacedBy(6.dp)){
                listOf("Domain","CIDR","Port").forEach{k->
                    FilterChip(selected=kind==k,onClick={kind=k},modifier=Modifier.weight(1f),shape=RoundedCornerShape(12.dp),
                        label={Box(Modifier.fillMaxWidth(),contentAlignment=Alignment.Center){Text(tr(k),maxLines=1,fontSize=12.sp)}})
                }
            }
            OutlinedTextField(value,{value=it.take(253)},modifier=Modifier.fillMaxWidth(),label={Text(tr(kind))},
                placeholder={Text(when(kind){"CIDR"->"192.0.2.0/24";"Port"->"443";else->"example.org"})},
                singleLine=true,shape=RoundedCornerShape(16.dp),isError=value.isNotEmpty()&&!validRule(kind,value),
                keyboardOptions=KeyboardOptions(keyboardType=if(kind=="Port")KeyboardType.Number else KeyboardType.Uri))
        }
    }
}

@Composable private fun RuleToggle(label:String,subtitle:String,checked:Boolean,change:(Boolean)->Unit) {
    val scheme=MaterialTheme.colorScheme
    Row(Modifier.fillMaxWidth().heightIn(min=48.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(10.dp)) {
        Column(Modifier.weight(1f)) {
            Text(tr(label),fontSize=15.sp,lineHeight=18.sp,color=scheme.onSurface)
            Text(tr(subtitle),fontSize=11.sp,lineHeight=13.sp,color=scheme.onSurfaceVariant,maxLines=1,overflow=TextOverflow.Ellipsis)
        }
        Switch(checked,onCheckedChange=change,modifier=Modifier.semantics{contentDescription=label})
    }
}
@Composable private fun Toggle(label:String,checked:Boolean,change:(Boolean)->Unit) {
    Row(Modifier.fillMaxWidth().heightIn(min=48.dp),verticalAlignment=Alignment.CenterVertically){Text(tr(label),Modifier.weight(1f));Switch(checked,onCheckedChange=change,modifier=Modifier.semantics{contentDescription=label})}
}
@Composable private fun EntryCard(mark:Mark,title:String,subtitle:String,open:()->Unit) {
    val scheme=MaterialTheme.colorScheme
    Card(onClick=open,modifier=Modifier.fillMaxWidth(),shape=RoundedCornerShape(24.dp),
        border=BorderStroke(1.dp,scheme.onSurface.copy(alpha=.18f)),
        colors=CardDefaults.cardColors(containerColor=scheme.surface.copy(alpha=.96f),contentColor=scheme.onSurface)) {
        Row(Modifier.padding(14.dp).heightIn(min=48.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(12.dp)){
            IconMedallion(mark)
            Column(Modifier.weight(1f)){Text(title,fontSize=16.sp,lineHeight=19.sp,color=scheme.onSurface);Text(subtitle,fontSize=12.sp,lineHeight=14.sp,color=scheme.onSurfaceVariant)}
            Text("›",fontSize=26.sp,color=scheme.onSurfaceVariant)
        }
    }
}
@Composable private fun SettingsIndex(open:(Page)->Unit) {
    ScrollPage {
        val items=listOf(
            Triple(Page.Networks,"Wi-Fi and mobile",Mark.Network),
            Triple(Page.Dns,"Resolvers and fallback",Mark.Dns),
            Triple(Page.Socks,"Local proxy preferences",Mark.Port),
            Triple(Page.Notifications,"Display preferences",Mark.Bell),
            Triple(Page.Diagnostics,"Metrics and trace export",Mark.Pulse))
        items.forEach{(page,subtitle,icon)->EntryCard(icon,tr(page.label),tr(subtitle)){open(page)}}
    }
}

@Composable private fun SettingsDetail(screen:Page,data:LocalData,connection:ConnectionPresentation,update:(LocalData)->Unit) {
    val p=data.prefs
    fun save(next:Preferences)=update(data.copy(prefs=next))
    ScrollPage {
        when(screen){
            Page.Networks->{
                Panel(compact=true) {
                    RuleToggle("Wi-Fi","Use VPN on Wi-Fi networks",p.wifi){if(it||p.mobile)save(p.copy(wifi=it))}
                    RuleToggle("Mobile","Use VPN on mobile networks",p.mobile){if(it||p.wifi)save(p.copy(mobile=it))}
                    HorizontalDivider(Modifier.padding(vertical=4.dp),color=MaterialTheme.colorScheme.onSurface.copy(alpha=.13f))
                    RuleToggle("Auto-connect","Connect automatically",p.autoConnect){save(p.copy(autoConnect=it))}
                    RuleToggle("Allow UDP","Permit UDP traffic",p.udp){save(p.copy(udp=it))}
                }
                Panel(compact=true) {
                    RuleToggle("Hotspot traffic through VPN","Share VPN with hotspot devices",p.hotspotThroughVpn){save(p.copy(hotspotThroughVpn=it))}
                    RuleToggle("VPN kill switch","Block traffic if VPN fails",p.killSwitch){save(p.copy(killSwitch=it))}
                }
                Panel(compact=true) {
                    RuleToggle("Network monitoring","Check internet availability",p.monitorNetwork){save(p.copy(monitorNetwork=it,pauseOnNormal=if(it)p.pauseOnNormal else false))}
                    Row(Modifier.fillMaxWidth().heightIn(min=48.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(10.dp)) {
                        Column(Modifier.weight(1f)) {
                            Text(tr("Pause on normal networks"),fontSize=15.sp,lineHeight=18.sp,color=MaterialTheme.colorScheme.onSurface)
                            Text(tr("Resume when restrictions return"),fontSize=11.sp,lineHeight=13.sp,color=MaterialTheme.colorScheme.onSurfaceVariant,maxLines=1,overflow=TextOverflow.Ellipsis)
                        }
                        Switch(checked=p.pauseOnNormal,onCheckedChange={save(p.copy(pauseOnNormal=it))},enabled=p.monitorNetwork,
                            modifier=Modifier.semantics{contentDescription="Pause on normal networks"})
                    }
                }
                Text(tr("Preferences only · engine unavailable"),style=MaterialTheme.typography.labelSmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Page.Dns->Panel {
                val profile=data.profiles.firstOrNull{it.id==data.selected}
                Text(tr(if(profile?.dnsConfigured==true)"Configured" else "Not configured"),fontSize=19.sp)
                HorizontalDivider(color=MaterialTheme.colorScheme.onSurface.copy(alpha=.13f))
                Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically){Text(tr("Service"),Modifier.weight(1f),style=MaterialTheme.typography.bodyMedium);Text(tr("Unavailable"),color=MaterialTheme.colorScheme.onSurfaceVariant,style=MaterialTheme.typography.labelMedium)}
            }
            Page.Socks->Panel {
                Toggle("SOCKS5",p.socks){save(p.copy(socks=it))}
                HorizontalDivider(color=MaterialTheme.colorScheme.onSurface.copy(alpha=.13f))
                Row(Modifier.fillMaxWidth().heightIn(min=36.dp),verticalAlignment=Alignment.CenterVertically){Text(tr("Local port"),Modifier.weight(1f));Text(p.socksPort.toString(),fontFamily=FontFamily.Monospace)}
                Row(Modifier.fillMaxWidth().heightIn(min=36.dp),verticalAlignment=Alignment.CenterVertically){Text(tr("Service"),Modifier.weight(1f));Text(tr("Unavailable"),color=MaterialTheme.colorScheme.onSurfaceVariant,style=MaterialTheme.typography.labelMedium)}
            }
            Page.Notifications->{Panel {Toggle("Connection notifications",p.notifications){save(p.copy(notifications=it))}};Text(tr("Notification layout"),style=MaterialTheme.typography.titleMedium);NotificationPreview(connection,data.profiles.firstOrNull{it.id==data.selected}?.dnsConfigured==true);VariantNotificationControls()}
            else->Unit
        }
    }
}

@Composable private fun Diagnostics(data:LocalData,connection:ConnectionPresentation,update:(LocalData)->Unit,controls:@Composable ()->Unit) {
    val ctx=LocalContext.current
    val scheme=MaterialTheme.colorScheme
    var tab by remember{mutableStateOf("IMAP")}
    val configured=data.profiles.firstOrNull{it.id==data.selected}?.dnsConfigured==true
    val summary="ITOM 2.0.0-ui9\nUI-only presentation\nIMAP: ${connection.state.name}\nDNS: ${if(configured)connection.dnsState.name else "Not configured"}\nProfiles: ${data.profiles.size}\nRules: ${data.rules.size}\nTrace preference: ${data.prefs.trace}\nRTT: ${connection.rttMs ?: "—"}\nSockets: ${connection.sockets.label}\nNo real network measurements available."
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(bottom=4.dp),verticalArrangement=Arrangement.spacedBy(8.dp)) {
        Panel(compact=true) {Toggle(tr("Logs and tracing"),data.prefs.trace){update(data.copy(prefs=data.prefs.copy(trace=it)))}}
        Panel(compact=true) {
            Text(tr("Latency"),fontSize=18.sp)
            Row(Modifier.fillMaxWidth(),horizontalArrangement=Arrangement.spacedBy(10.dp)) {
                Column(Modifier.weight(1f)){Text(tr("Exit RTT"),style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant);Text(connection.rttMs?.let{"$it ms"} ?: "—",fontFamily=FontFamily.Monospace)}
                Column(Modifier.weight(1f)){Text(tr("Ingress RTT"),style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant);Text(connection.ingressRttMs?.let{"$it ms"} ?: "—",fontFamily=FontFamily.Monospace)}
            }
            if(configured) Column{Text(tr("DNS exchange RTT"),style=MaterialTheme.typography.labelMedium,color=scheme.onSurfaceVariant);Text(connection.dnsRttMs?.let{"$it ms"} ?: "—",fontFamily=FontFamily.Monospace)}
        }
        FlowActions { listOf("IMAP","DNS").forEach{v->FilterChip(selected=tab==v,onClick={tab=v},label={Text(v)},enabled=v=="IMAP"||configured,shape=RoundedCornerShape(14.dp))} }
        if(tab=="IMAP"||!configured) {
            Panel(compact=true){Text("IMAP sockets",fontWeight=FontWeight.Medium);Text(connection.sockets.label,fontFamily=FontFamily.Monospace,fontSize=22.sp,color=healthColor(connection.sockets.health));Text(tr("Connected / allocated / profile total"),style=MaterialTheme.typography.bodySmall,color=scheme.onSurfaceVariant)}
        } else Panel(compact=true) {Text("DNS");Text(StateLabel(connection.dnsState),color=scheme.onSurfaceVariant)}
        Panel(compact=true) {Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically){Text(tr("Capacity estimate"),Modifier.weight(1f),fontWeight=FontWeight.Medium);Text(connection.capacityMbps?.let{"%.0f Mbps".format(Locale.ROOT,it)} ?: tr("Unknown"),color=scheme.onSurfaceVariant)}}
        Button(onClick={ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT,summary),"ITOM"))},modifier=Modifier.fillMaxWidth().heightIn(min=48.dp),shape=RoundedCornerShape(16.dp)){Text(tr("Export diagnostics"))}
        FeedbackButton(label=tr("Copy summary"),feedbackLabel={tr(it)},outlined=true,action={
            runCatching {(ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("ITOM",summary));ActionFeedback.Copied}.getOrElse{ActionFeedback.CopyFailed}
        })
        controls()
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

@Composable private fun NotificationPreview(connection:ConnectionPresentation,dnsConfigured:Boolean) {
    val scheme=MaterialTheme.colorScheme
    Panel(compact=true) {
        Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically) {
            Text("ITOM",Modifier.weight(1f),fontWeight=FontWeight.Medium)
            Text(tr(connection.condition.label),color=healthColor(conditionHealth(connection.condition)),style=MaterialTheme.typography.labelMedium)
        }
        notificationLines(connection,dnsConfigured).forEach { line ->
            Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(4.dp)) {
                Text(line.transport,Modifier.weight(.8f),style=MaterialTheme.typography.labelSmall)
                Text(line.down,Modifier.weight(1.3f),style=MaterialTheme.typography.labelSmall,maxLines=1)
                Text(line.up,Modifier.weight(1.3f),style=MaterialTheme.typography.labelSmall,maxLines=1)
                Text(line.rtt,Modifier.weight(.8f),color=healthColor(line.health),style=MaterialTheme.typography.labelSmall,maxLines=1)
            }
        }
        if(connection.state==LinkState.Idle)Text("Layout preview",color=scheme.onSurfaceVariant,style=MaterialTheme.typography.labelSmall)
    }
}
