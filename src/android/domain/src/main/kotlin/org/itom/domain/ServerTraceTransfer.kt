package org.itom.domain

import java.io.OutputStream
import java.util.Base64
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private const val CHUNK_BYTES = 128 * 1024
private const val MAX_TRACE_BYTES = 64L * 1024 * 1024

/** At most two in-flight requests. Commit strictly in order, even when a
 * later chunk returns first. The connected generation owns the whole file. */
suspend fun copyServerTrace(
    stream: OutputStream,
    current: () -> Boolean,
    call: suspend (String) -> String,
    progress: (Float) -> Unit
) = coroutineScope {
    suspend fun request(operation: String, id: String = "", offset: Long = 0): AdminReply {
        currentCoroutineContext().ensureActive()
        check(current())
        val raw = call(buildJsonObject {
            put("operation", operation)
            if (id.isNotEmpty()) {
                put("id", id)
                put("offset", offset)
            }
        }.toString())
        val response = AdminCodec.reply(raw)
        check(current() && response.ok)
        return response
    }
    val start = request("diagnostics_export")
    require(start.total in 1..MAX_TRACE_BYTES && start.id.isNotBlank())
    fun read(at: Long) = async {
        val chunk = request("diagnostics_chunk", start.id, at)
        require(chunk.id == start.id && chunk.total == start.total)
        val size = minOf(start.total - at, CHUNK_BYTES.toLong()).toInt()
        require(chunk.data.length <= ((size + 2) / 3) * 4)
        Base64.getDecoder().decode(chunk.data).also { require(it.size == size) }
    }
    var offset = 0L
    var next = read(0L)
    while (offset < start.total) {
        val first = next
        if (offset + CHUNK_BYTES < start.total) next = read(offset + CHUNK_BYTES)
        val data = first.await()
        currentCoroutineContext().ensureActive()
        check(current())
        stream.write(data)
        offset += data.size
        progress(offset.toFloat() / start.total)
    }
}
