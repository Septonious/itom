package org.itom.domain

import java.io.ByteArrayOutputStream
import java.util.Base64
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.*
import kotlin.test.*
import org.junit.Test

class ServerTraceTransferTest {
    private val source = ByteArray(300_121) { (it * 31).toByte() }
    private fun response(raw: String, wrongId: Boolean = false): String {
        val request = Json.parseToJsonElement(raw).jsonObject
        return buildJsonObject {
            put("ok", true)
            put("id", if (wrongId) "other" else "snapshot")
            put("total", source.size)
            if (request.getValue("operation").jsonPrimitive.content == "diagnostics_chunk") {
                val offset = request.getValue("offset").jsonPrimitive.int
                val chunk = source.copyOfRange(offset, minOf(source.size, offset + 128 * 1024))
                put("data", Base64.getEncoder().encodeToString(chunk))
            }
        }.toString()
    }

    @Test fun outOfOrderReadsWriteInOrderWithBoundedConcurrency() = runTest {
        val output = ByteArrayOutputStream()
        var active = 0
        var peak = 0
        var progress = 0f
        copyServerTrace(output, { true }, { raw ->
            peak = maxOf(peak, ++active)
            delay(if (raw.contains("\"offset\":0")) 40 else 1)
            active--
            response(raw)
        }) { assertTrue(it > progress); progress = it }
        assertEquals(2, peak)
        assertEquals(1f, progress)
        assertContentEquals(source, output.toByteArray())
    }

    @Test fun generationChangeStopsBeforeWritingTheNextChunk() = runTest {
        val output = ByteArrayOutputStream()
        var connected = true
        assertFailsWith<IllegalStateException> {
            copyServerTrace(output, { connected }, { raw ->
                if ("offset" in raw) connected = false
                response(raw)
            }) {}
        }
        assertEquals(0, output.size())
    }

    @Test fun refusesMixedSnapshot() = runTest {
        assertFailsWith<IllegalArgumentException> {
            copyServerTrace(ByteArrayOutputStream(), { true }, { response(it, "offset" in it) }) {}
        }
        Unit
    }
}
