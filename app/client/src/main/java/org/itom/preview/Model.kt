package org.itom.preview

enum class LinkState { Idle, Starting, Connected, Stopping, Failed }
enum class Policy { VPN, Direct, Block }
data class Profile(val id: String, val name: String, val endpoint: String, val dnsConfigured: Boolean = false)
data class Rule(val id: String, val kind: String, val value: String, val policy: Policy)
data class Preferences(val trace: Boolean = false, val udp: Boolean = true, val autoConnect: Boolean = false, val wifi: Boolean = true, val mobile: Boolean = true, val notifications: Boolean = true, val socks: Boolean = false, val socksPort: Int = 1080, val directSites: Boolean = true, val directIPs: Boolean = true, val directApps: Boolean = true, val blockAds: Boolean = true, val blockThreats: Boolean = true)
data class LocalData(
    val profiles: List<Profile> = listOf(Profile("demo", "Primary", "Demo server")),
    val selected: String = "demo",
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
data class DemoMetrics(val down: Double, val up: Double, val latency: Int)
fun demoMetrics(tick: Int): DemoMetrics {
    val wave = kotlin.math.sin(tick * 0.63)
    return DemoMetrics(116.0 + wave * 22, 79.0 + kotlin.math.cos(tick * 0.41) * 17, 83 + (wave * 12).toInt())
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
enum class PreviewHealth(val label: String) { Healthy("Healthy"), Degraded("Degraded"), Critical("Critical") }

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
fun previewRtt(tick: Int, network: PreviewNetwork, health: PreviewHealth): Int =
    when(health) {
        PreviewHealth.Healthy -> demoMetrics(tick).latency + if(network == PreviewNetwork.Cellular) 35 else 0
        PreviewHealth.Degraded -> if(network == PreviewNetwork.Wifi) 300 else 400
        PreviewHealth.Critical -> if(network == PreviewNetwork.Wifi) 450 else 550
    }
fun previewSockets(active: Boolean, health: PreviewHealth): SocketCounts =
    if(!active) SocketCounts(0, null, null) else SocketCounts(
        when(health) { PreviewHealth.Healthy -> 8; PreviewHealth.Degraded -> 6; PreviewHealth.Critical -> 3 },
        8, 24
    )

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
