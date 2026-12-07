package org.itom.client

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.clickable
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.CancellationException
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import org.itom.domain.*

@Composable fun RulesScreen(policy: RoutingPolicy, appPolicy: AppPolicy, busy: Boolean, apps: () -> Unit, updateOptions: (RoutingPolicy) -> Unit = {}, updateApps: (Boolean) -> Unit = {}, importRules: (AddressRules) -> Unit, onMessage: (String) -> Unit, dataLabel: String? = null, apply: (RouteAction, List<String>) -> Unit) {
    var selected by rememberSaveable { mutableStateOf<RouteAction?>(null) }
    var draft by rememberSaveable { mutableStateOf("") }
    var destination by rememberSaveable { mutableStateOf(false) }
    var test by rememberSaveable { mutableStateOf("") }
    var result by remember { mutableStateOf("") }
    var checking by remember { mutableStateOf(false) }
    var updating by remember { mutableStateOf(false) }
    var updated by remember { mutableStateOf("") }
    var incoming by remember { mutableStateOf<AddressRules?>(null) }
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(policy) { result = "" }
    LaunchedEffect(dataLabel) { updated = dataLabel ?: withContext(Dispatchers.IO) { NativeRouting.updatedLabel(context) } }
    val importPicker = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) scope.launch {
            try { incoming = RoutingRulesExchange.decode(readBounded(context, uri, RoutingRulesExchange.LIMIT).toString(Charsets.UTF_8)) }
            catch (e: CancellationException) { throw e }
            catch (_: Exception) { onMessage("Invalid routing rule document.") }
        }
    }
    val exportPicker = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
        if (uri != null) scope.launch {
            try {
                val bytes = RoutingRulesExchange.encode(policy.rules).toByteArray(Charsets.UTF_8)
                withContext(Dispatchers.IO) {
                    context.contentResolver.openOutputStream(uri, "wt")?.use { it.write(bytes) } ?: throw DomainError("FILE_UNAVAILABLE")
                }
            } catch (e: CancellationException) { throw e }
            catch (_: Exception) { onMessage("Could not export rules.") }
        }
    }
    PageColumn {
        ListSection("Bypass VPN") {
            RoutingToggle("Russian websites", "Russian domains", policy.ruSitesDirect, !busy) { updateOptions(policy.copy(ruSitesDirect = it)) }
            RowDivider()
            RoutingToggle("Russian IPs", "GeoIP", policy.ruIpsDirect, !busy) { updateOptions(policy.copy(ruIpsDirect = it)) }
            RowDivider()
            RoutingToggle("Russian apps", "Automatic detection", appPolicy.autoRussian, !busy) { updateApps(it) }
            RowDivider()
            NavigationRow(Glyph.APPS, "Applications", "${appPolicy.directPackages.size} direct, ${appPolicy.vpnPackages.size} VPN", apps)
        }
        ListSection("Blocking") {
            RoutingToggle("Ads and trackers", "", policy.blockAdsTrackers, !busy) { updateOptions(policy.copy(blockAdsTrackers = it)) }
            RowDivider()
            RoutingToggle("Malicious sites", "", policy.blockMalware, !busy) { updateOptions(policy.copy(blockMalware = it)) }
        }
        ListSection("Custom rules") {
            listOf(RouteAction.BLOCK, RouteAction.VPN, RouteAction.DIRECT).forEachIndexed { index, action ->
                if (index > 0) RowDivider()
                Row(Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(enabled = !busy && !updating) {
                    draft = policy.rules.entries(action).joinToString("\n"); selected = action
                }, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    RouteIcon(action, Modifier.size(20.dp))
                    UiLabel(routeName(action), Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
                    UiLabel(policy.rules.entries(action).size.toString(), color = Muted)
                    AppIcon(Glyph.NEXT, Modifier.size(16.dp))
                }
            }
            RowDivider()
            NavigationRow(Glyph.SEARCH, "Check a destination", "", { if (!updating) destination = true })
        }
        ListSection("Routing data") {
            Row(Modifier.fillMaxWidth().heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    UiLabel("GeoSite and GeoIP", style = MaterialTheme.typography.bodyLarge)
                    SmallNote(updated.ifBlank { "Loading" }, reveal = false)
                }
                TextButton(enabled = !busy && !updating, onClick = {
                    updating = true
                    scope.launch {
                        try { updated = withContext(Dispatchers.IO) { NativeRouting.updateLists(context, policy); NativeRouting.updatedLabel(context) } }
                        catch (e: CancellationException) { throw e }
                        catch (_: Exception) { onMessage("Update failed. Previous lists retained.") }
                        finally { updating = false }
                    }
                }) { UiLabel(if (updating) "Updating…" else "Update") }
            }
            if (updating) LinearProgressIndicator(Modifier.fillMaxWidth())
            RowDivider()
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                TextButton(onClick = { importPicker.launch(arrayOf("application/json", "text/plain", "application/octet-stream")) }, enabled = !busy && !updating) { UiLabel("Import rules") }
                TextButton(onClick = { exportPicker.launch("itom-routing-rules.json") }, enabled = !busy) { UiLabel("Export rules") }
            }
        }
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            SmallNote("Applies on the next connection", Modifier.weight(1f), reveal = false)
            GlyphButton(Glyph.INFO, "Rule priority and scope", { onMessage("Rules apply to every profile. Block takes priority, followed by VPN and Direct. Unmatched traffic uses VPN.") })
        }
    }
    selected?.let { action ->
        AlertDialog(onDismissRequest = { selected = null }, title = { UiLabel("${routeName(action)} rules") }, text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(draft, { if (it.length <= 128 * 1024) draft = it }, label = { UiLabel("One address per line") }, placeholder = { Text("google.com\n.ru\n192.0.2.0/24") }, minLines = 4, maxLines = 8, modifier = Modifier.fillMaxWidth())
                SmallNote("Domain or IP, domain:, full:, ip:, geosite: and geoip:ru.")
            }
        }, confirmButton = { TextButton(enabled = !busy, onClick = { apply(action, draft.lines()); selected = null }) { UiLabel("Save") } }, dismissButton = { TextButton(onClick = { selected = null }) { UiLabel("Cancel") } })
    }
    if (destination) AlertDialog(onDismissRequest = { destination = false }, title = { UiLabel("Check a destination") }, text = {
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(test, { test = it; result = "" }, label = { UiLabel("Domain or IP") }, singleLine = true, modifier = Modifier.fillMaxWidth())
            if (checking) LinearProgressIndicator(Modifier.fillMaxWidth())
            if (result.isNotEmpty()) UiLabel(result, color = Blue)
            SmallNote("Checks saved rules without opening a connection.")
        }
    }, confirmButton = { TextButton(enabled = !checking && test.isNotBlank(), onClick = {
        checking = true
        scope.launch {
            try { result = withContext(Dispatchers.IO) { NativeRouting.check(context, policy, test) } }
            catch (e: CancellationException) { throw e }
            catch (_: Exception) { result = "Invalid target or routing data" }
            finally { checking = false }
        }
    }) { UiLabel("Check") } }, dismissButton = { TextButton(onClick = { destination = false }) { UiLabel("Close") } })
    incoming?.let { rules -> AlertDialog(onDismissRequest = { incoming = null }, title = { UiLabel("Replace custom rules?") },
        text = { Text("Import ${rules.Block.size} Block, ${rules.VPN.size} VPN and ${rules.Direct.size} Direct rules. Existing custom rules will be replaced. Other settings are unchanged.") },
        confirmButton = { TextButton(enabled = !busy, onClick = { importRules(rules); incoming = null }) { UiLabel("Import") } },
        dismissButton = { TextButton(onClick = { incoming = null }) { UiLabel("Cancel") } }) }

}

@Composable private fun RoutingToggle(name: String, description: String, checked: Boolean, enabled: Boolean, change: (Boolean) -> Unit) {
    OptionRow(name, checked, change, subtitle = description.takeIf { it.isNotBlank() }, enabled = enabled)
}
