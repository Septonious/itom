package org.itom.domain

import kotlinx.serialization.json.*

/** Only measurement numbers and protocol enums enter the export. Never retain
 * the runtime document, a server reply, a mailbox name, or a native error message. */
class ProviderReport private constructor(val safe: JsonObject) {
    val state: String get() = safe.getValue("state").jsonPrimitive.content
    val terminal: Boolean get() = state in setOf("complete", "failed", "cancelled")
    val rows: List<JsonObject> get() = safe["cases"]?.jsonArray.orEmpty().map { it.jsonObject }
    val lines: List<JsonObject> get() = safe["lines"]?.jsonArray.orEmpty().map { it.jsonObject }
    val export: String get() = Codec.json.encodeToString(JsonObject.serializer(), safe)

    val comparable: Boolean get() = safe["full_coverage"]?.jsonPrimitive?.booleanOrNull == true

    fun ranking(metric: String, descending: Boolean): List<JsonObject> {
        if (!comparable) return emptyList()
        val eligible = rows.filter { it.number(metric) > 0 }
        return if (descending) eligible.sortedByDescending { it.number(metric) }
        else eligible.sortedBy { it.number(metric) }
    }

    companion object {
        // Matches the native RC19 grid. A prospective change to this geometry
        // requires a matching decoder and qualification fixture.
        private val sizes = listOf(64, 4096, 4097, 32688, 65536, 262144)
        private val parallel = listOf(1, 2, 4)
        private val spacing = listOf(0, 100)
        private val connections = listOf("fresh", "reuse")
        private val settings = buildSet {
            for (p in parallel) for (s in spacing) for (c in connections) add(Triple(p,s,c))
        }
        private val failureTypes = listOf("integrity", "cancelled", "timeout", "closed", "transfer")

        private fun clearedCase(row: JsonObject): Boolean {
            val p = row.integer("parallelism")
            val counts = row["failure_counts"] as? JsonObject ?: return false
            return p in parallel && row.integer("planned") == 3*p && row.integer("attempts") == 3*p &&
                row.integer("verified") == 3*p && row.integer("errors") == 0 &&
                counts.all { (_,v) -> (v as? JsonPrimitive)?.intOrNull == 0 } &&
                row.number("goodput_bps") > 0 && row.number("transaction_p95_ms") > 0
        }

        /** Compute indices locally after checking coverage, rather than trusting
         * a native best-case index from a different matrix or an incomplete run. */
        private fun measuredSelections(report: JsonObject): JsonArray = buildJsonArray {
            val state = report["state"]?.jsonPrimitive?.content
            val stop = report["error"]?.jsonPrimitive?.content
            val usable = (state == "complete" && stop == null) ||
                (state == "failed" && stop in setOf("byte_limit", "time_limit"))
            if (!usable || (state == "complete" && report.integer("skipped_cases") != 0)) return@buildJsonArray
            val cases = (report["cases"] as? JsonArray)?.map { it.jsonObject } ?: return@buildJsonArray
            val n = cases.size
            if (cases.any { it.integer("verified") !in 0..12 || it.integer("payload_bytes") !in sizes }) return@buildJsonArray
            val bytes = cases.sumOf { it.integer("verified").toLong() * it.integer("payload_bytes") }
            if (report.integer("verified_bytes_per_direction").toLong() != bytes) return@buildJsonArray
            val verifiedCount = cases.count(::clearedCase)
            if (n > 72 || report.integer("total_cases") != 72 || report.integer("completed_cases") != n ||
                report.integer("skipped_cases") != 72-n || report.integer("verified_cases") != verifiedCount ||
                report.integer("failed_cases") != n-verifiedCount) return@buildJsonArray
            if (cases.any {
                    val counts = it["failure_counts"] as? JsonObject
                    listOf("integrity", "cancelled").any { reason -> counts?.get(reason)?.jsonPrimitive?.intOrNull?.let { v -> v != 0 } == true }
                }) return@buildJsonArray
            val groups = cases.withIndex().groupBy { it.value.integer("payload_bytes") }
            for (size in sizes) {
                val group = groups[size] ?: continue
                if (group.size != settings.size || !group.all { clearedCase(it.value) }) continue
                val observed = group.map {
                    val row = it.value
                    Triple(row.integer("parallelism"), row.integer("spacing_ms"), row["connection"]?.jsonPrimitive?.content)
                }.toSet()
                if (observed != settings) continue
                add(buildJsonObject {
                    put("payload_bytes", size)
                    put("latency_case_index", group.minBy { it.value.number("transaction_p95_ms") }.index)
                    put("goodput_case_index", group.maxBy { it.value.number("goodput_bps") }.index)
                })
            }
        }
        private val states = setOf("ready", "starting", "testing", "complete", "failed", "cancelled")
        private val stages = setOf("PROFILE", "STORAGE", "NOISE", "CONTROL_BOOTSTRAP", "GRANT", "DNS",
            "ROLE_ATTACH", "PEER_VERIFY", "PATH", "READY", "matrix", "finished")
        private val failures = setOf("invalid_profile", "startup_failed", "cancelled", "time_limit", "byte_limit",
            "session_unavailable", "session_cleanup_failed", "no_verified_cases", "native_busy", "integrity", "resolver_config")
        private val lineFields = listOf("slot", "imap_latency_ms", "append_completion_ms", "data_appends",
            "control_appends", "data_mime_bytes", "control_mime_bytes", "writer_reconnects", "control_reconnects",
            "empty_control_fetches", "control_backpressure", "storage_pressure")
        private val caseFields = listOf("index", "payload_bytes", "spacing_ms", "parallelism", "attempts", "verified", "errors",
            "echo_min_ms", "echo_p50_ms", "echo_p95_ms", "echo_max_ms",
            "planned", "open_samples", "transaction_min_ms", "transaction_p50_ms", "transaction_p95_ms", "transaction_max_ms", "open_min_ms", "open_p50_ms", "open_p95_ms", "open_max_ms", "goodput_bps", "elapsed_ms",
            "provider_data_appends_delta", "provider_control_appends_delta", "provider_data_mime_bytes_delta",
            "provider_control_mime_bytes_delta", "provider_writer_reconnects_delta", "provider_control_reconnects_delta",
            "provider_guard_activations_delta", "provider_guard_recoveries_delta", "provider_delivery_epoch_resets_delta",
            "provider_counter_resets", "provider_ready_accounts_start", "provider_ready_accounts_end",
            "provider_backpressured_accounts_start", "provider_backpressured_accounts_end",
            "provider_storage_pressure_accounts_start", "provider_storage_pressure_accounts_end")
        private fun JsonObjectBuilder.numbers(row: JsonObject, keys: List<String>) {
            for (key in keys) {
                val value = row[key] as? JsonPrimitive ?: continue
                if (!value.isString && value.doubleOrNull?.let { it.isFinite() && it >= 0 } == true) put(key, value)
            }
        }
        private fun JsonObjectBuilder.rows(raw: JsonObject, key: String, fields: List<String>) {
            val list = raw[key] as? JsonArray ?: return
            put(key, buildJsonArray {
                for (entry in list) {
                    val row = entry as? JsonObject ?: continue
                    add(buildJsonObject {
                        numbers(row, fields)
                        if (key == "lines") for (name in listOf("allocated", "ready", "imap_latency_fresh", "control_backpressure", "storage_pressure")) {
                            val v = row[name] as? JsonPrimitive ?: continue
                            if (!v.isString && v.booleanOrNull != null) put(name, v)
                        }
                        if (key == "cases") (row["failure_counts"] as? JsonObject)?.let { counts ->
                            put("failure_counts", buildJsonObject {
                                for ((key, value) in counts) {
                                    val count = (value as? JsonPrimitive)?.takeUnless { it.isString }?.intOrNull
                                    if (key in failureTypes) {
                                        // Preserve a disqualifying sentinel for malformed integrity/cancel evidence.
                                        put(key, count?.takeIf { it >= 0 } ?: 1)
                                    } else if (count != 0) put("other", 1)
                                }
                            })
                        }
                        val mode = (row["connection"] as? JsonPrimitive)?.content
                        if (mode == "reuse" || mode == "fresh") put("connection", mode)
                    })
                }
            })
        }

        fun parse(text: String): ProviderReport? {
            if (text.length > 2_000_000) return null
            val obj = runCatching { Codec.json.parseToJsonElement(text) as? JsonObject }.getOrNull() ?: return null
            val state = (obj["state"] as? JsonPrimitive)?.content?.takeIf { it in states } ?: return null
            val projected = buildJsonObject {
                put("state", state)
                if ((obj["matrix_order"] as? JsonPrimitive)?.content == "rotating-size-v1") put("matrix_order", "rotating-size-v1")
                val stage = (obj["stage"] as? JsonPrimitive)?.content
                if (stage != null && stage in stages) put("stage", stage)
                numbers(obj, listOf("completed_cases", "total_cases", "elapsed_ms", "verified_cases", "failed_cases", "skipped_cases",
                    "time_limit_ms", "byte_limit_per_direction", "verified_bytes_per_direction", "accounts"))
                val errorCode = (obj["error"] as? JsonPrimitive)?.content
                if (!errorCode.isNullOrEmpty()) put("error", if (errorCode in failures) errorCode else "provider_error")
                rows(obj, "cases", caseFields)
                rows(obj, "lines", lineFields)
            }
            return ProviderReport(buildJsonObject {
                projected.forEach { (key, value) -> put(key, value) }
                val selections = measuredSelections(projected)
                if (selections.isNotEmpty()) put("recommendations", selections)
                if (state in setOf("complete", "failed", "cancelled")) {
                    put("full_coverage", state == "complete" && projected["error"] == null &&
                        projected.integer("verified_cases") == 72 && selections.size == sizes.size)
                }
            })
        }
    }
}

private fun JsonObject.number(name: String): Double = (get(name) as? JsonPrimitive)?.doubleOrNull ?: Double.NaN

private fun JsonObject.integer(name: String): Int = (get(name) as? JsonPrimitive)?.intOrNull ?: -1
