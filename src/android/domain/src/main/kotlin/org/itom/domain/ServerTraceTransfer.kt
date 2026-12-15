package org.itom.domain

import java.io.OutputStream
import java.security.MessageDigest
import java.text.NumberFormat
import java.util.ArrayDeque
import java.util.Base64
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private const val INITIAL_BYTES = 64 * 1024
private const val LEGACY_BYTES = 128 * 1024
private const val MAX_CHUNK_BYTES = 256 * 1024
private const val MAX_TRACE_BYTES = 64L * 1024 * 1024

enum class TracePhase { PREPARING, DOWNLOADING, CHECKING, SAVING }
data class TraceProgress(val phase: TracePhase, val written: Long = 0, val total: Long = 0) {
    // At 64 MiB a Float cannot distinguish the final several byte counts.
    val downloadFraction: Float?
        get() = if (phase == TracePhase.DOWNLOADING && total > 0 && written in 0 until total)
            (written.toDouble() / total).toFloat().coerceAtMost(Math.nextDown(1f)) else null

    fun downloadLabel(formatSize: (Long) -> String): String? {
        if (downloadFraction == null) return null
        val sent = formatSize(written)
        val size = formatSize(total)
        val remaining = total - written
        if (written > 0 && (remaining <= MAX_CHUNK_BYTES || sent == size)) {
            return if (remaining == 1L) "1 byte remaining" else "${NumberFormat.getIntegerInstance().format(remaining)} bytes remaining"
        }
        return "$sent of $size"
    }
}

private fun decodeChunk(reply: AdminReply, expected: Int): ByteArray {
    require(reply.data.length == ((expected + 2) / 3) * 4)
    return Base64.getDecoder().decode(reply.data).also { require(it.size == expected) }
}

private fun String.isLowerHex(size: Int) = length == size && all { it in '0'..'9' || it in 'a'..'f' }

private data class TraceBlock(val at: Long, val bytes: ByteArray, val nanos: Long)

private fun nextLength(size: Int, elapsedNanos: Long, limit: Int): Int = when {
    elapsedNanos < 500_000_000L -> minOf(size * 4, limit)
    elapsedNanos < 2_000_000_000L -> minOf(size * 2, limit)
    elapsedNanos >= 14_000_000_000L -> maxOf(size / 2, INITIAL_BYTES)
    elapsedNanos > 5_000_000_000L -> minOf(size, maxOf(LEGACY_BYTES, size / 2))
    else -> size
}

/** Two ordered reads at most. Older servers return metadata only and always
 * send 128 KiB chunks. Return only after the destination has flushed and closed successfully. */
suspend fun copyServerTrace(
    openDestination: () -> OutputStream,
    current: () -> Boolean,
    call: suspend (String) -> String,
    monotonicNanos: () -> Long = System::nanoTime,
    progress: (TraceProgress) -> Unit
) = coroutineScope {
    suspend fun checkSession() {
        currentCoroutineContext().ensureActive()
        check(current())
    }
    suspend fun request(operation: String, id: String = "", offset: Long = 0, length: Int = 0): AdminReply {
        checkSession()
        val raw = call(buildJsonObject {
            put("operation", operation)
            if (id.isEmpty()) {
                // Older servers accept this existing optional field and ignore it.
                put("text", "ranges-v1")
            } else {
                put("id", id)
                put("offset", offset)
                if (length != 0) put("length", length)
            }
        }.toString())
        checkSession()
        return AdminCodec.reply(raw).also { check(it.ok) }
    }
    progress(TraceProgress(TracePhase.PREPARING))
    val started = monotonicNanos()
    val start = request("diagnostics_export")
    require(start.total in 1..MAX_TRACE_BYTES && start.id.isLowerHex(32))
    val ranged = start.chunk_bytes != 0
    var length = LEGACY_BYTES
    val digest = if (ranged) MessageDigest.getInstance("SHA-256") else null
    val initial = if (ranged) {
        require(start.chunk_bytes in INITIAL_BYTES..MAX_CHUNK_BYTES && start.offset == 0L)
        require(start.sha256.isLowerHex(64))
        // Creation includes ZIP compression. A slow creation is insufficient
        // evidence for using smaller ranges than a legacy client.
        length = minOf(start.chunk_bytes, if (monotonicNanos() - started < 500_000_000L) MAX_CHUNK_BYTES else LEGACY_BYTES)
        decodeChunk(start, minOf(start.total, INITIAL_BYTES.toLong()).toInt())
    } else {
        require(start.sha256.isEmpty() && start.data.isEmpty() && start.offset == null)
        null
    }

    checkSession()
    openDestination().use { stream ->
        var written = 0L
        suspend fun write(data: ByteArray) {
            checkSession()
            stream.write(data)
            digest?.update(data)
            written += data.size
            if (written < start.total) progress(TraceProgress(TracePhase.DOWNLOADING, written, start.total))
        }
        progress(TraceProgress(TracePhase.DOWNLOADING, 0, start.total))
        if (initial != null) write(initial)

        var scheduled = written
        val pending = ArrayDeque<Deferred<TraceBlock>>(2)
        while (written < start.total) {
            while (pending.size < 2 && scheduled < start.total) {
                val at = scheduled
                val window = length
                val expected = minOf(start.total - at, window.toLong()).toInt()
                pending.addLast(async {
                    val before = monotonicNanos()
                    val part = request("diagnostics_chunk", start.id, at, if (ranged) window else 0)
                    require(part.id == start.id && part.total == start.total)
                    if (ranged) require(part.offset == at)
                    TraceBlock(at, decodeChunk(part, expected), monotonicNanos() - before)
                })
                scheduled += expected
            }
            val block = pending.removeFirst().await()
            check(block.at == written)
            write(block.bytes)
            if (ranged && block.bytes.size >= INITIAL_BYTES)
                length = nextLength(block.bytes.size, block.nanos, start.chunk_bytes)
        }

        progress(TraceProgress(TracePhase.CHECKING, written, start.total))
        checkSession()
        check(written == start.total)
        if (digest != null) {
            val expected = ByteArray(32) { start.sha256.substring(it * 2, it * 2 + 2).toInt(16).toByte() }
            check(MessageDigest.isEqual(expected, digest.digest()))
        }
        progress(TraceProgress(TracePhase.SAVING, written, start.total))
        stream.flush()
    }
    checkSession()
}
