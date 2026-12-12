package org.itom.preview

enum class LinkState { Idle, Starting, Connected, Stopping, Failed }
enum class Policy { VPN, Direct, Block }
data class Profile(val id: String, val name: String, val endpoint: String, val dnsConfigured: Boolean = false)
data class Rule(val id: String, val kind: String, val value: String, val policy: Policy)
data class Preferences(val trace: Boolean = false, val udp: Boolean = true, val autoConnect: Boolean = false, val wifi: Boolean = true, val mobile: Boolean = true, val notifications: Boolean = true, val socks: Boolean = false, val socksPort: Int = 1080, val directSites: Boolean = true, val directIPs: Boolean = true, val directApps: Boolean = true, val blockAds: Boolean = true, val blockThreats: Boolean = true, val monitorNetwork: Boolean = true, val pauseOnNormal: Boolean = false, val hotspotThroughVpn: Boolean = false, val killSwitch: Boolean = false)
data class LocalData(
    val profiles: List<Profile> = emptyList(),
    val selected: String = "",
    val rules: List<Rule> = emptyList(),
    val apps: Map<String, Policy> = emptyMap(),
    val prefs: Preferences = Preferences()
) {
    fun select(id: String) = if (profiles.any { it.id == id }) copy(selected = id) else this
    fun remove(id: String): LocalData {
        val remaining = profiles.filterNot { it.id == id }
        return copy(profiles = remaining, selected = if (selected == id) remaining.firstOrNull()?.id.orEmpty() else selected)
    }
    fun moveRule(index: Int, delta: Int): LocalData {
        val next = index + delta
        if (index !in rules.indices || next !in rules.indices) return this
        val list = rules.toMutableList()
        val item = list.removeAt(index)
        list.add(next, item)
        return copy(rules = list)
    }
}
fun validName(value: String) = value.trim().length in 1..64
fun validRule(kind: String, value: String): Boolean {
    val v = value.trim()
    return when (kind) {
        "Port" -> v.toIntOrNull() in 1..65535
        "Domain" -> v.length in 1..253 && v.split('.').all { it.length in 1..63 && it.all { c -> c.isLetterOrDigit() || c == '-' } && !it.startsWith('-') && !it.endsWith('-') }
        "CIDR" -> v.length in 3..64 && v.contains('/') && v.substringAfterLast('/').toIntOrNull() in 0..128 && v.substringBeforeLast('/').all { it.isDigit() || it in "abcdefABCDEF:." }
        else -> false
    }
}

/** Display-only health classification. No network measurements are performed by the preview. */
enum class PreviewNetwork(val label: String) { Wifi("Wi-Fi"), Cellular("Cellular") }
enum class HealthLevel { Unknown, Good, Warning, Critical }

fun rttHealth(milliseconds: Int?, network: PreviewNetwork): HealthLevel {
    if(milliseconds == null || milliseconds < 0) return HealthLevel.Unknown
    val green = if(network == PreviewNetwork.Wifi) 200 else 300
    val red = if(network == PreviewNetwork.Wifi) 400 else 500
    return when {
        milliseconds < green -> HealthLevel.Good
        milliseconds <= red -> HealthLevel.Warning
        else -> HealthLevel.Critical
    }
}
data class SocketCounts(val connected: Int, val allocated: Int?, val available: Int?) {
    val label: String get() = "$connected / ${allocated ?: "—"} / ${available ?: "—"}"
    val health: HealthLevel get() {
        val n = allocated ?: return HealthLevel.Unknown
        if(n <= 0 || connected < 0) return HealthLevel.Unknown
        return when {
            connected >= n -> HealthLevel.Good
            connected.toLong() * 2 < n -> HealthLevel.Critical
            else -> HealthLevel.Warning
        }
    }
}
/** Immutable engine-facing display contract. Unknown observations are null. */
data class ConnectionPresentation(
    val state:LinkState=LinkState.Idle,
    val dnsState:LinkState=LinkState.Idle,
    val network:PreviewNetwork=PreviewNetwork.Wifi,
    val rttMs:Int?=null,
    val ingressRttMs:Int?=null,
    val dnsRttMs:Int?=null,
    val downloadMbps:Double?=null,
    val uploadMbps:Double?=null,
    val streams:Int=0,
    val sockets:SocketCounts=SocketCounts(0,null,null),
    val dnsDownloadMbps:Double?=null,
    val dnsUploadMbps:Double?=null,
    val condition:NetworkCondition=NetworkCondition.Unknown,
    val capacityMbps:Double?=null
)
fun orbitSpinning(main:LinkState,dns:LinkState,showDns:Boolean,visible:Boolean):Boolean =
    visible && main!=LinkState.Stopping && main!=LinkState.Failed &&
        (main==LinkState.Starting || main==LinkState.Connected ||
         (showDns && (dns==LinkState.Starting || dns==LinkState.Connected)))

fun advanceOrbit(phase:Float, elapsedNanos:Long, spinning:Boolean):Float =
    if(!spinning) phase else (phase + elapsedNanos.coerceIn(0L,50_000_000L)/1e9f*.16f)%(2f*kotlin.math.PI.toFloat())

/** Preview only: reuse the historical package/brand heuristic for display, not actual routing. */
fun previewAppPolicy(packageName: String, label: String, autoRussian: Boolean, override: Policy?): Policy {
    if (override != null) return override
    if (!autoRussian) return Policy.VPN
    val pkg = packageName.lowercase(java.util.Locale.ROOT)
    val name = label.trim().lowercase(java.util.Locale.ROOT)
    val prefixes = listOf("ru.", "com.yandex.", "com.tinkoff.", "com.sberbank.", "com.vkontakte.", "com.vk.", "com.wildberries.", "com.avito.", "com.rustore.")
    val packages = setOf("com.vkontakte.android", "com.vk.im", "ru.ok.android", "ru.oneme.app", "com.ozon.app.android", "com.wildberries.ru", "ru.rutube.app", "ru.sberbankmobile", "ru.vtb24.mobilebanking.android", "com.idamob.tinkoff.android", "ru.gosuslugi.gosuslugi")
    val brands = setOf("яндекс", "вконтакте", "сбербанк", "госуслуги", "т-банк", "rutube", "rustore", "wildberries", "ozon", "одноклассники")
    return if(pkg in packages || prefixes.any(pkg::startsWith) || brands.any { name == it || name.startsWith("$it:") || name.startsWith("$it ") }) Policy.Direct else Policy.VPN
}

/** The UI preflight never interprets a credential or claims a profile was imported. */
enum class ActionFeedback(val label:String,val error:Boolean) {
    EmptyClipboard("Clipboard is empty",true),
    InvalidLink("Invalid link",true),
    ClipboardUnavailable("Clipboard unavailable",true),
    ImportUnavailable("Import unavailable",true),
    Copied("Copied",false),
    CopyFailed("Copy failed",true)
}

fun classifyImport(raw:String?):ActionFeedback {
    if(raw.isNullOrBlank()) return ActionFeedback.EmptyClipboard
    if(raw.length>65536) return ActionFeedback.InvalidLink
    val candidate=raw.trim()
    if(!candidate.startsWith("itom:",ignoreCase=true)) return ActionFeedback.InvalidLink
    val payload=candidate.substring(5).removePrefix("//")
    if(payload.isBlank()||payload.any{it.isWhitespace()||it.isISOControl()}) return ActionFeedback.InvalidLink
    // Actual link parsing and authentication belong to the future integrated engine.
    return ActionFeedback.ImportUnavailable
}

/** Display data only; no probes, routing, or automatic connection decisions. */
enum class NetworkCondition(val label:String) {
    Unknown("Unknown"), Normal("Normal"), Whitelists("Whitelists"), NoInternet("No internet"), Uncertain("Uncertain")
}
fun conditionHealth(condition:NetworkCondition):HealthLevel=when(condition) {
    NetworkCondition.Normal->HealthLevel.Good
    NetworkCondition.Whitelists->HealthLevel.Warning
    NetworkCondition.NoInternet->HealthLevel.Critical
    else->HealthLevel.Unknown
}
fun notificationRate(mbps:Double?, arrow:String):String {
    if(mbps==null||!mbps.isFinite()||mbps<0) return "— $arrow"
    val n=if(mbps>=1)mbps else mbps*1000
    val unit=if(mbps>=1)"Mbps" else "kbps"
    val number=if(n>=100||n==kotlin.math.floor(n)) "%.0f".format(java.util.Locale.ROOT,n) else "%.1f".format(java.util.Locale.ROOT,n)
    return "$number $unit $arrow"
}
data class NotificationLine(val transport:String,val down:String,val up:String,val rtt:String,val health:HealthLevel)
fun notificationLines(c:ConnectionPresentation,dnsConfigured:Boolean):List<NotificationLine> {
    fun row(name:String,down:Double?,up:Double?,rtt:Int?)=NotificationLine(name,notificationRate(down,"↓"),notificationRate(up,"↑"),rtt?.let{"$it ms"}?:"—",rttHealth(rtt,c.network))
    return listOf(row("IMAP",c.downloadMbps,c.uploadMbps,c.rttMs)) +
        if(dnsConfigured)listOf(row("DNS",c.dnsDownloadMbps,c.dnsUploadMbps,c.dnsRttMs)) else emptyList()
}

// Independent, slower cloud clock. Every phase-dependent harmonic is periodic at 2π.
fun advanceAtmosphere(phase:Float,elapsedNanos:Long,spinning:Boolean):Float =
    if(!spinning) phase else (phase+elapsedNanos.coerceIn(0L,100_000_000L)/1e9f*.06f)%(2f*kotlin.math.PI.toFloat())

fun atmosphereBandWave(u:Float,band:Int,phase:Float,small:Boolean=false):Float =
    if(small) kotlin.math.sin(u*2.7f-phase+band*.55f)
    else kotlin.math.sin(u*4f+phase+band*.91f)+.32f*kotlin.math.cos(u*9f-phase+band)

/** Precompute the spatial harmonics once for each band vertex. */
data class BandCoefficients(val s:Float,val c:Float) {
    fun sample(sinPhase:Float,cosPhase:Float):Float = s*sinPhase+c*cosPhase
}
fun atmosphereBandCoefficients(u:Float,band:Int):BandCoefficients {
    val a=u*4f+band*.91f
    val b=u*9f+band
    return BandCoefficients(kotlin.math.cos(a)+.32f*kotlin.math.sin(b),kotlin.math.sin(a)+.32f*kotlin.math.cos(b))
}
