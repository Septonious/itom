package org.itom.client

import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.file.Files
import java.util.zip.ZipInputStream
import kotlin.test.*
import org.junit.Test

class TraceExportTest {
    private val now = 800_000L
    private val marker = ".transport-trace.jsonl.epoch"
    private val token = "1234567890123456"
    private fun fixture(block: (File, File) -> Unit) {
        val root = Files.createTempDirectory("itom-trace").toFile()
        try {
            val directory = root.resolve("transport/profile1/transport").apply { mkdirs() }
            directory.resolve(marker).writeText(token)
            block(root, directory)
        } finally { root.deleteRecursively() }
    }

    private fun export(root: File): Map<String, String> {
        val bytes = ByteArrayOutputStream()
        exportTransportTrace(root, "profile1", "{}", bytes, token, now)
        val entries = linkedMapOf<String, String>()
        ZipInputStream(bytes.toByteArray().inputStream()).use { zip ->
            while (true) {
                val entry = zip.nextEntry ?: break
                entries[entry.name] = zip.readBytes().toString(Charsets.UTF_8)
            }
        }
        return entries
    }

    @Test fun exactRollingWindowAndOrderedRotation() = fixture { root, directory ->
        val names = (6 downTo 1).map { "transport-trace.jsonl.$it" } + "transport-trace.jsonl"
        fun row(ms: Long) = """{"SampledAtMS":$ms}""" + "\n"
        names.forEachIndexed { index, name ->
            directory.resolve(name).writeText(row(500000L) + row(500001L + index) + row(now) + row(now + 1) + "truncated")
        }
        directory.resolve("startup-trace.jsonl").writeText(row(now))
        val entries = export(root)
        assertEquals(names, entries.keys.filter { it.startsWith("transport-trace") })
        names.forEachIndexed { i, name -> assertEquals(row(500001L + i) + row(now), entries[name]) }
        assertFalse(entries.containsKey("startup-trace.jsonl"))
        assertTrue(entries.getValue("capture.json").contains("\"retention_target_seconds\":300"))
        assertEquals("{}", entries["diagnostics.json"])
    }

    @Test fun pickerAcrossReconnectFailsClosed() = fixture { root, directory ->
        assertEquals(token, traceEpoch(root, "profile1"))
        directory.resolve(marker).writeText("9876543210987654")
        assertFailsWith<IllegalArgumentException> { export(root) }
        directory.resolve(marker).delete()
        assertFailsWith<IllegalArgumentException> { export(root) }
    }

    @Test fun sessionResetRemovesOnlyTraces() = fixture { root, directory ->
        val second = root.resolve("transport/profile2/transport").apply { mkdirs() }
        for (dir in listOf(directory, second)) {
            for (file in listOf("transport-trace.jsonl.6", "startup-trace.jsonl", "transport-trace.jsonl", "ledger")) {
                dir.resolve(file).writeText("previous")
            }
        }
        clearTraceHistory(root)
        for (dir in listOf(directory, second)) assertEquals(listOf("ledger"), dir.list()?.toList())
        assertFailsWith<IllegalArgumentException> { traceEpoch(root, "../other") }
    }
}
