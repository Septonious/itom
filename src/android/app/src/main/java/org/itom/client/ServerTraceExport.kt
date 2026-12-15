package org.itom.client

import android.content.ContentResolver
import android.net.Uri
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.itom.domain.*

data class ExportStatus(val generation: Long, val running: Boolean, val progress: TraceProgress?, val message: String)

/** Owned by AppGraph. Only the current authenticated VPN may fetch chunks.
 * Neither an Activity nor a tab's composition is retained during the copy. */
class ServerTraceExport(
    private val scope: CoroutineScope,
    private val backend: SessionBackend,
    private val resolver: ContentResolver
) {
    private val state = MutableStateFlow<ExportStatus?>(null)
    val status = state.asStateFlow()

    @Synchronized fun start(destination: Uri, generation: Long) {
        if (state.value?.running == true) return
        fun current(): Boolean = backend.snapshot.value.let { it.generation == generation && it.phase == Phase.CONNECTED }
        val running = ExportStatus(generation, true, TraceProgress(TracePhase.PREPARING), "Preparing server diagnostics")
        state.value = running
        scope.launch(Dispatchers.IO) {
            try {
                check(current())
                copyServerTrace({ checkNotNull(resolver.openOutputStream(destination, "wt")) }, ::current, backend::adminCall) {
                    val label = when (it.phase) {
                        TracePhase.PREPARING -> "Preparing server diagnostics"
                        TracePhase.DOWNLOADING -> "Downloading server diagnostics"
                        TracePhase.CHECKING -> "Checking the archive"
                        TracePhase.SAVING -> "Finishing the file"
                    }
                    state.value = running.copy(progress = it, message = label)
                }
                currentCoroutineContext().ensureActive()
                check(current())
                state.value = ExportStatus(generation, false, null, "Server diagnostics saved")
            } catch (e: CancellationException) {
                state.value = null
                throw e
            } catch (_: Exception) {
                state.value = ExportStatus(generation, false, null, "Export incomplete. Discard the partial file and retry while connected.")
            }
        }
    }
}
