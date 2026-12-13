package org.itom.client

import android.content.ContentResolver
import android.net.Uri
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import org.itom.domain.*

data class ExportStatus(val generation: Long, val running: Boolean, val progress: Float, val message: String)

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
        val running = ExportStatus(generation, true, 0f, "Saving server diagnostics")
        state.value = running
        scope.launch(Dispatchers.IO) {
            try {
                check(current())
                checkNotNull(resolver.openOutputStream(destination, "wt")).use { stream ->
                    copyServerTrace(stream, ::current, backend::adminCall) {
                        state.value = running.copy(progress = it)
                    }
                }
                state.value = ExportStatus(generation, false, 1f, "Server diagnostics saved")
            } catch (e: CancellationException) {
                state.value = null
                throw e
            } catch (_: Exception) {
                state.value = ExportStatus(generation, false, 0f, "Export incomplete. Discard the partial file and retry while connected.")
            }
        }
    }
}
