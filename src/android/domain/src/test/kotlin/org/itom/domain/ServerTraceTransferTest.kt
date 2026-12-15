package org.itom.domain

import java.io.ByteArrayOutputStream
import java.io.IOException
import java.security.MessageDigest
import java.util.Base64
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.*
import kotlin.test.*
import org.junit.Test

class ServerTraceTransferTest {
    private val source = ByteArray(1_423_858) { (it * 31).toByte() }
    private val id = "0123456789abcdef0123456789abcdef"
    private val sha = MessageDigest.getInstance("SHA-256").digest(source).joinToString("") { "%02x".format(it) }

    private fun response(raw: String, ranged: Boolean): JsonObject {
        val q = Json.parseToJsonElement(raw).jsonObject
        val first = q.getValue("operation").jsonPrimitive.content == "diagnostics_export"
        return buildJsonObject {
            put("ok", true)
            put("id", id)
            put("total", source.size)
            if (first) {
                assertEquals("ranges-v1", q.getValue("text").jsonPrimitive.content)
                if (!ranged) return@buildJsonObject
                put("chunk_bytes", 256 * 1024)
                put("sha256", sha)
            } else assertEquals(id, q.getValue("id").jsonPrimitive.content)
            val offset = if (first) 0 else q.getValue("offset").jsonPrimitive.int
            val window = if (first) 64 * 1024 else if (ranged) q.getValue("length").jsonPrimitive.int else {
                assertFalse("length" in q)
                128 * 1024
            }
            assertTrue(window in 65536..262144)
            if (ranged) put("offset", offset)
            val part = source.copyOfRange(offset, minOf(source.size, offset + window))
            put("data", Base64.getEncoder().encodeToString(part))
        }
    }

    @Test fun compatibleBoundedOrderedDownloads() = runTest {
        for (ranged in listOf(false, true)) {
            var closed = false
            val output = object : ByteArrayOutputStream() { override fun close() { closed = true } }
            var active = 0
            var peak = 0
            var calls = 0
            val steps = mutableListOf<TraceProgress>()
            copyServerTrace({ output }, { true }, { raw ->
                calls++
                peak = maxOf(peak, ++active)
                delay(if (raw.contains("\"offset\":0") || raw.contains("\"offset\":65536")) 40 else 1)
                active--
                response(raw, ranged).toString()
            }) {
                assertFalse(closed)
                if (it.phase == TracePhase.DOWNLOADING) {
                    assertEquals(output.size().toLong(), it.written)
                    assertTrue(it.written < it.total)
                }
                steps += it
            }
            assertEquals(2, peak)
            assertTrue(closed)
            assertEquals(TracePhase.PREPARING, steps.first().phase)
            assertEquals(listOf(TracePhase.CHECKING, TracePhase.SAVING), steps.takeLast(2).map { it.phase })
            assertEquals(source.size.toLong(), steps.last().written)
            assertContentEquals(source, output.toByteArray())
            if (ranged) assertTrue(calls < 12) else assertEquals(12, calls)
        }
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test fun repeatedRpcLatencyAndSlowLinkAdaptation() = runTest {
        // Only RPC turnaround is modelled here. Payload bandwidth and ZIP
        // creation on a real link are additional costs.
        for ((ranged, latency, expected) in listOf(
            Triple(false, 220L, 12), Triple(true, 220L, 7), Triple(true, 5500L, 12), Triple(true, 15000L, 20)
        )) {
            var calls = 0
            val lengths = mutableListOf<Int>()
            val begin = testScheduler.currentTime
            val output = ByteArrayOutputStream()
            copyServerTrace({ output }, { true }, { raw ->
                calls++
                delay(latency)
                if (ranged && "offset" in raw) {
                    lengths += Json.parseToJsonElement(raw).jsonObject.getValue("length").jsonPrimitive.int
                }
                response(raw, ranged).toString()
            }, { testScheduler.currentTime * 1_000_000 }) {}
            assertContentEquals(source, output.toByteArray())
            if (ranged && latency == 5500L) assertTrue(lengths.all { it == 128 * 1024 })
            if (ranged && latency == 15000L) {
                assertEquals(listOf(128 * 1024, 128 * 1024), lengths.take(2))
                assertTrue(lengths.drop(2).all { it == 64 * 1024 })
            }
            assertEquals(expected, calls)
            // One creation RPC, then up to two concurrent readers per round.
            val rounds = 1 + (expected - 1 + 1) / 2
            assertEquals(rounds * latency, testScheduler.currentTime - begin)
        }
    }

    @Test fun lastPartialWriteDoesNotRoundToComplete() {
        val total = 64L * 1024 * 1024
        assertTrue(TraceProgress(TracePhase.DOWNLOADING, total - 1, total).downloadFraction!! < 1f)
        assertNull(TraceProgress(TracePhase.SAVING, total, total).downloadFraction)
    }

    @Test fun finalByteLabelSurvivesShortSizeRounding() {
        val total = 16_842_753L
        fun label(written: Long, formatter: (Long) -> String) =
            TraceProgress(TracePhase.DOWNLOADING, written, total).downloadLabel(formatter)
        assertEquals("1 byte remaining", label(total - 1) { "17 MB" })
        assertEquals("2 bytes remaining", label(total - 2) { it.toString() })
        // A formatter may collide even before the last request.
        val outsideFinalRange = 300_000L
        val remaining = java.text.NumberFormat.getIntegerInstance().format(outsideFinalRange)
        assertEquals("$remaining bytes remaining", label(total - outsideFinalRange) { "17 MB" })
        assertEquals("0 of $total", label(0) { it.toString() })
        assertNull(TraceProgress(TracePhase.SAVING, total, total).downloadLabel { error("must not format") })
    }

    @Test fun ambiguousTransportOrAuthorizationFailureNeverRetriesARange() = runTest {
        for (denied in listOf(false, true)) {
            val offsets = mutableListOf<Int>()
            val steps = mutableListOf<TraceProgress>()
            assertFails {
                copyServerTrace({ ByteArrayOutputStream() }, { true }, { raw ->
                    val q = Json.parseToJsonElement(raw).jsonObject
                    val offset = q["offset"]?.jsonPrimitive?.int
                    if (offset == null) response(raw, true).toString() else {
                        offsets += offset
                        delay(1)
                        if (!denied) throw DomainError("ADMIN_CONNECTION_FAILED")
                        """{"ok":false,"error":"ADMIN_ACCESS_DENIED"}"""
                    }
                }, { 0L }) { steps += it }
            }
            assertTrue(offsets.size in 1..2)
            assertEquals(offsets.distinct(), offsets)
            assertTrue(offsets.all { it == 65_536 || it == 327_680 })
            assertTrue(steps.none { it.phase == TracePhase.SAVING || it.phase == TracePhase.CHECKING })
        }
    }

    @Test fun generationChangeStopsBeforeWritingTheNextChunk() = runTest {
        val output = ByteArrayOutputStream()
        var connected = true
        assertFailsWith<IllegalStateException> {
            copyServerTrace({ output }, { connected }, { raw ->
                if ("offset" in raw) connected = false
                response(raw, false).toString()
            }) {}
        }
        assertEquals(0, output.size())
    }

    @Test fun refusesChangedIdOffsetSizeAndBadDigest() = runTest {
        for (badField in listOf("id", "offset", "total", "data", "sha256", "chunk_bytes")) {
            val steps = mutableListOf<TracePhase>()
            assertFails {
                copyServerTrace({ ByteArrayOutputStream() }, { true }, { raw ->
                    val reply = response(raw, true)
                    val header = "offset" !in raw
                    if (header != (badField == "sha256" || badField == "chunk_bytes")) reply.toString() else JsonObject(
                        reply + (badField to when (badField) {
                            "sha256" -> JsonPrimitive("0".repeat(64))
                            "id" -> JsonPrimitive(id.reversed())
                            "data" -> JsonPrimitive("!!!=")
                            else -> JsonPrimitive(-1)
                        })
                    ).toString()
                }) { steps += it.phase }
            }
            assertFalse(TracePhase.SAVING in steps, badField)
        }
    }

    @Test fun flushCloseCancellationAndGenerationAreTerminal() = runTest {
        for (failure in listOf("write", "flush", "close", "logout", "cancel")) {
            var connected = true
            var closed = false
            val output = object : ByteArrayOutputStream() {
                override fun write(b: ByteArray) {
                    if (failure == "write") throw IOException()
                    super.write(b)
                }
                override fun flush() {
                    if (failure == "flush") throw IOException()
                }
                override fun close() {
                    closed = true
                    if (failure == "close") throw IOException()
                    if (failure == "logout") connected = false
                }
            }
            val error = assertFails {
                copyServerTrace({ output }, { connected }, { raw ->
                    if (failure == "cancel" && "offset" in raw) throw CancellationException()
                    response(raw, false).toString()
                }) {}
            }
            assertTrue(closed)
            if (failure == "cancel") assertIs<CancellationException>(error)
        }
    }
}
