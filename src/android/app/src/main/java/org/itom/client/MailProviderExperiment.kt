package org.itom.client

import android.content.Context
import java.io.File
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import org.itom.client.backend.NativeBackend
import org.itom.domain.*
import org.itom.nativecore.mobile.Mobile
import org.itom.nativecore.mobile.MailProviderTest

internal data class MailProviderState(
    val busy: Boolean = false,
    val cancelling: Boolean = false,
    val report: ProviderReport? = null,
    val failure: String? = null,
    val profileId: String? = null,
    val profileName: String? = null,
    val revision: Long = 0,
)

/** Application-scoped so navigation and rotation only detach the observer. */
class MailProviderExperiment internal constructor(
    private val context: Context, private val vault: VaultStore,
    private val backend: NativeBackend, private val scope: CoroutineScope,
) {
    private val progress = MutableStateFlow(MailProviderState())
    internal val state = progress.asStateFlow()
    private var current: MailProviderTest? = null
    // SAF can return to a recreated activity, or after a new test starts.
    private var exportSelection: ProviderReport? = null
    @Synchronized internal fun selectExport(report: ProviderReport) { exportSelection = report }
    @Synchronized internal fun takeExport(): ProviderReport? =
        exportSelection.also { exportSelection = null }

    @Synchronized internal fun start(): Boolean {
        val config = vault.state.value
        val profile = config.selected ?: return false
        val id = profile.profileId
        if (config.loading || config.error != null || id in config.incompleteProfileIds) return false
        if (!backend.transportGate.beginTest { backend.snapshot.value.phase in setOf(Phase.OFF, Phase.ERROR) }) return false
        progress.value = MailProviderState(busy = true, profileId = id, profileName = profile.name, revision = config.revision)
        scope.launch(Dispatchers.IO) {
            var failure: String? = null
            try {
                val runtime = vault.runtime(id, config.revision)
                val dir = File(context.noBackupFilesDir, "transport/$id")
                val test = Mobile.newMailProviderTest(runtime.json, dir.absolutePath)
                val proceed = synchronized(this@MailProviderExperiment) {
                    current = test
                    !progress.value.cancelling
                }
                if (proceed) {
                    coroutineScope {
                        val observer = launch {
                            while (isActive) {
                                publish(test.snapshot())
                                delay(750)
                            }
                        }
                        try { test.run() } finally { observer.cancelAndJoin() }
                    }
                    publish(test.snapshot())
                    if (progress.value.report?.terminal != true) failure = "The test returned without a final report."
                } else {
                    test.cancel()
                    publish(test.snapshot())
                }
            } catch (e: CancellationException) { throw e }
            catch (e: DomainError) {
                failure = when(e.code) {
                    "CONFIG_CHANGED" -> "Profile changed before the test started."
                    "VAULT_UNAVAILABLE" -> "The profile vault is unavailable."
                    else -> "Check the selected profile and its mail credentials."
                }
            } catch (e: Exception) {
                failure = when (e.message) {
                    "MAIL_PROVIDER_TEST_CONFIG" -> "The selected profile is unsuitable for an authenticated mail test."
                    "MAIL_PROVIDER_TEST_DNS" -> "The selected profile's resolver configuration is invalid."
                    else -> "The provider test could not finish. Check the profile and mail connectivity."
                }
            }
            finally {
                synchronized(this@MailProviderExperiment) {
                    current = null
                    backend.transportGate.endTest()
                    progress.update { it.copy(busy = false, cancelling = false, failure = failure) }
                }
            }
        }
        return true
    }

    private fun publish(raw: String) {
        val safe = ProviderReport.parse(raw) ?: return
        progress.update { it.copy(report = safe) }
    }

    @Synchronized internal fun cancel() {
        if (!progress.value.busy || progress.value.cancelling) return
        progress.update { it.copy(cancelling = true) }
        val run = current ?: return
        scope.launch(Dispatchers.IO) { run.cancel() }
    }
}
