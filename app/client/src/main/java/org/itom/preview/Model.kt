package org.itom.preview

enum class LinkState { Idle, Starting, Connected, Stopping, Failed }
enum class Policy { VPN, Direct, Block }
data class Profile(val id: String, val name: String, val endpoint: String, val dnsConfigured: Boolean = false)
data class Rule(val id: String, val kind: String, val value: String, val policy: Policy)
data class Preferences(val theme: String = "System", val language: String = "System", val motion: Boolean = true, val trace: Boolean = false, val udp: Boolean = true, val autoConnect: Boolean = false, val wifi: Boolean = true, val mobile: Boolean = true, val notifications: Boolean = true, val socks: Boolean = false, val socksPort: Int = 1080, val directSites: Boolean = true, val directIPs: Boolean = true, val directApps: Boolean = true, val blockAds: Boolean = true, val blockThreats: Boolean = true)
data class LocalData(
    val profiles: List<Profile> = listOf(Profile("demo", "Primary", "Demo server")),
    val selected: String = "demo",
    val rules: List<Rule> = emptyList(),
    val apps: Map<String, Policy> = emptyMap(),
    val defaultPolicy: Policy = Policy.VPN,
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
