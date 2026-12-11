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
import androidx.compose.animation.*
import androidx.compose.animation.core.*
import androidx.compose.foundation.border
import androidx.compose.foundation.selection.selectable
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.lerp
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.List
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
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
import kotlinx.coroutines.delay
import java.util.UUID
import java.util.Locale
import kotlin.math.sin
import kotlin.math.cos

class MainActivity : ComponentActivity() {
    private var foreground by mutableStateOf(false)
    override fun onStart() { super.onStart(); foreground = true }
    override fun onStop() { foreground = false; super.onStop() }
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val store = Store(this)
        setContent { PreviewApp(store,foreground) }
    }
}

private val Mint = Color(0xFF35D995)
private val Blue = Color(0xFF76D8BA)
private val Dark = darkColorScheme(primary = Mint, onPrimary = Color(0xFF06251C), secondary = Blue,
    background = Color(0xFF090D10), surface = Color(0xFF151B1E), surfaceContainer = Color(0xFF171E21),
    surfaceVariant = Color(0xFF20292B), onSurface = Color(0xFFE6EDF3), onSurfaceVariant = Color(0xFFB2BDCA), error = Color(0xFFFF9DA7))
private val Light = lightColorScheme(primary = Color(0xFF146B51), secondary = Color(0xFF235F98),
    background = Color(0xFFF2F5F8), surface = Color.White, surfaceContainer = Color(0xFFE5EBF1), surfaceVariant = Color(0xFFDCE4EB), onSurface = Color(0xFF17212B))

private val LocalRussian = compositionLocalOf { false }
private val ru = mapOf(
    "Home" to "Главная", "Profiles" to "Профили", "Rules" to "Правила", "Settings" to "Настройки",
    "Diagnostics" to "Диагностика", "UI preview • no network connection" to "Демонстрация интерфейса • без подключения",
    "Active profile" to "Активный профиль", "Disconnected" to "Отключено", "Connecting" to "Подключение", "Connected (demo)" to "Подключено (демо)", "Failed (demo)" to "Ошибка (демо)",
    "Connect" to "Подключить", "Disconnect" to "Отключить", "Cancel" to "Отмена", "Download" to "Загрузка", "Upload" to "Отдача", "Latency" to "Задержка", "Network activity" to "Активность сети",
    "No profile selected" to "Профиль не выбран", "New profile" to "Новый профиль", "Import from clipboard" to "Импорт из буфера", "Name" to "Название", "Server label" to "Название сервера",
    "Save" to "Сохранить", "Edit" to "Изменить", "Delete" to "Удалить", "Duplicate" to "Дублировать", "Select" to "Выбрать", "Selected" to "Выбран",
    "Default policy" to "Политика по умолчанию", "Destination rules" to "Правила назначения", "New rule" to "Новое правило", "App policies" to "Правила приложений", "Search apps" to "Поиск приложений",
    "Appearance" to "Оформление", "Theme" to "Тема", "Language" to "Язык", "Animations" to "Анимации", "Connection" to "Подключение", "Auto-connect preference" to "Автоподключение",
    "Allow UDP preference" to "Разрешить UDP", "Trace logging preference" to "Трассировка", "About" to "О приложении", "Copy summary" to "Копировать сводку", "Share summary" to "Поделиться сводкой", "Simulate failure" to "Симулировать ошибку", "Reset preview" to "Сбросить демо",
    "No destination rules" to "Нет правил назначения", "No profiles" to "Нет профилей", "Back" to "Назад", "System" to "Системная", "Dark" to "Тёмная", "Light" to "Светлая",
    "Destination" to "Назначение", "Domain" to "Домен", "Port" to "Порт", "CIDR" to "CIDR", "Type" to "Тип", "Policy" to "Политика", "Remove override" to "Сбросить правило",
    "Account health" to "Состояние аккаунтов", "Demo statistics" to "Демонстрационные данные", "Capacity estimate" to "Оценка пропускной способности", "Unknown" to "Неизвестно"
)
@Composable private fun tr(s: String): String = if (LocalRussian.current) ru[s] ?: s else s

private enum class Page(val label: String) { Home("Home"), Profiles("Profiles"), Rules("Rules"), Settings("Settings"), Networks("VPN networks"), Dns("DNS"), Socks("SOCKS5"), Notifications("Notifications"), Appearance("Appearance"), Diagnostics("Diagnostics"), About("About") }
@Composable private fun PreviewApp(store: Store, foreground: Boolean) {
    var data by remember { mutableStateOf(store.read()) }
    var page by remember { mutableStateOf(Page.Home) }
    var state by remember { mutableStateOf(LinkState.Idle) }
    var dnsState by remember { mutableStateOf(LinkState.Idle) }
    var tick by remember { mutableIntStateOf(0) }
    val dark = when(data.prefs.theme) { "Dark" -> true; "Light" -> false; else -> isSystemInDarkTheme() }
    val russian = data.prefs.language == "Русский" || (data.prefs.language == "System" && androidx.compose.ui.platform.LocalLocale.current.platformLocale.language == "ru")
    val profile = data.profiles.firstOrNull { it.id == data.selected }
    val dnsConfigured = profile?.dnsConfigured == true
    val update: (LocalData) -> Unit = { data = it; store.write(it) }
    fun stop() { state = LinkState.Stopping; dnsState = LinkState.Stopping }
    fun toggle() {
        when(state) {
            LinkState.Connected, LinkState.Starting -> stop()
            LinkState.Idle, LinkState.Failed -> if(profile != null) { state = LinkState.Starting; dnsState = if(dnsConfigured) LinkState.Starting else LinkState.Idle }
            LinkState.Stopping -> Unit
        }
    }
    LaunchedEffect(state) {
        when(state) {
            LinkState.Starting -> { delay(if(data.prefs.motion) 1800 else 250); state = LinkState.Connected }
            LinkState.Stopping -> { delay(if(data.prefs.motion) 900 else 100); state = LinkState.Idle; dnsState = LinkState.Idle; tick = 0 }
            LinkState.Connected -> { tick = 0 }
            else -> Unit
        }
    }
    LaunchedEffect(state, foreground) {
        if(state == LinkState.Connected && foreground) while(true) { delay(1000); tick++ }
    }
    LaunchedEffect(dnsState, dnsConfigured) {
        if(!dnsConfigured) dnsState = LinkState.Idle
        else if(dnsState == LinkState.Starting) { delay(if(data.prefs.motion) 2500 else 350); dnsState = LinkState.Connected }
    }
    val tabs = listOf(Page.Home,Page.Profiles,Page.Rules,Page.Settings)
    val selectedTab = if(page in tabs) page else Page.Settings
    BackHandler(page != Page.Home) { page = if(page in tabs) Page.Home else Page.Settings }
    CompositionLocalProvider(LocalRussian provides russian) {
        MaterialTheme(colorScheme = if (dark) Dark else Light) {
            Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
                SpaceBackdrop(dark)
                Scaffold(containerColor = Color.Transparent, bottomBar = {
                    GlassNavigation(tabs, selectedTab, data.prefs.motion && foreground) { page = it }
                }) { padding ->
                    AnimatedContent(targetState=page, modifier=Modifier.fillMaxSize().padding(padding),
                        transitionSpec={
                            if(!data.prefs.motion || !foreground) EnterTransition.None togetherWith ExitTransition.None
                            else {
                                val direction=if(targetState.ordinal>=initialState.ordinal) 1 else -1
                                (slideInHorizontally(tween(280)) { it/9*direction } + fadeIn(tween(230))) togetherWith
                                    (slideOutHorizontally(tween(230)) { -it/12*direction } + fadeOut(tween(170)))
                            }
                        },label="screen") { screen ->
                        Column(Modifier.fillMaxSize().padding(horizontal = 18.dp)) {
                            Row(Modifier.fillMaxWidth().padding(top=10.dp,bottom=12.dp),verticalAlignment=Alignment.CenterVertically) {
                                if(screen !in tabs) IconButton(onClick={page=Page.Settings}) { Text("‹",fontSize=34.sp,color=MaterialTheme.colorScheme.primary) }
                                Text(if(screen==Page.Home) "ITOM" else tr(screen.label),fontSize=30.sp,fontWeight=FontWeight.Normal,modifier=Modifier.weight(1f))
                                if(screen==Page.Home) TextButton(onClick={page=Page.Profiles}){Text(profile?.name ?: tr("Profiles"),maxLines=1,overflow=TextOverflow.Ellipsis)}
                            }
                            when(screen) {
                                Page.Home -> Home(data,state,dnsState,tick,foreground,{toggle()},{page=Page.Diagnostics})
                                Page.Profiles -> Profiles(data,{ next -> if(next.selected!=data.selected || next.profiles.firstOrNull{it.id==next.selected}!=profile) { state=LinkState.Idle;dnsState=LinkState.Idle;tick=0 }; update(next) })
                                Page.Rules -> Rules(data,update)
                                Page.Settings -> SettingsIndex { page=it }
                                Page.Diagnostics -> Diagnostics(data,state,dnsState,tick,update,{state=LinkState.Failed; if(dnsConfigured) dnsState=LinkState.Failed},{stop()})
                                else -> SettingsDetail(screen,data,update,{state=LinkState.Idle;dnsState=LinkState.Idle;tick=0;update(LocalData());page=Page.Home})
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
                    Icon(when(p){Page.Home->Icons.Default.Home;Page.Profiles->Icons.Default.Favorite;Page.Rules->Icons.AutoMirrored.Filled.List;else->Icons.Default.Settings},contentDescription=null,tint=color,modifier=Modifier.size(24.dp))
                    Text(tr(p.label),fontSize=11.sp,color=color,maxLines=1)
                }
            }
        }
    }
}

@Composable private fun Section(name: String) {
    Text(tr(name),Modifier.padding(top=10.dp,bottom=3.dp),style=MaterialTheme.typography.titleMedium,fontWeight=FontWeight.SemiBold)
}
@Composable private fun Panel(content: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth(),shape=RoundedCornerShape(24.dp),border=androidx.compose.foundation.BorderStroke(1.dp,MaterialTheme.colorScheme.onSurface.copy(alpha=.18f)),colors=CardDefaults.cardColors(containerColor=MaterialTheme.colorScheme.surface.copy(alpha=.91f))) {
        Column(Modifier.padding(16.dp),verticalArrangement=Arrangement.spacedBy(8.dp),content=content)
    }
}
@Composable private fun ScrollPage(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(bottom=18.dp),verticalArrangement=Arrangement.spacedBy(12.dp),content=content)
}
@Composable private fun StateLabel(state: LinkState) = tr(when(state) {LinkState.Idle->"Disconnected";LinkState.Starting->"Connecting";LinkState.Connected->"Connected (demo)";LinkState.Stopping->"Disconnecting";LinkState.Failed->"Failed (demo)"})
@Composable private fun Home(data: LocalData,state: LinkState,dnsState:LinkState,tick: Int,foreground:Boolean,toggle:()->Unit,diagnostics:()->Unit) {
    val profile=data.profiles.firstOrNull{it.id==data.selected}
    val connected=state==LinkState.Connected
    val accent=when(state){LinkState.Connected->MaterialTheme.colorScheme.primary;LinkState.Failed->MaterialTheme.colorScheme.error;else->MaterialTheme.colorScheme.onSurfaceVariant}
    val metric=demoMetrics(tick)
    val action=tr(if(connected) "Disconnect" else if(state==LinkState.Starting) "Cancel" else "Connect")
    val motion=data.prefs.motion && foreground
    ScrollPage {
        Box(Modifier.fillMaxWidth().height(300.dp),contentAlignment=Alignment.Center) {
            OrbitScene(state,dnsState,profile?.dnsConfigured==true,motion,Modifier.fillMaxWidth().height(300.dp)
                .semantics{contentDescription=action}.clickable(enabled=profile!=null && state!=LinkState.Stopping,role=Role.Button,onClick=toggle))
        }
        Column(Modifier.fillMaxWidth(),horizontalAlignment=Alignment.CenterHorizontally) {
            AnimatedContent(targetState=state,transitionSpec={if(motion) fadeIn(tween(220)) togetherWith fadeOut(tween(160)) else EnterTransition.None togetherWith ExitTransition.None},label="status") { s ->
                Text(StateLabel(s),color=accent,fontWeight=FontWeight.Normal,fontSize=26.sp)
            }
            Text(when(state){LinkState.Connected->"%02d:%02d:%02d".format(Locale.ROOT,tick/3600,tick/60%60,tick%60);LinkState.Starting->"Tap to cancel";LinkState.Stopping->"Closing demo";LinkState.Failed->"Tap to retry";else->if(profile!=null)"Tap to connect" else tr("No profile selected")},color=MaterialTheme.colorScheme.onSurfaceVariant,style=MaterialTheme.typography.bodySmall)
            Text("UI preview · simulated connection",color=MaterialTheme.colorScheme.onSurfaceVariant,style=MaterialTheme.typography.labelSmall)
        }
        Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically) {
            Text("Traffic",Modifier.weight(1f),color=MaterialTheme.colorScheme.onSurfaceVariant)
            Text(if(connected)"DEMO" else "IDLE",style=MaterialTheme.typography.labelMedium,color=accent)
        }
        Row(horizontalArrangement=Arrangement.spacedBy(10.dp)) {
            Metric("↓  "+tr("Download"),if(connected)metric.down else 0.0,connected,tick,motion,Modifier.weight(1f))
            Metric("↑  "+tr("Upload"),if(connected)metric.up else 0.0,connected,tick+3,motion,Modifier.weight(1f))
        }
        Panel {
            Row(Modifier.fillMaxWidth().clickable(onClick=diagnostics,role=Role.Button),horizontalArrangement=Arrangement.SpaceBetween,verticalAlignment=Alignment.CenterVertically) {
                Column(Modifier.weight(1f),horizontalAlignment=Alignment.CenterHorizontally){Text("RTT",style=MaterialTheme.typography.labelMedium);Text(if(connected)"${metric.latency} ms" else "—",fontFamily=FontFamily.Monospace)}
                Column(Modifier.weight(1f),horizontalAlignment=Alignment.CenterHorizontally){Text("TCP streams",style=MaterialTheme.typography.labelMedium);Text(if(connected)"24" else "0",fontFamily=FontFamily.Monospace)}
                Column(Modifier.weight(1f),horizontalAlignment=Alignment.CenterHorizontally){Text("IMAP sockets",style=MaterialTheme.typography.labelMedium);Text(if(connected)"8 / 8" else "0 / —",fontFamily=FontFamily.Monospace)}
            }
        }
    }
}
@Composable private fun Metric(name:String,value:Double,active:Boolean,tick:Int,motion:Boolean,modifier:Modifier=Modifier) {
    val v by animateFloatAsState(value.toFloat(),animationSpec=if(motion)tween(450) else snap(),label="rate")
    Card(modifier,shape=RoundedCornerShape(24.dp),border=androidx.compose.foundation.BorderStroke(1.dp,MaterialTheme.colorScheme.onSurface.copy(alpha=.18f)),colors=CardDefaults.cardColors(containerColor=MaterialTheme.colorScheme.surface.copy(alpha=.92f))) {
        Column(Modifier.padding(14.dp),verticalArrangement=Arrangement.spacedBy(8.dp)){
            Text(name,style=MaterialTheme.typography.labelMedium)
            Row(verticalAlignment=Alignment.Bottom){Text(if(active)"%.1f".format(Locale.ROOT,v) else "0",fontFamily=FontFamily.Monospace,fontSize=27.sp,fontWeight=FontWeight.Normal,maxLines=1,modifier=Modifier.weight(1f));Text(if(active)"Mbps" else "kbps",style=MaterialTheme.typography.labelSmall)}
            val tint=MaterialTheme.colorScheme.primary
            val neutral=MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha=.25f)
            Canvas(Modifier.fillMaxWidth().height(22.dp)) {
                if(!active)drawLine(neutral,Offset(0f,size.height*.8f),Offset(size.width,size.height*.8f),1.dp.toPx())
                else for(i in 0 until 22) {
                    fun pt(j:Int)=Offset(size.width*j/22,size.height*(.5f+.20f*sin((j+tick)*.71f)+.10f*cos(j*1.7f)))
                    drawLine(tint,pt(i),pt(i+1),1.5.dp.toPx(),StrokeCap.Round)
                }
            }
        }
    }
}

@Composable private fun Chart(active:Boolean,tick:Int) {
    val grid=MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha=.22f)
    val green=MaterialTheme.colorScheme.primary
    val blue=MaterialTheme.colorScheme.secondary
    Canvas(Modifier.fillMaxWidth().height(75.dp).semantics{contentDescription="Illustrative traffic chart, no actual measurements"}) {
        repeat(4){val y=size.height*it/3;drawLine(grid,Offset(0f,y),Offset(size.width,y),1.dp.toPx())}
        if(active) {
            for(i in 0 until 29) {
                fun pt(j:Int, phase:Double, offset:Float)=Offset(size.width*j/29,size.height*(offset+(.13*sin(j*.47+tick*.19+phase)+.055*cos(j*1.7+phase)).toFloat()))
                drawLine(blue,pt(i,0.0,.32f),pt(i+1,0.0,.32f),2.dp.toPx(),StrokeCap.Round)
                drawLine(green,pt(i,1.8,.66f),pt(i+1,1.8,.66f),2.dp.toPx(),StrokeCap.Round)
            }
        } else drawLine(grid,Offset(0f,size.height*.9f),Offset(size.width,size.height*.9f),2.dp.toPx())
    }
}
@Composable private fun Profiles(data:LocalData,update:(LocalData)->Unit) {
    var editing by remember { mutableStateOf<Profile?>(null) }
    var deleting by remember { mutableStateOf<Profile?>(null) }
    var message by remember { mutableStateOf("") }
    val ctx=LocalContext.current
    ScrollPage {
        Button(onClick={editing=Profile(UUID.randomUUID().toString(),"","")},modifier=Modifier.fillMaxWidth()){Text(tr("New profile"))}
        OutlinedButton(onClick={
            val raw=(ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).primaryClip?.getItemAt(0)?.coerceToText(ctx)?.toString()?.trim().orEmpty()
            if(raw.startsWith("itom:",ignoreCase=true)&&raw.length<=65536){editing=Profile(UUID.randomUUID().toString(),"Imported profile","Imported server");message="Preview only: link credentials are not decoded or stored."}else message="Clipboard does not contain an ITOM link."
        },modifier=Modifier.fillMaxWidth()){Text(tr("Import from clipboard"))}
        if(message.isNotEmpty()) Text(message,color=MaterialTheme.colorScheme.onSurfaceVariant,style=MaterialTheme.typography.bodySmall)
        if(data.profiles.isEmpty()) Text(tr("No profiles"))
        data.profiles.forEach { p ->
            Panel {
                Row(verticalAlignment=Alignment.CenterVertically) {Column(Modifier.weight(1f)){Text(p.name,fontWeight=FontWeight.SemiBold,fontSize=18.sp);Text(p.endpoint + if(p.dnsConfigured) " · IMAP + DNS" else " · IMAP",style=MaterialTheme.typography.bodySmall)};RadioButton(selected=p.id==data.selected,onClick={update(data.select(p.id))},modifier=Modifier.semantics{contentDescription="Select ${p.name}"})}
                FlowActions {
                    TextButton(onClick={editing=p}){Text(tr("Edit"))}
                    TextButton(onClick={update(data.copy(profiles=data.profiles+p.copy(id=UUID.randomUUID().toString(),name=(p.name+" copy").take(64))))}){Text(tr("Duplicate"))}
                    TextButton(onClick={deleting=p}){Text(tr("Delete"),color=MaterialTheme.colorScheme.error)}
                }
            }
        }
    }
    editing?.let { p ->
        var name by remember(p.id){mutableStateOf(p.name)}
        var endpoint by remember(p.id){mutableStateOf(p.endpoint)}
        var dns by remember(p.id){mutableStateOf(p.dnsConfigured)}
        AlertDialog(onDismissRequest={editing=null},title={Text(tr(if(data.profiles.any{it.id==p.id}) "Edit" else "New profile"))},text={
            Column(verticalArrangement=Arrangement.spacedBy(10.dp)){
                OutlinedTextField(name,{name=it.take(64)},label={Text(tr("Name"))},singleLine=true)
                OutlinedTextField(endpoint,{endpoint=it.take(120)},label={Text(tr("Server label"))},singleLine=true)
                Toggle("DNS configured (demo)",dns){dns=it}
            }
        },confirmButton={TextButton(enabled=validName(name)&&endpoint.isNotBlank(),onClick={
            val next=p.copy(name=name.trim(),endpoint=endpoint.trim(),dnsConfigured=dns)
            val items=if(data.profiles.any{it.id==p.id}) data.profiles.map{if(it.id==p.id)next else it} else data.profiles+next
            update(data.copy(profiles=items,selected=data.selected.ifEmpty{p.id}));editing=null
        }){Text(tr("Save"))}},dismissButton={TextButton(onClick={editing=null}){Text(tr("Cancel"))}})
    }
    deleting?.let{p->AlertDialog(onDismissRequest={deleting=null},title={Text(tr("Delete"))},text={Text(p.name)},confirmButton={TextButton(onClick={update(data.remove(p.id));deleting=null}){Text(tr("Delete"))}},dismissButton={TextButton(onClick={deleting=null}){Text(tr("Cancel"))}})}
}
@OptIn(ExperimentalLayoutApi::class)
@Composable private fun FlowActions(content:@Composable FlowRowScope.()->Unit){FlowRow(horizontalArrangement=Arrangement.spacedBy(4.dp),content=content)}
@Composable private fun PolicyChoice(policy:Policy,choose:(Policy)->Unit) {
    FlowActions { Policy.entries.forEach { p->FilterChip(selected=p==policy,onClick={choose(p)},label={Text(p.name)}) } }
}
@Composable private fun Rules(data:LocalData,update:(LocalData)->Unit) {
    var editing by remember{mutableStateOf<Rule?>(null)}
    var search by remember{mutableStateOf("")}
    var showApps by remember{mutableStateOf(false)}
    val ctx=LocalContext.current
    val applications=remember(showApps){if(!showApps) emptyList() else ctx.packageManager.queryIntentActivities(Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER),0).map { it.activityInfo.packageName to it.loadLabel(ctx.packageManager).toString() }.distinctBy{it.first}.sortedBy{it.second.lowercase()}}
    ScrollPage {
        val p=data.prefs
        Panel {Text("Direct",fontWeight=FontWeight.SemiBold);Toggle("Russian sites",p.directSites){update(data.copy(prefs=p.copy(directSites=it)))};Toggle("Russian IP addresses",p.directIPs){update(data.copy(prefs=p.copy(directIPs=it)))};Toggle("Russian applications",p.directApps){update(data.copy(prefs=p.copy(directApps=it)))}}
        Panel {Text("Blocking",fontWeight=FontWeight.SemiBold);Toggle("Ads and trackers",p.blockAds){update(data.copy(prefs=p.copy(blockAds=it)))};Toggle("Malicious sites",p.blockThreats){update(data.copy(prefs=p.copy(blockThreats=it)))}}
        Panel {Text(tr("Default policy"),fontWeight=FontWeight.SemiBold);PolicyChoice(data.defaultPolicy){update(data.copy(defaultPolicy=it))}}
        Section("Destination rules")
        Text("Local preview",style=MaterialTheme.typography.labelSmall,color=MaterialTheme.colorScheme.onSurfaceVariant)
        Button(onClick={editing=Rule(UUID.randomUUID().toString(),"Domain","",Policy.VPN)},modifier=Modifier.fillMaxWidth()){Text(tr("New rule"))}
        if(data.rules.isEmpty()) Text(tr("No destination rules"))
        data.rules.forEachIndexed { index,r->
            Panel{
                Text("${index+1}  /  ${tr(r.kind)}",style=MaterialTheme.typography.labelMedium)
                Text(r.value,fontWeight=FontWeight.SemiBold)
                PolicyChoice(r.policy){p->update(data.copy(rules=data.rules.map{if(it.id==r.id)it.copy(policy=p)else it}))}
                FlowActions{
                    TextButton(enabled=index>0,onClick={update(data.moveRule(index,-1))}){Text("↑")}
                    TextButton(enabled=index<data.rules.lastIndex,onClick={update(data.moveRule(index,1))}){Text("↓")}
                    TextButton(onClick={editing=r}){Text(tr("Edit"))}
                    TextButton(onClick={update(data.copy(rules=data.rules.filterNot{it.id==r.id}))}){Text(tr("Delete"))}
                }
            }
        }
        Panel{
            Row(verticalAlignment=Alignment.CenterVertically){Text(tr("App policies"),Modifier.weight(1f),fontWeight=FontWeight.SemiBold);Switch(checked=showApps,onCheckedChange={showApps=it})}
            if(showApps){OutlinedTextField(search,{search=it},label={Text(tr("Search apps"))},modifier=Modifier.fillMaxWidth(),singleLine=true)
                applications.filter{it.second.contains(search,true)||it.first.contains(search,true)}.forEach{(pkg,name)->
                    HorizontalDivider()
                    Text(name,fontWeight=FontWeight.Medium)
                    Text(pkg,style=MaterialTheme.typography.labelSmall)
                    PolicyChoice(data.apps[pkg]?:data.defaultPolicy){update(data.copy(apps=data.apps+(pkg to it)))}
                    if(pkg in data.apps) TextButton(onClick={update(data.copy(apps=data.apps-pkg))}){Text(tr("Remove override"))}
                }
            }
        }
    }
    editing?.let{r->
        var kind by remember(r.id){mutableStateOf(r.kind)}
        var value by remember(r.id){mutableStateOf(r.value)}
        var policy by remember(r.id){mutableStateOf(r.policy)}
        AlertDialog(onDismissRequest={editing=null},title={Text(tr("Destination"))},text={
            Column(verticalArrangement=Arrangement.spacedBy(8.dp)){
                FlowActions{listOf("Domain","CIDR","Port").forEach{k->FilterChip(selected=kind==k,onClick={kind=k},label={Text(tr(k))})}}
                OutlinedTextField(value,{value=it.take(253)},label={Text(tr("Destination"))},singleLine=true,isError=value.isNotEmpty()&&!validRule(kind,value))
                PolicyChoice(policy){policy=it}
            }
        },confirmButton={TextButton(enabled=validRule(kind,value),onClick={
            val next=r.copy(kind=kind,value=value.trim(),policy=policy)
            update(data.copy(rules=if(data.rules.any{it.id==r.id}) data.rules.map{if(it.id==r.id)next else it} else data.rules+next));editing=null
        }){Text(tr("Save"))}},dismissButton={TextButton(onClick={editing=null}){Text(tr("Cancel"))}})
    }
}
@Composable private fun Toggle(label:String,checked:Boolean,change:(Boolean)->Unit) {
    Row(Modifier.fillMaxWidth().heightIn(min=48.dp),verticalAlignment=Alignment.CenterVertically){Text(tr(label),Modifier.weight(1f));Switch(checked,onCheckedChange=change,modifier=Modifier.semantics{contentDescription=label})}
}
@Composable private fun Choice(label:String,current:String,values:List<String>,change:(String)->Unit) {
    Text(tr(label),style=MaterialTheme.typography.labelMedium)
    FlowActions { values.forEach{v->FilterChip(selected=v==current,onClick={change(v)},label={Text(tr(v))})} }
}
@Composable private fun SettingsIndex(open:(Page)->Unit) {
    ScrollPage {
        val items=listOf(
            Triple(Page.Networks,"Wi-Fi and mobile",Icons.Default.Settings),
            Triple(Page.Dns,"Resolvers and fallback · preview",Icons.Default.Settings),
            Triple(Page.Socks,"Local proxy preferences",Icons.Default.Settings),
            Triple(Page.Notifications,"Display preferences",Icons.Default.Notifications),
            Triple(Page.Diagnostics,"Metrics and trace export",Icons.AutoMirrored.Filled.List),
            Triple(Page.Appearance,"Theme, language and motion",Icons.Default.Favorite),
            Triple(Page.About,"ITOM 2.0 · UI preview",Icons.Default.Info))
        items.forEach{(page,subtitle,icon)->
            val scheme=MaterialTheme.colorScheme
            Card(onClick={open(page)},modifier=Modifier.fillMaxWidth(),shape=RoundedCornerShape(24.dp),
                border=androidx.compose.foundation.BorderStroke(1.dp,scheme.onSurface.copy(alpha=.18f)),
                colors=CardDefaults.cardColors(containerColor=scheme.surface.copy(alpha=.92f))) {
                Row(Modifier.padding(14.dp).heightIn(min=54.dp),verticalAlignment=Alignment.CenterVertically,horizontalArrangement=Arrangement.spacedBy(12.dp)){
                    Box(Modifier.size(46.dp).clip(CircleShape).background(scheme.primary.copy(alpha=.12f)).border(1.dp,scheme.primary.copy(alpha=.3f),CircleShape),contentAlignment=Alignment.Center){Icon(icon,contentDescription=null,tint=scheme.primary)}
                    Column(Modifier.weight(1f)){Text(tr(page.label),fontSize=18.sp);Text(subtitle,style=MaterialTheme.typography.bodySmall,color=scheme.onSurfaceVariant)}
                    Text("›",fontSize=26.sp,color=scheme.onSurfaceVariant)
                }
            }
        }
    }
}
@Composable private fun SettingsDetail(screen:Page,data:LocalData,update:(LocalData)->Unit,reset:()->Unit) {
    val p=data.prefs
    var confirm by remember{mutableStateOf(false)}
    fun save(next:Preferences)=update(data.copy(prefs=next))
    ScrollPage {
        when(screen){
            Page.Networks->Panel {
                Toggle("Wi-Fi",p.wifi){if(it||p.mobile)save(p.copy(wifi=it))}
                Toggle("Mobile",p.mobile){if(it||p.wifi)save(p.copy(mobile=it))}
                Text("At least one network type must remain selected.",style=MaterialTheme.typography.bodySmall)
                Toggle("Auto-connect preference",p.autoConnect){save(p.copy(autoConnect=it))}
                Toggle("Allow UDP preference",p.udp){save(p.copy(udp=it))}
            }
            Page.Dns->Panel {
                val profile=data.profiles.firstOrNull{it.id==data.selected}
                Text(if(profile?.dnsConfigured==true)"Configured in demo profile" else "Not configured",fontSize=19.sp)
                Text("DNS transport is not installed.",style=MaterialTheme.typography.bodySmall)
                Text("Change the DNS preview capability in Profiles.",style=MaterialTheme.typography.bodySmall)
            }
            Page.Socks->Panel {
                Toggle("SOCKS5 preference",p.socks){save(p.copy(socks=it))}
                Text("Local port",style=MaterialTheme.typography.labelMedium)
                Text(p.socksPort.toString(),fontFamily=FontFamily.Monospace)
                Text("No proxy service is running in this preview.",style=MaterialTheme.typography.bodySmall)
            }
            Page.Notifications->Panel {Toggle("Connection notifications",p.notifications){save(p.copy(notifications=it))}}
            Page.Appearance->Panel {Choice("Theme",p.theme,listOf("System","Dark","Light")){save(p.copy(theme=it))}
                Choice("Language",p.language,listOf("System","English","Русский")){save(p.copy(language=it))}
                Toggle("Animations",p.motion){save(p.copy(motion=it))}
            }
            else->{
                Panel{Text("ITOM 2.0.0-ui2",fontSize=20.sp);Text("Stage I · standalone UI prototype");Text("No VPN service or real transport. Metrics and connection states are simulated.",style=MaterialTheme.typography.bodySmall)}
                TextButton(onClick={confirm=true},modifier=Modifier.fillMaxWidth()){Text(tr("Reset preview"),color=MaterialTheme.colorScheme.error)}
            }
        }
    }
    if(confirm) AlertDialog(onDismissRequest={confirm=false},title={Text(tr("Reset preview"))},text={Text("Delete local profiles, rules and preferences?")},confirmButton={TextButton(onClick={confirm=false;reset()}){Text(tr("Reset preview"))}},dismissButton={TextButton(onClick={confirm=false}){Text(tr("Cancel"))}})
}

@Composable private fun Diagnostics(data:LocalData,state:LinkState,dnsState:LinkState,tick:Int,update:(LocalData)->Unit,fail:()->Unit,reset:()->Unit) {
    val ctx=LocalContext.current
    var tab by remember{mutableStateOf("IMAP")}
    val configured=data.profiles.firstOrNull{it.id==data.selected}?.dnsConfigured==true
    val active=state==LinkState.Connected
    val m=demoMetrics(tick)
    val summary="ITOM 2.0.0-ui2\nUI preview only; no real connection\nIMAP: ${state.name}\nDNS: ${if(configured)dnsState.name else "Not configured"}\nProfiles: ${data.profiles.size}\nRules: ${data.rules.size}\nTrace preference: ${data.prefs.trace}\nNo real network measurements or credentials."
    ScrollPage {
        Panel {Toggle("Logs and tracing",data.prefs.trace){update(data.copy(prefs=data.prefs.copy(trace=it)))}}
        Text(StateLabel(state),color=MaterialTheme.colorScheme.onSurfaceVariant,style=MaterialTheme.typography.labelMedium)
        Panel {
            Text("Live latency",fontSize=20.sp)
            Row(Modifier.fillMaxWidth()) {
                Column(Modifier.weight(1f)){Text("Exit RTT",style=MaterialTheme.typography.labelMedium);Text(if(active)"${m.latency} ms" else "—",fontFamily=FontFamily.Monospace)}
                Column(Modifier.weight(1f)){Text("DNS exchange RTT",style=MaterialTheme.typography.labelMedium);Text(if(configured&&dnsState==LinkState.Connected)"42 ms" else "—",fontFamily=FontFamily.Monospace)}
            }
            Text("Ingress RTT",style=MaterialTheme.typography.labelMedium);Text(if(active)"${m.latency/2} ms" else "—",fontFamily=FontFamily.Monospace)
        }
        FlowActions { listOf("IMAP","DNS").forEach{v->FilterChip(selected=tab==v,onClick={tab=v},label={Text(v)},enabled=v=="IMAP"||configured)} }
        if(tab=="IMAP"||!configured) {
            Panel{Text(tr("Account health"),fontWeight=FontWeight.SemiBold);Text(if(active)"8 demo accounts" else "No account observations");Text(if(active)"RTT min / median / p95 / max: 60 / 83 / 112 / 145 ms" else "RTT —",style=MaterialTheme.typography.bodySmall)}
        } else Panel {Text("DNS · demo");Text(if(dnsState==LinkState.Connected)"Available (simulated)" else StateLabel(dnsState))}
        Panel {Text(tr("Capacity estimate"),fontWeight=FontWeight.SemiBold);Text(tr("Unknown"));if(active) Chart(true,tick)}
        Button(onClick={ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT,summary),"ITOM preview"))},modifier=Modifier.fillMaxWidth().heightIn(min=54.dp),shape=RoundedCornerShape(18.dp)){Text("↓   Export full diagnostics")}
        OutlinedButton(onClick={(ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("ITOM preview",summary))},modifier=Modifier.fillMaxWidth()){Text(tr("Copy summary"))}
        Section("Preview controls")
        OutlinedButton(onClick=fail,modifier=Modifier.fillMaxWidth()){Text(tr("Simulate failure"))}
        TextButton(onClick=reset,modifier=Modifier.fillMaxWidth()){Text("Reset connection")}
    }
}
