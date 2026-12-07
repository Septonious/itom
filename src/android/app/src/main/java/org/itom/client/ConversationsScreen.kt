package org.itom.client

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.OpenableColumns
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.itom.client.backend.ItomVpnService
import org.itom.nativecore.mobile.Messenger
import org.itom.nativecore.mobile.MessengerHost
import org.itom.nativecore.mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.text.DateFormat
import java.util.Date

private const val AttachmentLimit = 32 * 1024 * 1024
internal data class ChatPeer(val id: String, val name: String)
internal data class ChatItem(val id: String, val sender: String, val text: String, val time: Long, val name: String, val mime: String, val size: Int)
private data class ChatPage(val items: List<ChatItem>, val more: Boolean, val next: Long)
private data class ChatFile(val name: String, val mime: String, val bytes: ByteArray)
private data class ChatTransfer(val peer: String, val message: ChatItem)
private data class UploadRequest(val peer: String, val uri: Uri, val caption: String)
private data class SaveRequest(val transfer: ChatTransfer, val uri: Uri)
private fun page(raw: String): ChatPage {
    val root = JSONObject(raw); val rows = root.optJSONArray("messages") ?: JSONArray()
    return ChatPage((0 until rows.length()).map { i -> rows.getJSONObject(i).let {
        ChatItem(it.getString("id"), it.getString("sender"), it.optString("text"), it.getLong("time"), it.optString("name"), it.optString("mime"), it.optInt("size"))
    } }, root.optBoolean("more"), root.optLong("next"))
}
private fun underlying(context: Context): Network? {
    val manager = context.getSystemService(ConnectivityManager::class.java)
    fun usable(network: Network): Boolean = manager.getNetworkCapabilities(network)?.let {
        it.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) && it.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN) && !it.hasTransport(NetworkCapabilities.TRANSPORT_VPN)
    } == true
    return manager.activeNetwork?.takeIf(::usable) ?: manager.allNetworks.filter(::usable).maxByOrNull {
        val caps = manager.getNetworkCapabilities(it)
        (if (caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) == true) 4 else 0) + (if (caps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true) 2 else 0)
    }
}
private fun messengerHost(network: Network) = object : MessengerHost {
    override fun lookup(host: String): String = try { JSONArray(network.getAllByName(host).mapNotNull { it.hostAddress }).toString() } catch (_: Exception) { "[]" }
    override fun protect(fd: Long): Boolean = try {
        if (!ItomVpnService.protectMessengerSocket(fd.toInt())) false else {
            ParcelFileDescriptor.fromFd(fd.toInt()).use { network.bindSocket(it.fileDescriptor) }; true
        }
    } catch (_: Exception) { false }
}
private fun readChatFile(context: Context, uri: Uri): ChatFile {
    val resolver = context.contentResolver
    val name = resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null } ?: "attachment"
    val safeName = name.map { if (it == '/' || it == '\\' || it.isISOControl()) '_' else it }.joinToString("").take(150).ifBlank { "attachment" }
    val data = resolver.openInputStream(uri)?.use { input ->
        val out = ByteArrayOutputStream(); val buffer = ByteArray(64 * 1024)
        while (true) { val n = input.read(buffer); if (n < 0) break; if (out.size() + n > AttachmentLimit) error("limit"); out.write(buffer,0,n) }
        out.toByteArray()
    } ?: error("file")
    require(data.isNotEmpty()); return ChatFile(safeName, resolver.getType(uri) ?: "application/octet-stream", data)
}
private fun imagePreview(bytes: ByteArray): Bitmap? {
    val info = BitmapFactory.Options().apply { inJustDecodeBounds = true }; BitmapFactory.decodeByteArray(bytes,0,bytes.size,info)
    if (info.outWidth <= 0 || info.outHeight <= 0 || info.outWidth > 100_000 || info.outHeight > 100_000) return null
    var sample = 1; while (maxOf(info.outWidth,info.outHeight)/sample > 1600) sample *= 2
    return BitmapFactory.decodeByteArray(bytes,0,bytes.size,BitmapFactory.Options().apply { inSampleSize = sample })
}
private fun chatSize(size: Int) = if (size >= 1024*1024) String.format(java.util.Locale.US,"%.1f MB",size/1048576.0) else "${(size+1023)/1024} KB"

@Composable fun ConversationsScreen(graph: AppGraph, profileId: String?, revision: Long, generation: Long) {
    if (profileId == null) { Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { UiLabel("Select a server profile first.", color = Muted) }; return }
    val context = LocalContext.current; val owner = LocalLifecycleOwner.current
    var foreground by remember(owner) { mutableStateOf(owner.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) }
    var client by remember(profileId,revision) { mutableStateOf<Messenger?>(null) }
    val gate = remember { Mutex() }; val scope = rememberCoroutineScope()
    var peers by remember(profileId,revision) { mutableStateOf(emptyList<ChatPeer>()) }
    var admin by remember(profileId,revision) { mutableStateOf(false) }
    var selected by remember(profileId,revision) { mutableStateOf<String?>(null) }
    var messages by remember(profileId,revision) { mutableStateOf(emptyList<ChatItem>()) }
    var draft by remember(profileId,revision) { mutableStateOf("") }
    var issue by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var online by remember { mutableStateOf(false) }
    var more by remember { mutableStateOf(false) }; var next by remember { mutableLongStateOf(0L) }; var before by remember { mutableLongStateOf(0L) }
    var deletion by remember { mutableStateOf<ChatItem?>(null) }
    var preview by remember { mutableStateOf<ChatItem?>(null) }; var bitmap by remember { mutableStateOf<Bitmap?>(null) }
    var pendingSave by remember(profileId,revision) { mutableStateOf<ChatTransfer?>(null) }; var pendingPick by remember(profileId,revision) { mutableStateOf<String?>(null) }
    var uploadRequest by remember(profileId,revision) { mutableStateOf<UploadRequest?>(null) }; var saveRequest by remember(profileId,revision) { mutableStateOf<SaveRequest?>(null) }
    val latestClient by rememberUpdatedState(client)
    DisposableEffect(owner) {
        val observer = LifecycleEventObserver { _, _ ->
            foreground = owner.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
            if (!foreground) latestClient?.cancel()
        }
        owner.lifecycle.addObserver(observer)
        onDispose { owner.lifecycle.removeObserver(observer); latestClient?.cancel() }
    }
    // No persistent background service: this effect exists only in this page.
    // Going offscreen closes the IMAP socket; returning synchronizes immediately.
    LaunchedEffect(profileId,revision,foreground,generation) {
        if (!foreground) { online = false; client = null; messages = emptyList(); preview = null; bitmap = null; return@LaunchedEffect }
        while (isActive) {
            var opened: Messenger? = null
            try {
                val network = underlying(context) ?: error("network")
                val raw = graph.vault.messengerRuntime(profileId,revision)
                opened = withContext(Dispatchers.IO) { Mobile.newMessenger(raw,File(context.cacheDir,"encrypted-conversations").absolutePath,messengerHost(network)) }
                client = opened
                // Wait for this network to change, then recreate the protected socket factory.
                while (isActive && underlying(context) == network) delay(1000)
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { issue = "Messaging is unavailable. Check your first IMAP account and network." }
            finally {
                opened?.cancel(); if (client === opened) client = null
                withContext(NonCancellable + Dispatchers.IO) { opened?.close() }
                online = false
            }
            delay(2000)
        }
    }
    LaunchedEffect(client) {
        val current = client ?: return@LaunchedEffect
        while (isActive) {
            try {
                val raw = gate.withLock { withContext(Dispatchers.IO) { current.chats() } }
                val value = JSONObject(raw); val list = value.optJSONArray("chats") ?: JSONArray()
                admin = value.optBoolean("admin")
                peers = (0 until list.length()).map { list.getJSONObject(it).let { p -> ChatPeer(p.getString("id"),p.getString("name")) } }
                if (selected !in peers.map { it.id }) { selected = null; messages = emptyList(); before = 0L }
                online = true; issue = null
                delay(30_000)
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { online = false; issue = "Unable to synchronize conversations. Retrying…"; delay(3000) }
        }
    }
    LaunchedEffect(client,selected,before,foreground) {
        val current = client ?: return@LaunchedEffect; val peer = selected
        if (!foreground) return@LaunchedEffect
        if (peer == null) { try { gate.withLock { withContext(Dispatchers.IO) { current.select("") } } } catch (e: CancellationException) { throw e } catch (_: Exception) { }; return@LaunchedEffect }
        while (isActive) {
            try {
                val raw = gate.withLock { withContext(Dispatchers.IO) { current.select(peer); current.sync(before) } }
                val value = page(raw); if (selected == peer) { messages = value.items; more = value.more; next = value.next; online = true; issue = null }
                delay(1000)
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { online = false; issue = "Conversation synchronization failed. Retrying…"; delay(3000) }
        }
    }
    fun action(peer: String?, block: suspend (Messenger) -> Unit) {
        val current = client ?: return; if (peer == null || busy || !foreground) return
        busy = true
        scope.launch {
            try { gate.withLock { if (client !== current || selected != peer || !foreground) error("conversation changed"); withContext(Dispatchers.IO) { current.select(peer) }; block(current) }; issue = null }
            catch (e: CancellationException) { throw e }
            catch (_: Exception) { issue = "The operation could not be confirmed. Refresh before retrying." }
            finally { busy = false }
        }
    }
    val save = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/octet-stream")) { uri ->
        val transfer = pendingSave; pendingSave = null
        if (uri != null && transfer != null) saveRequest = SaveRequest(transfer,uri)
    }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        val peer = pendingPick; pendingPick = null
        if (uri != null && peer != null) uploadRequest = UploadRequest(peer,uri,draft)
    }
    // Android's document picker pauses this activity. Do not lose the result
    // or start a provider operation until the selected chat is open again.
    LaunchedEffect(client,foreground,online,selected,busy,uploadRequest,saveRequest,messages.lastOrNull()?.id) {
        if(client==null||!foreground||!online||busy) return@LaunchedEffect
        val upload=uploadRequest
        if(upload!=null){
            if(selected!=upload.peer){uploadRequest=null;return@LaunchedEffect}
            uploadRequest=null
            action(upload.peer){c-> withContext(Dispatchers.IO){val file=readChatFile(context,upload.uri);try{c.send(upload.caption,file.name,file.mime,file.bytes)}finally{file.bytes.fill(0)}};draft="";before=0L}
        }else{
            val download=saveRequest ?: return@LaunchedEffect
            if(selected!=download.transfer.peer){saveRequest=null;return@LaunchedEffect}
            // Wait for the selected message to be indexed after returning.
            if(messages.none{it.id==download.transfer.message.id}) return@LaunchedEffect
            saveRequest=null
            action(download.transfer.peer){c->withContext(Dispatchers.IO){val bytes=c.attachment(download.transfer.message.id);try{context.contentResolver.openOutputStream(download.uri,"w")?.use{it.write(bytes)}?:error("save")}finally{bytes.fill(0)}}}
        }
    }
    fun choose(peer: String) { if (busy) return; deletion=null;pendingSave=null;pendingPick=null;uploadRequest=null;saveRequest=null; selected = peer; messages = emptyList(); draft = ""; before = 0L; more = false; next = 0L; preview = null; bitmap = null }
    ConversationLayout(
        peers = peers, selected = selected, messages = messages, admin = admin, online = online, busy = busy,
        available = client != null && foreground, draft = draft, issue = issue, more = more, historical = before != 0L,
        onChoose = ::choose, onLeave = { if (!busy) { selected = null; messages = emptyList(); draft = ""; before = 0L; more = false; next = 0L; preview = null; bitmap = null } },
        onDraft = { if (it.toByteArray(Charsets.UTF_8).size <= 16 * 1024) draft = it },
        onOlder = { before = next }, onLatest = { before = 0L },
        onAttachment = { item ->
            preview = item; bitmap = null
            if (item.mime.startsWith("image/")) action(selected) { c ->
                val result = withContext(Dispatchers.IO) { val b = c.attachment(item.id); try { imagePreview(b) } finally { b.fill(0) } }
                if (preview?.id == item.id) bitmap = result
            }
        },
        onDelete = { deletion = it }, onPick = { pendingPick = selected; pick.launch(arrayOf("*/*")) },
        onSend = { val text = draft; action(selected) { c -> withContext(Dispatchers.IO) { c.send(text, "", "", byteArrayOf()) }; draft = ""; before = 0L } }
    )
    deletion?.let { item -> AlertDialog(onDismissRequest={deletion=null},title={UiLabel("Delete for both?")},text={Text("The message and its attachments will be removed from the shared encrypted conversation.")},confirmButton={TextButton(onClick={deletion=null;action(selected){c->withContext(Dispatchers.IO){c.delete(item.id)};messages=messages.filterNot{it.id==item.id}}}){UiLabel("Delete",color=Red)}},dismissButton={TextButton(onClick={deletion=null}){UiLabel("Cancel")}}) }
    preview?.let { item -> AlertDialog(onDismissRequest={preview=null;bitmap=null},title={Text(item.name,maxLines=3,overflow=TextOverflow.Ellipsis)},text={Column{bitmap?.let{Image(it.asImageBitmap(),contentDescription=item.name,modifier=Modifier.fillMaxWidth().heightIn(max=300.dp))};UiLabel("${item.mime.ifBlank{"File"}}, ${chatSize(item.size)}",color=Muted)}},confirmButton={TextButton(enabled=!busy,onClick={selected?.let{pendingSave=ChatTransfer(it,item);save.launch(item.name)}}){UiLabel("Save file")}},dismissButton={TextButton(onClick={preview=null;bitmap=null}){UiLabel("Close")}}) }
}


/** Adaptive master/detail: a real chat list on phones and a persistent left
 * pane on wide windows. A null selection never displays a conversation. */
@Composable internal fun ConversationLayout(
    peers: List<ChatPeer>, selected: String?, messages: List<ChatItem>, admin: Boolean, online: Boolean, busy: Boolean,
    available: Boolean, draft: String, issue: String?, more: Boolean, historical: Boolean,
    onChoose: (String) -> Unit, onLeave: () -> Unit, onDraft: (String) -> Unit, onOlder: () -> Unit, onLatest: () -> Unit,
    onAttachment: (ChatItem) -> Unit, onDelete: (ChatItem) -> Unit, onPick: () -> Unit, onSend: () -> Unit
) {
    val listState = rememberLazyListState()
    LaunchedEffect(messages.lastOrNull()?.id, selected, historical) {
        if (messages.isNotEmpty() && !historical) listState.scrollToItem(messages.lastIndex + if (more) 1 else 0)
    }
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val wide = maxWidth >= 600.dp
        BackHandler(enabled = !wide && selected != null) { onLeave() }
        Row(Modifier.fillMaxSize()) {
            if (wide || selected == null) {
                Column(if (wide) Modifier.width(232.dp).fillMaxHeight().glassSurface(radius = 24.dp) else Modifier.fillMaxSize()) {
                    Row(Modifier.fillMaxWidth().heightIn(min = 40.dp).padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                        UiLabel(if (online) "Online" else "Connecting", Modifier.weight(1f), color = if (online) Green else Muted, style = MaterialTheme.typography.labelMedium)
                        if (!online) CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp)
                    }
                    issue?.let { SmallNote(it, Modifier.padding(horizontal = 16.dp), color = Yellow) }
                    LazyColumn(Modifier.weight(1f), contentPadding = PaddingValues(horizontal = 8.dp)) {
                        items(peers, key = { it.id }) { peer ->
                            val active = selected == peer.id
                            Row(Modifier.fillMaxWidth().heightIn(min = 58.dp).clip(RoundedCornerShape(8.dp))
                                .then(if (active) Modifier.glassSurface(accent = Blue, radius = 16.dp) else Modifier).clickable(enabled = !busy) { onChoose(peer.id) }.padding(horizontal = 8.dp),
                                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                                Box(Modifier.size(36.dp).clip(RoundedCornerShape(18.dp)).background(if (active) Blue else SelectedSurface), contentAlignment = Alignment.Center) {
                                    UiLabel(peer.name.take(1).uppercase(), fontWeight = FontWeight.SemiBold, color = if (active) OnAccent else Ink)
                                }
                                UiLabel(peer.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
                                if (!wide) AppIcon(Glyph.NEXT, Modifier.size(16.dp))
                            }
                            RowDivider()
                        }
                        if (peers.isEmpty() && online) item { SmallNote("No conversations", Modifier.padding(12.dp)) }
                    }
                }
            }
            if (wide) VerticalDivider(color = Separator)
            if (wide || selected != null) Column(Modifier.weight(1f).fillMaxHeight()) {
                if (selected == null) {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { UiLabel("Select a chat", color = Muted) }
                } else {
                    Row(Modifier.fillMaxWidth().heightIn(min = 52.dp).glassSurface(radius = 18.dp).padding(horizontal = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                        if (!wide) GlyphButton(Glyph.BACK, "Back to chats", onLeave, enabled = !busy)
                        Column(Modifier.weight(1f).padding(start = if (wide) 8.dp else 0.dp)) {
                            UiLabel(peers.firstOrNull { it.id == selected }?.name.orEmpty(), style = MaterialTheme.typography.titleMedium)
                            UiLabel(if (online) "Encrypted conversation" else "Synchronizing", color = Muted, style = MaterialTheme.typography.labelSmall)
                        }
                        if (busy) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    }
                    RowDivider()
                    issue?.let { SmallNote(it, Modifier.padding(8.dp), color = Yellow) }
                    LazyColumn(Modifier.weight(1f).fillMaxWidth(), state = listState, contentPadding = PaddingValues(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        if (more) item { TextButton(onClick = onOlder, enabled = !busy) { UiLabel("Older messages") } }
                        items(messages, key = { it.id }) { item ->
                            ChatBubble(item, item.sender == if (admin) "admin" else "client", busy, { onAttachment(item) }, { onDelete(item) })
                        }
                        if (messages.isEmpty() && online) item { SmallNote("No messages yet", Modifier.fillMaxWidth().padding(12.dp)) }
                    }
                    if (historical) TextButton(onClick = onLatest, enabled = !busy) { UiLabel("Latest messages") }
                    RowDivider()
                    Row(Modifier.fillMaxWidth().glassSurface(radius = 22.dp).padding(horizontal = 4.dp, vertical = 4.dp), verticalAlignment = Alignment.Bottom) {
                        GlyphButton(Glyph.ATTACH, "Attach file", onPick, Blue, !busy && available)
                        TextField(draft, onDraft, modifier = Modifier.weight(1f), placeholder = { UiLabel("Message") }, maxLines = 4,
                            colors = TextFieldDefaults.colors(focusedContainerColor = Panel, unfocusedContainerColor = Panel, focusedIndicatorColor = Color.Transparent, unfocusedIndicatorColor = Color.Transparent),
                            shape = RoundedCornerShape(8.dp))
                        GlyphButton(Glyph.SEND, "Send message", onSend, Blue, draft.isNotBlank() && !busy && available)
                    }
                }
            }
        }
    }
}

@Composable private fun ChatBubble(item: ChatItem, mine: Boolean, busy: Boolean, onAttachment: () -> Unit, onDelete: () -> Unit) {
    var menu by remember(item.id) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth(), horizontalAlignment = if (mine) Alignment.End else Alignment.Start) {
        Column(Modifier.widthIn(max = 400.dp).fillMaxWidth(.84f).clip(RoundedCornerShape(topStart = 12.dp, topEnd = 12.dp, bottomStart = if (mine) 12.dp else 3.dp, bottomEnd = if (mine) 3.dp else 12.dp))
            .glassSurface(accent = if (mine) Blue else null, radius = 18.dp).padding(horizontal = 10.dp, vertical = 8.dp)) {
            if (item.text.isNotEmpty()) Text(chatMarkdownText(item.text), style = MaterialTheme.typography.bodyLarge, color = Ink)
            if (item.size > 0) Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(enabled = !busy, onClick = onAttachment), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                AppIcon(Glyph.ATTACH, Modifier.size(20.dp), Blue)
                Column(Modifier.weight(1f)) { UiLabel(item.name); SmallNote(chatSize(item.size), reveal = false) }
                AppIcon(Glyph.NEXT, Modifier.size(16.dp))
            }
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                UiLabel(DateFormat.getDateTimeInstance(DateFormat.SHORT, DateFormat.SHORT).format(Date(item.time)), Modifier.weight(1f), color = Muted, style = MaterialTheme.typography.labelSmall)
                Box {
                    GlyphButton(Glyph.MORE, "Message actions", { menu = true }, enabled = !busy)
                    DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                        DropdownMenuItem(text = { UiLabel("Delete for both", color = Red) }, onClick = { menu = false; onDelete() })
                    }
                }
            }
        }
    }
}
