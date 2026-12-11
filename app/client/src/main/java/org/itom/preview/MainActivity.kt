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
import androidx.compose.animation.core.animateFloatAsState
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
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val store = Store(this)
        setContent { PreviewApp(store) }
    }
}

private val Mint = Color(0xFF62DBB0)
private val Blue = Color(0xFF81BFF4)
private val Dark = darkColorScheme(primary = Mint, onPrimary = Color(0xFF06251C), secondary = Blue,
    background = Color(0xFF10151C), surface = Color(0xFF1B222C), surfaceContainer = Color(0xFF1B222C),
    surfaceVariant = Color(0xFF27313D), onSurface = Color(0xFFE6EDF3), onSurfaceVariant = Color(0xFFB2BDCA), error = Color(0xFFFF9DA7))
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

private enum class Page(val label: String) { Home("Home"), Profiles("Profiles"), Rules("Rules"), Settings("Settings"), Diagnostics("Diagnostics") }
@Composable private fun PreviewApp(store: Store) {
    var data by remember { mutableStateOf(store.read()) }
    var page by remember { mutableStateOf(Page.Home) }
    var state by remember { mutableStateOf(LinkState.Idle) }
    var tick by remember { mutableIntStateOf(0) }
    val dark = when(data.prefs.theme) { "Dark" -> true; "Light" -> false; else -> isSystemInDarkTheme() }
    val russian = data.prefs.language == "Русский" || (data.prefs.language == "System" && androidx.compose.ui.platform.LocalLocale.current.platformLocale.language == "ru")
    val update: (LocalData) -> Unit = { data = it; store.write(it) }
    LaunchedEffect(state) {
        if (state == LinkState.Starting) { delay(1200); state = LinkState.Connected }
        if (state == LinkState.Connected) { tick = 0; while(true) { delay(1000); tick++ } }
    }
    BackHandler(page != Page.Home) { page = if (page == Page.Diagnostics) Page.Settings else Page.Home }
    CompositionLocalProvider(LocalRussian provides russian) {
        MaterialTheme(colorScheme = if (dark) Dark else Light) {
            Scaffold(containerColor = MaterialTheme.colorScheme.background, bottomBar = {
                NavigationBar(containerColor = MaterialTheme.colorScheme.surface) {
                    listOf(Page.Home,Page.Profiles,Page.Rules,Page.Settings).forEach { p ->
                        NavigationBarItem(selected = page == p || (page == Page.Diagnostics && p == Page.Settings),
                            onClick = { page = p }, icon = { Icon(when(p){ Page.Home -> Icons.Default.Home; Page.Profiles -> Icons.Default.Favorite; Page.Rules -> Icons.Default.List; else -> Icons.Default.Settings }, contentDescription = null) },
                            label = { Text(tr(p.label), maxLines = 1) })
                    }
                }
            }) { padding ->
                Column(Modifier.fillMaxSize().padding(padding).padding(horizontal = 18.dp)) {
                    Row(Modifier.fillMaxWidth().padding(top = 12.dp,bottom = 8.dp),verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(if(page==Page.Home) "ITOM" else tr(page.label),fontSize = 29.sp,fontWeight=FontWeight.Bold)
                            Text("2.0  /  UI1",style=MaterialTheme.typography.labelMedium,color=MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        if(page==Page.Diagnostics) TextButton(onClick={page=Page.Settings}) { Text(tr("Back")) }
                        else IconButton(onClick={page=Page.Diagnostics}) { Icon(Icons.Default.List,contentDescription=tr("Diagnostics")) }
                    }
                    Surface(shape=RoundedCornerShape(12.dp), color=MaterialTheme.colorScheme.surfaceVariant, modifier=Modifier.fillMaxWidth()) {
                        Text(tr("UI preview • no network connection"),Modifier.padding(10.dp),style=MaterialTheme.typography.labelMedium)
                    }
                    Spacer(Modifier.height(8.dp))
                    val stop = { state = LinkState.Idle; tick = 0 }
                    when(page) {
                        Page.Home -> Home(data,state,tick,{ page=Page.Profiles },{ if(state==LinkState.Starting || state==LinkState.Connected) stop() else if(data.profiles.any{it.id==data.selected}) state=LinkState.Starting },{page=Page.Diagnostics})
                        Page.Profiles -> Profiles(data,{ next -> if(next.selected!=data.selected || next.profiles.firstOrNull{it.id==next.selected}!=data.profiles.firstOrNull{it.id==data.selected}) stop(); update(next) })
                        Page.Rules -> Rules(data,update)
                        Page.Settings -> Settings(data,update,{page=Page.Diagnostics},{stop();update(LocalData());page=Page.Home})
                        Page.Diagnostics -> Diagnostics(data,state,tick,{state=LinkState.Failed},{stop()})
                    }
                }
            }
        }
    }
}

@Composable private fun Section(name: String) {
    Text(tr(name),Modifier.padding(top=10.dp,bottom=3.dp),style=MaterialTheme.typography.titleMedium,fontWeight=FontWeight.SemiBold)
}
@Composable private fun Panel(content: @Composable ColumnScope.() -> Unit) {
    Card(Modifier.fillMaxWidth(),shape=RoundedCornerShape(20.dp),colors=CardDefaults.cardColors(containerColor=MaterialTheme.colorScheme.surface)) {
        Column(Modifier.padding(16.dp),verticalArrangement=Arrangement.spacedBy(8.dp),content=content)
    }
}
@Composable private fun ScrollPage(content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(bottom=18.dp),verticalArrangement=Arrangement.spacedBy(12.dp),content=content)
}
@Composable private fun StateLabel(state: LinkState) = tr(when(state) {LinkState.Idle->"Disconnected";LinkState.Starting->"Connecting";LinkState.Connected->"Connected (demo)";LinkState.Failed->"Failed (demo)"})
@Composable private fun Home(data: LocalData,state: LinkState,tick: Int,profiles:()->Unit,toggle:()->Unit,diagnostics:()->Unit) {
    val profile=data.profiles.firstOrNull{it.id==data.selected}
    val connected=state==LinkState.Connected
    val accent=when(state){LinkState.Connected->MaterialTheme.colorScheme.primary;LinkState.Failed->MaterialTheme.colorScheme.error;else->MaterialTheme.colorScheme.onSurfaceVariant}
    val metric=demoMetrics(tick)
    val action=tr(if(connected) "Disconnect" else if(state==LinkState.Starting) "Cancel" else "Connect")
    ScrollPage {
        Panel {
            Text(tr("Active profile"),style=MaterialTheme.typography.labelMedium,color=MaterialTheme.colorScheme.onSurfaceVariant)
            Row(Modifier.fillMaxWidth().clickable(onClick=profiles,role=Role.Button).padding(vertical=6.dp),verticalAlignment=Alignment.CenterVertically) {
                Column(Modifier.weight(1f)){Text(profile?.name ?: tr("No profile selected"),fontWeight=FontWeight.SemiBold);Text(profile?.endpoint ?: "—",style=MaterialTheme.typography.bodySmall,maxLines=1,overflow=TextOverflow.Ellipsis)}
                Text("›",fontSize=28.sp)
            }
        }
        Panel {
            Box(Modifier.fillMaxWidth(),contentAlignment=Alignment.Center) {
                val intensity by animateFloatAsState(if(connected) 1f else .4f, label="orbital")
                val actualIntensity=if(data.prefs.motion) intensity else if(connected) 1f else .4f
                Canvas(Modifier.size(200.dp).semantics{contentDescription=action}.clickable(enabled=profile!=null || state==LinkState.Starting || connected,role=Role.Button,onClick=toggle)) {
                    val r=size.minDimension/2
                    drawCircle(accent.copy(alpha=.12f*actualIntensity),r*.96f,style=Stroke(1.dp.toPx()))
                    drawCircle(accent.copy(alpha=.35f*actualIntensity),r*.84f,style=Stroke(2.dp.toPx()))
                    drawCircle(brush=Brush.radialGradient(listOf(accent.copy(alpha=.13f*actualIntensity),Color.Transparent)),radius=r*.72f)
                    drawCircle(accent,r*.67f,style=Stroke(2.dp.toPx()))
                    if(connected) {drawCircle(accent,3.dp.toPx(),Offset(center.x,center.y-r*.96f));drawCircle(accent,2.dp.toPx(),Offset(center.x+r*.84f,center.y))}
                    val s=r*.27f
                    drawArc(accent, -55f,290f,false,Offset(center.x-s,center.y-s),androidx.compose.ui.geometry.Size(s*2,s*2),style=Stroke(4.dp.toPx(),cap=StrokeCap.Round))
                    drawLine(accent,Offset(center.x,center.y-s*1.35f),Offset(center.x,center.y),strokeWidth=4.dp.toPx(),cap=StrokeCap.Round)
                }
            }
            Text(StateLabel(state),Modifier.align(Alignment.CenterHorizontally),color=accent,fontWeight=FontWeight.SemiBold,fontSize=20.sp)
            Text(if(connected) "%02d:%02d:%02d".format(Locale.ROOT,tick/3600,tick/60%60,tick%60) else "—",Modifier.align(Alignment.CenterHorizontally),fontFamily=FontFamily.Monospace,color=MaterialTheme.colorScheme.onSurfaceVariant)
            Button(onClick=toggle,enabled=profile!=null||connected||state==LinkState.Starting,modifier=Modifier.fillMaxWidth().heightIn(min=48.dp)) {Text(action)}
        }
        Row(horizontalArrangement=Arrangement.spacedBy(10.dp)) {
            Metric(tr("Download"),if(connected) "%.1f".format(Locale.ROOT,metric.down) else "—","Mbps",Modifier.weight(1f))
            Metric(tr("Upload"),if(connected) "%.1f".format(Locale.ROOT,metric.up) else "—","Mbps",Modifier.weight(1f))
        }
        Panel {
            Row(Modifier.fillMaxWidth(),verticalAlignment=Alignment.CenterVertically){Text(tr("Network activity"),Modifier.weight(1f),fontWeight=FontWeight.SemiBold);Text(if(connected) "${metric.latency} ms" else "— ms",fontFamily=FontFamily.Monospace,color=accent)}
            Chart(connected,tick)
            TextButton(onClick=diagnostics,modifier=Modifier.align(Alignment.End)){Text(tr("Diagnostics"))}
        }
    }
}
@Composable private fun Metric(name:String,value:String,unit:String,modifier:Modifier=Modifier) {
    Card(modifier,shape=RoundedCornerShape(20.dp),colors=CardDefaults.cardColors(containerColor=MaterialTheme.colorScheme.surface)) {
        Column(Modifier.padding(14.dp)){Text(name,style=MaterialTheme.typography.labelMedium);Text(value,fontFamily=FontFamily.Monospace,fontSize=25.sp,fontWeight=FontWeight.SemiBold,maxLines=1);Text(unit,style=MaterialTheme.typography.labelSmall)}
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
                Row(verticalAlignment=Alignment.CenterVertically) {Column(Modifier.weight(1f)){Text(p.name,fontWeight=FontWeight.SemiBold,fontSize=18.sp);Text(p.endpoint,style=MaterialTheme.typography.bodySmall)};RadioButton(selected=p.id==data.selected,onClick={update(data.select(p.id))},modifier=Modifier.semantics{contentDescription="Select ${p.name}"})}
                FlowActions {
                    TextButton(onClick={editing=p}){Text(tr("Edit"))}
                    TextButton(onClick={update(data.copy(profiles=data.profiles+Profile(UUID.randomUUID().toString(),(p.name+" copy").take(64),p.endpoint)))}){Text(tr("Duplicate"))}
                    TextButton(onClick={deleting=p}){Text(tr("Delete"),color=MaterialTheme.colorScheme.error)}
                }
            }
        }
    }
    editing?.let { p ->
        var name by remember(p.id){mutableStateOf(p.name)}
        var endpoint by remember(p.id){mutableStateOf(p.endpoint)}
        AlertDialog(onDismissRequest={editing=null},title={Text(tr(if(data.profiles.any{it.id==p.id}) "Edit" else "New profile"))},text={
            Column(verticalArrangement=Arrangement.spacedBy(10.dp)){
                OutlinedTextField(name,{name=it.take(64)},label={Text(tr("Name"))},singleLine=true)
                OutlinedTextField(endpoint,{endpoint=it.take(120)},label={Text(tr("Server label"))},singleLine=true)
                Text("Display labels only. No account credentials or server connection.",style=MaterialTheme.typography.bodySmall)
            }
        },confirmButton={TextButton(enabled=validName(name)&&endpoint.isNotBlank(),onClick={
            val next=p.copy(name=name.trim(),endpoint=endpoint.trim())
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
        Panel {Text(tr("Default policy"),fontWeight=FontWeight.SemiBold);PolicyChoice(data.defaultPolicy){update(data.copy(defaultPolicy=it))}}
        Section("Destination rules")
        Text("Preview of ordered policies. No traffic is routed.",style=MaterialTheme.typography.bodySmall)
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
@Composable private fun Settings(data:LocalData,update:(LocalData)->Unit,diagnostics:()->Unit,reset:()->Unit) {
    val p=data.prefs
    var confirm by remember{mutableStateOf(false)}
    fun save(next:Preferences)=update(data.copy(prefs=next))
    ScrollPage {
        Section("Appearance")
        Panel {Choice("Theme",p.theme,listOf("System","Dark","Light")){save(p.copy(theme=it))}
            Choice("Language",p.language,listOf("System","English","Русский")){save(p.copy(language=it))}
            Toggle("Animations",p.motion){save(p.copy(motion=it))}
        }
        Section("Connection")
        Panel {Text("Saved preferences only; the engine is not installed.",style=MaterialTheme.typography.bodySmall)
            Toggle("Auto-connect preference",p.autoConnect){save(p.copy(autoConnect=it))}
            Toggle("Allow UDP preference",p.udp){save(p.copy(udp=it))}
            Toggle("Trace logging preference",p.trace){save(p.copy(trace=it))}
        }
        OutlinedButton(onClick=diagnostics,modifier=Modifier.fillMaxWidth()){Text(tr("Diagnostics"))}
        Section("About")
        Panel{Text("ITOM 2.0.0-ui1",fontWeight=FontWeight.Bold);Text("Stage I • standalone UI prototype");Text("No VPN service, native library, network permission, or real transport. All connection metrics are simulated.",style=MaterialTheme.typography.bodySmall)}
        TextButton(onClick={confirm=true},modifier=Modifier.fillMaxWidth()){Text(tr("Reset preview"),color=MaterialTheme.colorScheme.error)}
    }
    if(confirm) AlertDialog(onDismissRequest={confirm=false},title={Text(tr("Reset preview"))},text={Text("Delete local profiles, rules and preferences?")},confirmButton={TextButton(onClick={confirm=false;reset()}){Text(tr("Reset preview"))}},dismissButton={TextButton(onClick={confirm=false}){Text(tr("Cancel"))}})
}
@Composable private fun Diagnostics(data:LocalData,state:LinkState,tick:Int,fail:()->Unit,reset:()->Unit) {
    val ctx=LocalContext.current
    var copied by remember{mutableStateOf(false)}
    val active=state==LinkState.Connected
    val m=demoMetrics(tick)
    val summary="ITOM 2.0.0-ui1\nUI preview only; no real connection\nState: ${state.name}\nDemo elapsed: ${if(active)tick else 0}s\nProfiles: ${data.profiles.size}\nRules: ${data.rules.size}\nTrace preference: ${data.prefs.trace}\nNo real network measurements or credentials."
    ScrollPage {
        Panel{Text(StateLabel(state),fontWeight=FontWeight.Bold);Text("Engine: not installed");Text("Carrier availability: unavailable");Text("Restrictions: UI-only preview",style=MaterialTheme.typography.bodySmall)}
        Section("Demo statistics")
        Panel{Text("All values are illustrative",style=MaterialTheme.typography.labelMedium)
            Text("Download   ${if(active)"%.1f Mbps".format(Locale.ROOT,m.down) else "—"}",fontFamily=FontFamily.Monospace)
            Text("Upload     ${if(active)"%.1f Mbps".format(Locale.ROOT,m.up) else "—"}",fontFamily=FontFamily.Monospace)
            Text("Latency    ${if(active)"${m.latency} ms" else "—"}",fontFamily=FontFamily.Monospace)
            Chart(active,tick)
        }
        Panel{Text(tr("Capacity estimate"),fontWeight=FontWeight.SemiBold);Text(tr("Unknown"));Text("No observations • no confidence",style=MaterialTheme.typography.bodySmall)}
        Panel{Text(tr("Account health"),fontWeight=FontWeight.SemiBold);Text("No account observations");Text("RTT min / median / p95 / max: — / — / — / —",style=MaterialTheme.typography.bodySmall)}
        Panel{Text("Trace preference: ${if(data.prefs.trace)"On" else "Off"}");Text("No backend trace is generated.")}
        OutlinedButton(onClick={(ctx.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("ITOM preview",summary));copied=true},modifier=Modifier.fillMaxWidth()){Text(tr("Copy summary"))}
        if(copied) Text("Summary copied",style=MaterialTheme.typography.labelSmall)
        OutlinedButton(onClick={ctx.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT,summary),"ITOM preview"))},modifier=Modifier.fillMaxWidth()){Text(tr("Share summary"))}
        Button(onClick=fail,modifier=Modifier.fillMaxWidth()){Text(tr("Simulate failure"))}
        TextButton(onClick=reset,modifier=Modifier.fillMaxWidth()){Text(tr("Reset preview"))}
    }
}
