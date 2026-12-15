package org.itom.domain

import kotlinx.serialization.json.*
import kotlin.test.*

class MailProviderDiagnosticsTest {
    @Test fun reservationCoversSetupAndDrain() {
        val gate = MailProviderGate()
        var connected = false
        assertTrue(gate.startSession { connected = true })
        assertFalse(gate.beginTest { !connected })
        assertTrue(gate.enterWorker { connected })
        connected = false
        assertFalse(gate.beginTest { !connected })
        gate.leaveWorker()
        assertTrue(gate.beginTest { !connected })
        assertFalse(gate.beginTest { true })
        assertFalse(gate.startSession { fail("VPN started during measurement") })
        assertFalse(gate.enterWorker { true })
        gate.endTest()
        assertTrue(gate.startSession { connected = true })
        assertTrue(connected)
    }

    @Test fun racingEntrypointsNeverOwnTransportTogether() {
        repeat(30) {
            val gate = MailProviderGate()
            val barrier = java.util.concurrent.CyclicBarrier(2)
            var connected = false
            var diagnostic = false
            val vpn = Thread { barrier.await(); gate.startSession { connected = true } }
            val test = Thread { barrier.await(); diagnostic = gate.beginTest { !connected } }
            vpn.start(); test.start(); vpn.join(); test.join()
            assertTrue(connected xor diagnostic)
        }
    }

    private val cells = buildList {
        for (size in listOf(64,4096,4097,32688,65536,262144)) for (spacing in listOf(0,100))
            for (p in listOf(1,2,4)) for (mode in listOf("fresh","reuse")) add(buildJsonObject {
                put("payload_bytes", size); put("spacing_ms", spacing); put("parallelism", p); put("connection", mode)
                put("planned", 3*p); put("attempts", 3*p); put("verified", 3*p); put("errors", 0)
                put("echo_p95_ms", 5+p); put("transaction_p95_ms", 15-p); put("goodput_bps", 1000*p)
                put("failure_counts", buildJsonObject {}); put("key", "PRIVATE")
                put("provider_control_reconnects_delta", 2); put("provider_ready_accounts_end", 8)
            })
    }

    private fun report(rows: List<JsonObject>, state: String = "complete", error: String? = null,
                       totals: JsonObjectBuilder.() -> Unit = {}): ProviderReport {
        val count = rows.count { it["planned"] == it["verified"] }
        return assertNotNull(ProviderReport.parse(buildJsonObject {
            put("state", state); error?.let { put("error", it) }; put("total_cases", 72)
            put("completed_cases", rows.size); put("skipped_cases", 72-rows.size)
            put("verified_cases", count); put("failed_cases", rows.size-count)
            put("verified_bytes_per_direction", rows.sumOf {
                it.getValue("payload_bytes").jsonPrimitive.int.toLong()*it.getValue("verified").jsonPrimitive.int
            })
            put("cases", JsonArray(rows)); put("account", "PRIVATE")
            put("lines", buildJsonArray { add(buildJsonObject { put("control_backpressure", true); put("user","PRIVATE") }) })
            put("recommendations", buildJsonArray { add(buildJsonObject { put("latency_case_index", 99999) }) })
            totals()
        }.toString()))
    }

    private fun ProviderReport.sizes(): List<Int> = (safe["recommendations"] as? JsonArray).orEmpty().map {
        it.jsonObject.getValue("payload_bytes").jsonPrimitive.int
    }

    @Test fun fullDistinctGridAcceptsVerifiedCasesAndComputesWinners() {
        val r = report(cells)
        assertTrue(r.comparable)
        assertEquals(72,r.ranking("goodput_bps", true).size)
        assertEquals(listOf(64,4096,4097,32688,65536,262144),r.sizes())
        assertFalse("PRIVATE" in r.export)
        assertFalse("99999" in r.export)
        assertTrue(r.lines.single()["control_backpressure"]!!.jsonPrimitive.boolean)
        assertEquals(2, r.rows.first().getValue("provider_control_reconnects_delta").jsonPrimitive.int)
        assertEquals(8, r.rows.first().getValue("provider_ready_accounts_end").jsonPrimitive.int)
        assertEquals(4,r.safe.getValue("recommendations").jsonArray.first().jsonObject["latency_case_index"]!!.jsonPrimitive.int)
        assertEquals(r.safe, ProviderReport.parse(r.export)?.safe)
    }

    @Test fun onlyEntireVerifiedSizesRankAfterBudgetCutoff() {
        for (bound in listOf("byte_limit","time_limit")) {
            val r = report(cells.take(13), "failed", bound)
            assertFalse(r.comparable); assertTrue(r.ranking("goodput_bps", true).isEmpty())
            assertEquals(listOf(64),r.sizes())
            assertTrue(report(cells.take(11),"failed",bound).sizes().isEmpty())
        }
        for ((state,error) in listOf("cancelled" to "cancelled","failed" to "integrity","failed" to "session_cleanup_failed")) {
            assertTrue(report(cells, state, error).sizes().isEmpty())
        }
        val integrity = buildJsonObject { put("integrity",1) }
        assertTrue(report(cells.toMutableList().apply { set(0, JsonObject(first()+("failure_counts" to integrity))) }).sizes().isEmpty())
    }

    @Test fun wrongShapeMissingCountsAndFailuresCannotQualify() {
        fun incorrect(change: JsonObject): ProviderReport {
            val rows=cells.toMutableList(); rows[0]=JsonObject(rows[0]+change)
            return report(rows)
        }
        for (change in listOf(
            buildJsonObject { put("spacing_ms", 50) }, buildJsonObject { put("payload_bytes",62) },
            buildJsonObject { put("connection","reuse") }, buildJsonObject { put("parallelism",3) },
            buildJsonObject { put("attempts",1);put("planned",1);put("verified",1) },
            buildJsonObject { put("verified",2) }, buildJsonObject { put("errors",1) },
            buildJsonObject { put("failure_counts",buildJsonObject { put("timeout",1) }) },
            buildJsonObject { put("failure_counts",buildJsonObject { put("PRIVATE",1) }) },
            buildJsonObject { put("errors",JsonNull) }, buildJsonObject { put("attempts","3") },
        )) {
            val r=incorrect(change)
            assertFalse(r.comparable)
            assertFalse(64 in r.sizes())
            assertFalse("PRIVATE" in r.export)
        }
        assertTrue(report(cells) { put("verified_cases",71) }.sizes().isEmpty())
        assertTrue(report(cells) { put("skipped_cases",1) }.sizes().isEmpty())
        assertTrue(report(cells) { put("failed_cases",JsonNull) }.sizes().isEmpty())
        assertTrue(report(cells) { put("verified_bytes_per_direction", 0) }.sizes().isEmpty())
        val forged = report(cells.take(2)) { put("total_cases", 2);put("skipped_cases",0);put("full_coverage",true) }
        assertFalse(forged.comparable)
        assertFalse(forged.safe.getValue("full_coverage").jsonPrimitive.boolean)
    }

    @Test fun summaryAndRowProofsMustAgreeEvenAfterABoundedStop() {
        assertTrue(report(cells.take(12)).sizes().isEmpty())
        val badSize = JsonObject(cells[12] + ("payload_bytes" to JsonPrimitive(65)))
        assertTrue(report(cells.take(12) + badSize, "failed", "byte_limit").sizes().isEmpty())
        val counts = buildJsonObject { put("timeout", 3) }
        val invalid = JsonObject(cells[12] + ("failure_counts" to counts))
        val batch = cells.take(12) + invalid
        // Every trial claims delivery even though the row includes three timeouts.
        assertTrue(report(batch, "failed", "time_limit").sizes().isEmpty())
        val honestSummary = report(batch, "failed", "time_limit") {
            put("verified_cases",12); put("failed_cases",1)
        }
        assertEquals(listOf(64),honestSummary.sizes())
    }

    @Test fun invalidReportsAndUntrustedErrors() {
        assertNull(ProviderReport.parse("{}"))
        assertNull(ProviderReport.parse("[]"))
        assertNull(ProviderReport.parse("""{"state":"new state"}"""))
        val failed = assertNotNull(ProviderReport.parse("""{"state":"failed","error":"password@host","stage":"mailbox/inbox","accounts":"password@host"}"""))
        assertFalse(failed.export.contains("password"))
        assertFalse(failed.export.contains("mailbox"))
        assertEquals("provider_error", failed.safe["error"]?.jsonPrimitive?.content)
        assertEquals("native_busy", ProviderReport.parse("""{"state":"failed","error":"native_busy"}""")?.safe?.get("error")?.jsonPrimitive?.content)
    }
}
