package org.itom.client

import java.io.File
import java.io.FileInputStream
import java.io.OutputStream
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull

private const val TRACE_LIMIT = 16L * 1024 * 1024
private const val TRACE_WINDOW_MS = 300_000L
private const val TRACE_NAME = "transport-trace.jsonl"
private val traceNames = (6 downTo 1).map { "$TRACE_NAME.$it" } + TRACE_NAME

private fun traceDirectory(root: File, profile: String): File {
    require(Regex("[A-Za-z0-9_-]{1,64}").matches(profile))
    val base = File(root, "transport").canonicalFile
    val directory = File(base, "$profile/transport")
    require(directory.canonicalFile == directory)
    return directory
}

internal fun traceEpoch(root: File, profile: String): String? {
    val directory = traceDirectory(root, profile)
    val file = File(directory, ".$TRACE_NAME.epoch")
    if (file.canonicalFile != file || file.length() !in 16L..64L) return null
    return file.readText().takeIf { it.length in 16..64 }
}

// The service owns the lifecycle mutex here. Only remove known diagnostic
// files. Keep the durable publication ledger and all profile material.
internal fun clearTraceHistory(root: File) {
    val base = File(root, "transport")
    if (base.canonicalFile != base.absoluteFile) return
    base.listFiles()?.forEach { profile ->
        if (!Regex("[A-Za-z0-9_-]{1,64}").matches(profile.name)) return@forEach
        val directory = runCatching { traceDirectory(root, profile.name) }.getOrNull() ?: return@forEach
        File(directory, ".$TRACE_NAME.epoch").delete()
        for (name in traceNames) {
            File(directory, name).delete()
            File(directory, name.replace("transport-", "startup-")).delete()
        }
    }
}

// Pin descriptors and lengths before streaming. An epoch change during
// selection invalidates the whole set, even if a replacement reused the path.
internal fun exportTransportTrace(
    root: File, profile: String?, report: String, output: OutputStream,
    epoch: String? = profile?.let { traceEpoch(root, it) },
    now: Long = System.currentTimeMillis(),
) {
    val sources = mutableListOf<Triple<String, FileInputStream, Long>>()
    try {
        if (profile != null) {
            require(epoch != null && epoch == traceEpoch(root, profile))
            val directory = traceDirectory(root, profile)
            for (name in traceNames) {
                val file = File(directory, name)
                require(file.canonicalFile == file)
                val stream = try { FileInputStream(file) } catch (e: java.io.FileNotFoundException) {
                    if (file.exists()) throw e else continue
                }
                sources += Triple(name, stream, stream.channel.size().coerceAtMost(TRACE_LIMIT))
            }
            require(epoch == traceEpoch(root, profile))
        }
        ZipOutputStream(output).use { zip ->
            zip.putNextEntry(ZipEntry("diagnostics.json"))
            zip.write(report.toByteArray()); zip.closeEntry()
            zip.putNextEntry(ZipEntry("capture.json"))
            zip.write("""{"schema":1,"live_snapshot_best_effort":true,"trace_files":${sources.size},"startup_trace_files":0,"transport_trace_files":${sources.size},"retention_target_seconds":300,"trace_file_byte_cap":16777216,"trace_rotations":6,"plaintext_payload":false}""".toByteArray())
            zip.closeEntry()
            for ((name, stream, size) in sources) {
                zip.putNextEntry(ZipEntry(name))
                val reader = stream.bufferedReader()
                var remaining = size
                while (remaining > 0) {
                    val row = reader.readLine() ?: break
                    val bytes = row.toByteArray()
                    remaining -= bytes.size + 1L
                    if (remaining < 0 || bytes.size > 128 * 1024) break
                    val stamp = runCatching {
                        Json.parseToJsonElement(row).jsonObject["SampledAtMS"]?.jsonPrimitive?.longOrNull
                    }.getOrNull() ?: continue
                    if (stamp <= now - TRACE_WINDOW_MS || stamp > now) continue
                    zip.write(bytes)
                    zip.write(10)
                }
                zip.closeEntry()
            }
        }
    } finally {
        sources.forEach { runCatching { it.second.close() } }
    }
}
