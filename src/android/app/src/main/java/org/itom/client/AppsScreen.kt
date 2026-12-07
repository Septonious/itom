package org.itom.client

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CancellationException
import org.itom.domain.*

@Composable fun AppsScreen(saved: AppPolicy, catalogSource: PackageCatalog, busy: Boolean, cancel: () -> Unit, apply: (AppPolicy, List<InstalledApp>) -> Unit) {
    var policy by remember { mutableStateOf(saved) }
    var initialized by remember { mutableStateOf(false) }
    var query by rememberSaveable { mutableStateOf("") }
    var system by rememberSaveable { mutableStateOf(false) }
    var selectedOnly by rememberSaveable { mutableStateOf(false) }
    var catalog by remember { mutableStateOf<List<InstalledApp>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf<String?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    val keyboard = LocalSoftwareKeyboardController.current
    LaunchedEffect(refresh) {
        loading = true; error = null
        try {
            catalog = catalogSource.load()
            if (!initialized) { policy = AppRouting.migrate(saved, catalog); initialized = true }
        } catch (e: CancellationException) { throw e }
        catch (_: Exception) { error = "Could not load the application list." }
        finally { loading = false }
    }
    val direct = policy.directPackages.toSet()
    val vpn = policy.vpnPackages.toSet()
    val missing = (direct + vpn) - catalog.map { it.packageName }.toSet()
    val groups = remember(catalog) { catalog.groupBy { it.uid } }
    val excluded = remember(policy, catalog) { AppRouting.exclusions(policy, catalog) }
    val visible = remember(catalog, query, system, selectedOnly, direct, vpn) {
        catalog.filter { (system || !it.system) && (!selectedOnly || it.packageName in direct || it.packageName in vpn) &&
            (it.label.contains(query, true) || it.packageName.contains(query, true)) }
    }
    val canApply = !busy && !loading && error == null && missing.isEmpty()
    Column(Modifier.fillMaxSize().padding(horizontal = PageInset), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(Modifier.fillMaxWidth().heightIn(min = 52.dp), verticalAlignment = Alignment.CenterVertically) {
            GlyphButton(Glyph.BACK, "Cancel selection and return to rules", cancel, Blue, !busy)
            Column(Modifier.weight(1f)) {
                UiLabel("Applications", style = MaterialTheme.typography.headlineSmall)
                UiLabel("Direct: ${direct.size}, VPN: ${vpn.size}", color = Muted, style = MaterialTheme.typography.bodySmall)
            }
            GlyphButton(Glyph.REFRESH, "Refresh applications", { refresh++ }, enabled = !loading && !busy)
        }
        OutlinedTextField(query, { if (it.length <= 256) query = it }, modifier = Modifier.fillMaxWidth(), singleLine = true,
            placeholder = { UiLabel("Search applications") }, leadingIcon = { AppIcon(Glyph.SEARCH, color = Blue) },
            trailingIcon = { if (query.isNotEmpty()) GlyphButton(Glyph.CLOSE, "Clear search", { query = "" }) },
            shape = MaterialTheme.shapes.large, keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            keyboardActions = KeyboardActions(onSearch = { keyboard?.hide() }))
        LazyColumn(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp), contentPadding = PaddingValues(bottom = 8.dp)) {
            item(key = "options") {
                TonalPanel(Modifier.fillMaxWidth(), contentPadding = 12.dp) {
                    OptionRow("Russian apps direct", policy.autoRussian, { policy = policy.copy(autoRussian = it) }, enabled = !busy)
                    OptionRow("System applications", system, { system = it })
                    SmallNote("Direct apps bypass all VPN rules.")
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        FilterChip(selected = !selectedOnly, onClick = { selectedOnly = false }, label = { UiLabel("All") })
                        FilterChip(selected = selectedOnly, onClick = { selectedOnly = true }, label = { UiLabel("Overrides") })
                        Spacer(Modifier.weight(1f))
                        UiLabel("${visible.size}", Modifier.align(Alignment.CenterVertically), color = Muted)
                    }
                }
            }
            if (!loading && error == null && missing.isNotEmpty()) item(key = "missing") {
                TonalPanel(Modifier.fillMaxWidth(), accent = Red) {
                    SmallNote("Missing applications: ${missing.size}", color = Red)
                    TextButton(onClick = {
                        policy = policy.copy(directPackages = (direct - missing).sorted(), vpnPackages = (vpn - missing).sorted())
                    }, enabled = !busy) { UiLabel("Remove missing applications") }
                }
            }
            if (loading) item(key = "loading") { LinearProgressIndicator(Modifier.fillMaxWidth()) }
            if (error != null) item(key = "error") {
                TonalPanel(Modifier.fillMaxWidth(), accent = Red) {
                    SmallNote(error!!, color = Red)
                    TextButton(onClick = { refresh++ }) { UiLabel("Retry") }
                }
            }
            items(visible, key = { "app:${it.packageName}" }, contentType = { "app" }) { app ->
                val choice = AppRouting.choice(policy, app.packageName)
                val group = groups[app.uid].orEmpty()
                val pinned = AppRouting.groupCaptured(group)
                Column(Modifier.fillMaxWidth().padding(vertical = 4.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        InstalledAppIcon(app.packageName, catalogSource, refresh)
                        Column(Modifier.weight(1f)) {
                            UiLabel(app.label, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            UiLabel(app.packageName, color = Muted, style = MaterialTheme.typography.bodySmall)
                            if (group.size > 1) UiLabel("Shared UID (${group.size} apps)", color = Muted, style = MaterialTheme.typography.labelSmall)
                        }
                        var menu by remember(app.packageName) { mutableStateOf(false) }
                        Box {
                            TextButton(onClick = { menu = true }, enabled = !busy) {
                                UiLabel(when (choice) { AppRouteChoice.AUTO -> "Auto"; AppRouteChoice.DIRECT -> "Direct"; AppRouteChoice.VPN -> "VPN" }, color = if (app.packageName in excluded) Green else Blue)
                                AppIcon(Glyph.NEXT, Modifier.size(14.dp))
                            }
                            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                                listOf(AppRouteChoice.AUTO to "Auto", AppRouteChoice.DIRECT to "Direct", AppRouteChoice.VPN to "VPN").forEach { (option, title) ->
                                    DropdownMenuItem(text = { UiLabel(title) }, enabled = !busy && (!pinned || option != AppRouteChoice.DIRECT),
                                        onClick = { policy = AppRouting.select(policy, app, catalog, option); menu = false },
                                        leadingIcon = if (choice == option) ({ AppIcon(Glyph.CHECK, Modifier.size(18.dp), Blue) }) else null)
                                }
                            }
                        }
                    }
                    RowDivider()
                }
            }
        }
        Row(Modifier.fillMaxWidth().padding(bottom = 10.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick = cancel, enabled = !busy, modifier = Modifier.weight(1f).heightIn(min = 48.dp), shape = MaterialTheme.shapes.medium) { UiLabel("Cancel") }
            PrimaryButton(if (busy) "Saving…" else "Save", {
                keyboard?.hide()
                apply(policy, catalog)
            }, Modifier.weight(1.3f), enabled = canApply, glyph = Glyph.CHECK)
        }
    }
}

@Composable private fun InstalledAppIcon(packageName: String, source: PackageCatalog, refresh: Int) {
    val bitmap by produceState<ImageBitmap?>(null, packageName, refresh) { value = source.icon(packageName) }
    val icon = bitmap
    if (icon != null) Image(icon, contentDescription = null, modifier = Modifier.size(32.dp))
    else LeadingIcon(Glyph.APPS, modifier = Modifier.size(32.dp))
}
