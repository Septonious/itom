package org.itom.preview

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

/** Only preview metadata is persisted. Import strings and secrets are never retained. */
class Store(context: Context) {
    private val storage = context.getSharedPreferences("ui_preview_v1", Context.MODE_PRIVATE)
    fun read(): LocalData = runCatching {
        val raw = storage.getString("state", null) ?: return LocalData()
        val o = JSONObject(raw)
        val p = o.optJSONObject("prefs") ?: JSONObject()
        val profiles = o.optJSONArray("profiles") ?: JSONArray()
        val rules = o.optJSONArray("rules") ?: JSONArray()
        val apps = o.optJSONObject("apps") ?: JSONObject()
        val entries = (0 until profiles.length()).map { profiles.getJSONObject(it) }.map { Profile(it.getString("id"), it.getString("name"), it.getString("endpoint"), it.optBoolean("dnsConfigured", false)) }.filterNot { it.id=="demo" && it.endpoint=="Demo server" }
        val selection = o.optString("selected").takeIf { id -> entries.any { it.id == id } } ?: entries.firstOrNull()?.id.orEmpty()
        LocalData(entries, selection,
            (0 until rules.length()).map { rules.getJSONObject(it) }.map { Rule(it.getString("id"), it.getString("kind"), it.getString("value"), Policy.valueOf(it.getString("policy"))) },
            apps.keys().asSequence().associateWith { Policy.valueOf(apps.getString(it)) },
            Preferences(p.optBoolean("trace"),p.optBoolean("udp",true),p.optBoolean("autoConnect"), p.optBoolean("wifi",true), p.optBoolean("mobile",true),p.optBoolean("notifications",true),p.optBoolean("socks"),p.optInt("socksPort",1080),p.optBoolean("directSites",true),p.optBoolean("directIPs",true),p.optBoolean("directApps",true),p.optBoolean("blockAds",true),p.optBoolean("blockThreats",true),p.optBoolean("monitorNetwork",true),p.optBoolean("pauseOnNormal",false),p.optBoolean("hotspotThroughVpn",false),p.optBoolean("killSwitch",false)))
    }.getOrElse { LocalData() }

    fun write(data: LocalData) {
        val p = data.prefs
        val o = JSONObject().put("selected",data.selected)
            .put("profiles", JSONArray(data.profiles.map { JSONObject().put("id",it.id).put("name",it.name).put("endpoint",it.endpoint).put("dnsConfigured",it.dnsConfigured) }))
            .put("rules",JSONArray(data.rules.map { JSONObject().put("id",it.id).put("kind",it.kind).put("value",it.value).put("policy",it.policy.name) }))
            .put("apps", JSONObject(data.apps.mapValues { it.value.name }))
            .put("prefs",JSONObject().put("trace",p.trace).put("udp",p.udp).put("autoConnect",p.autoConnect).put("wifi",p.wifi).put("mobile",p.mobile).put("notifications",p.notifications).put("socks",p.socks).put("socksPort",p.socksPort).put("directSites",p.directSites).put("directIPs",p.directIPs).put("directApps",p.directApps).put("blockAds",p.blockAds).put("blockThreats",p.blockThreats).put("monitorNetwork",p.monitorNetwork).put("pauseOnNormal",p.pauseOnNormal).put("hotspotThroughVpn",p.hotspotThroughVpn).put("killSwitch",p.killSwitch))
        storage.edit().putString("state",o.toString()).apply()
    }
}
