package org.itom.domain

import kotlinx.serialization.json.*

enum class DiagnosticLevel { INFO, WARNING, ERROR }

/** Codes are local classifications, never arbitrary IMAP provider responses. */
fun diagnosticLevel(code: String): DiagnosticLevel = when {
    code.isBlank() || code in setOf("OK", "CANCELED", "SESSION_SUPERSEDED") -> DiagnosticLevel.INFO
    code in setOf("TIMEOUT", "TRANSPORT_TIMEOUT", "TCP_OPEN_TIMEOUT", "IMAP_CONNECT_FAILED",
        "IO_OR_PROTOCOL_ERROR", "IMAP_MAILBOX_STATE_CHANGED", "IMAP_APPEND_OUTCOME_UNKNOWN", "IMAP_LIMIT", "CONTROL_QUEUE_LIMIT",
        "RECEIPT_WINDOW_LIMIT", "REMOTE_GC_INCOMPLETE", "JOURNAL_RECOVERY_REQUIRED",
        "COORDINATOR_NOT_READY", "CARRIER_REATTACH", "CARRIER_REKEY", "LANE_ROTATION_REQUIRED",
        "RATE_LIMIT", "READER_STALE", "OPEN_QUARANTINE", "GRANTS") -> DiagnosticLevel.WARNING
    else -> DiagnosticLevel.ERROR
}

fun JsonObject.field(name: String): String? = (get(name) as? JsonPrimitive)?.contentOrNull
fun JsonObject.objectField(name: String): JsonObject? = get(name) as? JsonObject

data class SocketCounts(val active: Int, val target: Int?, val maximum: Int?) {
    val band: Int get() = when {
        target == null || target == 0 -> 0
        active == target -> 1
        active * 2 < target -> 3
        else -> 2
    }
}

data class TransportDiagnostics(val root: JsonObject, val lines: List<JsonObject>) {
    fun socketCounts(phase: Phase, active: Int, configured: Int): SocketCounts {
        val live = phase == Phase.CONNECTED || phase == Phase.CONNECTING
        if (!live) return SocketCounts(0, null, null)
        if (root.field("GrantNegotiated") != "true") return SocketCounts(active.coerceAtLeast(0), null, null)
        val count = root.field("ConfiguredAccounts")?.toIntOrNull()?.takeIf { it in 1..20 }
            ?: configured.coerceIn(0, 20)
        val allocated = root.field("AllocatedAccounts")?.toIntOrNull()?.takeIf { it in 0..count }
        val maximum = (root.field("MaximumAllocatedAccounts")?.toIntOrNull()?.takeIf { it in (allocated ?: 0)..count } ?: allocated)?.times(4)
        val target = maximum?.let { max ->
            root.field("TargetSocketCapacity")?.toIntOrNull()?.takeIf { it in 0..max }
                ?: root.field("CellularDesiredAccounts")?.toIntOrNull()?.takeIf { it > 0 }?.coerceAtMost(allocated ?: max / 4)?.times(4) ?: allocated?.times(4) ?: max
        }
        return SocketCounts(active.coerceAtLeast(0), target, maximum)
    }
    /** Four physical IMAP sockets per allocated account. */
    fun assignedSocketCapacity(configuredAccounts: Int, fallback: Int): Int {
        root.field("AssignedSocketCapacity")?.toIntOrNull()?.takeIf { it in 0..4096 }?.let { return it }
        val allocated = root.field("AllocatedAccounts")?.toIntOrNull()?.takeIf { it in 0..configuredAccounts }
        if (allocated != null) return allocated * 4
        return fallback.coerceIn(0, 4096)
    }
    val assignedLines: List<JsonObject> get() = lines.filter {
        (it.field("TotalLines")?.toIntOrNull() ?: 0) > 0 || (it.field("ActiveLines")?.toIntOrNull() ?: 0) > 0
    }
    // A historic Stage="ready" is not evidence of readiness in this sample.
    val reportedActive: Int? get() = root.field("ActiveLines")?.toIntOrNull()
    val lineActive: Int? get() = if (lines.isNotEmpty() && lines.all { it.field("ActiveLines")?.toIntOrNull() != null })
        lines.sumOf { it.field("ActiveLines")!!.toInt() } else null
    fun consistent(metrics: Metrics): Boolean = reportedActive == metrics.activeLines &&
        root.field("TotalLines")?.toIntOrNull() == metrics.totalLines && lineActive == metrics.activeLines
    companion object {
        /** Live counters do not depend on event tracing. Preserve the recorded
         * provider evidence while replacing its Client with this session's sample. */
        fun withLiveSample(recorded: String, session: SessionSnapshot): String {
            if (session.phase !in setOf(Phase.CONNECTING, Phase.CONNECTED) || session.sampledAt == null) return recorded
            val sample = runCatching { Codec.json.parseToJsonElement(session.transport) as? JsonObject }.getOrNull()
                ?.takeIf { it["Lines"] is JsonArray } ?: return recorded
            val envelope = runCatching { Codec.json.parseToJsonElement(recorded) as? JsonObject }.getOrNull() ?: JsonObject(emptyMap())
            val current = envelope.toMutableMap()
            sample.objectField("Native")?.let { current["Native"] = it }
            current["Client"] = JsonObject(sample - "Native")
            return JsonObject(current).toString()
        }

        fun parse(text: String): TransportDiagnostics {
            val envelope = runCatching { Codec.json.parseToJsonElement(text) as? JsonObject }.getOrNull() ?: JsonObject(emptyMap())
            val root = envelope.objectField("Client")?.let { JsonObject(envelope + it) } ?: envelope
            val lines = (root["Lines"] as? JsonArray)?.mapNotNull { it as? JsonObject } ?: emptyList()
            return TransportDiagnostics(root, lines)
        }
    }
}
