package org.itom.client.backend

import android.content.Context
import android.content.Intent
import android.net.VpnService
import org.itom.client.SessionBackend
import org.itom.client.startupLines
import org.itom.client.VaultStore
import org.itom.domain.*
import android.util.AtomicFile
import java.io.File
import org.json.JSONObject

fun createBackend(context: Context, vault: VaultStore): NativeBackend = NativeBackend(context, vault)

class NativeBackend(private val context: Context, val vault: VaultStore) : SessionBackend {
    val machine = SessionMachine()
    val adminState = kotlinx.coroutines.flow.MutableStateFlow("{}")
    override val admin: kotlinx.coroutines.flow.StateFlow<String> = adminState
    @Volatile var adminClient: org.itom.nativecore.mobile.Client? = null
    override suspend fun adminCall(request: String): String = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
        val before = snapshot.value
        val client = adminClient ?: throw DomainError("ADMIN_CONNECTION_FAILED")
        if (before.phase != Phase.CONNECTED || !AdminCodec.view(adminState.value).authorized ||
            before.generation != snapshot.value.generation) throw DomainError("ADMIN_CONNECTION_FAILED")
        try {
            val result = client.adminCall(request)
            if (before.generation != snapshot.value.generation || adminClient !== client || snapshot.value.phase != Phase.CONNECTED)
                throw DomainError("ADMIN_CONNECTION_FAILED")
            result
        } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (_: Exception) { throw DomainError("ADMIN_CONNECTION_FAILED") }
    }
    override val snapshot = machine.state
    init {
        // Remove the previous RC's persisted startup report on upgrade.
        AtomicFile(File(context.noBackupFilesDir, "startup-diagnostics.json")).delete()
    }
    private var lastStartup = "{}"
    val diagnosticState = kotlinx.coroutines.flow.MutableStateFlow("{}")
    @Synchronized fun clearDiagnostics(generation: Long) {
        if (snapshot.value.generation != generation) return
        lastStartup = "{}"
        diagnosticState.value = "{}"
        adminState.value = "{}"
    }
    @Synchronized fun recordStartup(generation: Long, raw: String, outcome: StartupOutcome = StartupOutcome.STARTING, failure: String? = null) {
        if (snapshot.value.generation != generation) return
        val source = if (TransportDiagnostics.parse(raw).root.field("StartupStage") == null) lastStartup else raw
        val report = startupEvidence(source, outcome, failure, System.currentTimeMillis())
        diagnosticState.value = runCatching { JSONObject(diagnosticState.value).put("LastStartup", JSONObject(report.toString())).toString() }.getOrDefault("{}")
        lastStartup = report.toString()
    }
    override val diagnostics: kotlinx.coroutines.flow.StateFlow<String> = diagnosticState
    @Volatile var service: ItomVpnService? = null
    val transportGate = MailProviderGate()
    override fun start(profile: ServerProfile, revision: Long) {
        if (!transportGate.startSession { startVpn(profile, revision) }) {
            machine.reject(profile.profileId, revision, profile.startupLines, "MAIL_PROVIDER_TEST_ACTIVE")
        }
    }

    private fun startVpn(profile: ServerProfile, revision: Long) {
        if (VpnService.prepare(context) != null) {
            machine.reject(profile.profileId, revision, profile.startupLines, "VPN_PERMISSION_REQUIRED"); return
        }
        val generation = machine.begin(profile.profileId, revision, profile.startupLines)
        clearDiagnostics(generation)
        recordStartup(generation, JSONObject().put("StartupStage", "PROFILE").put("SelectedLines", 0)
            .put("TotalLines", profile.startupLines).put("ElapsedMS", 0).toString())
        try {
            context.startForegroundService(Intent(context, ItomVpnService::class.java)
                .putExtra("generation", generation).putExtra("profile", profile.profileId).putExtra("revision", revision))
        } catch (_: RuntimeException) {
            recordStartup(generation, "{}", StartupOutcome.FAILED, "VPN_SERVICE_START_FAILED")
            machine.fail(generation, "VPN_SERVICE_START_FAILED")
        }
    }
    /** Transport handover must close the old TUN and IMAP sockets before opening
     * a new generation. Reuse the selected profile, credentials and app identity. */
    @Synchronized fun restartAfterHandover(expected: Long, profileId: String, revision: Long, totalLines: Int): Boolean {
        if (snapshot.value.generation != expected || snapshot.value.phase !in setOf(Phase.CONNECTING, Phase.CONNECTED)) return false
        val next = machine.begin(profileId, revision, totalLines)
        clearDiagnostics(next)
        recordStartup(next, JSONObject().put("StartupStage", "PROFILE").put("SelectedLines", 0)
            .put("TotalLines", totalLines).put("ElapsedMS", 0).toString())
        return try {
            context.startForegroundService(Intent(context, ItomVpnService::class.java)
                .putExtra("generation", next).putExtra("profile", profileId).putExtra("revision", revision))
            true
        } catch (_: RuntimeException) {
            recordStartup(next, "{}", StartupOutcome.FAILED, "VPN_HANDOVER_RESTART_FAILED")
            machine.fail(next, "VPN_HANDOVER_RESTART_FAILED")
            false
        }
    }
    override fun stop() {
        val generation = snapshot.value.generation
        clearDiagnostics(generation)
        service?.requestStop(generation) ?: machine.stop(generation)
    }
}
