package org.itom.domain

import kotlin.test.*

class DiagnosticsTest {
    @Test fun liveHomeUsesNegotiatedMaximumAcrossChanges() {
        val fields = """{"GrantNegotiated":true,"ConfiguredAccounts":15,"AllocatedAccounts":8,"TargetSocketCapacity":32,"MaximumAllocatedAccounts":15}"""
        for (text in listOf(fields, """{"Client":$fields}""")) {
            assertEquals(SocketCounts(32,32,60), TransportDiagnostics.parse(text).socketCounts(Phase.CONNECTED,32,0))
        }
        val reduced = fields.replace(":32", ":16").replace(":15}", ":10}")
        assertEquals(SocketCounts(20,16,40), TransportDiagnostics.parse(reduced).socketCounts(Phase.CONNECTED,20,15))
        val partial = TransportDiagnostics.parse("""{"GrantNegotiated":true,"MaximumAllocatedAccounts":8,"CellularDesiredAccounts":5}""")
        assertEquals(SocketCounts(16,20,32), partial.socketCounts(Phase.CONNECTED,16,15))
    }

    @Test fun liveRatesAndCountsReachScreenAndExportWithoutTracing() {
        val live = """{"Native":{"ActiveTCP":6},"TCP":6,"TransportStreams":11,"Lines":[{"AccountID":"a01","Account":"user","RateReady":true,"UpBps":8000,"DownBps":0,"TCPStreams":4}]}"""
        val session = SessionSnapshot(phase = Phase.CONNECTED, transport = live, sampledAt = 1)
        val recorded = """{"Revision":"rc19","Native":{"ActiveTCP":5},"Events":["saved"],"Client":{"TCP":53,"Lines":[]}}"""
        for (trace in listOf("{}", recorded)) {
            val report = TransportDiagnostics.withLiveSample(trace, session)
            val view = TransportDiagnostics.parse(report)
            assertEquals("6", view.root.field("TCP"))
            assertEquals("11", view.root.field("TransportStreams"))
            assertEquals("8000", view.lines.single().field("UpBps"))
            assertEquals("0", view.lines.single().field("DownBps"))
            assertEquals("a01", view.lines.single().field("AccountID"))
            if (trace == recorded) {
                assertEquals("rc19", view.root.field("Revision"))
                assertEquals("6", view.root.objectField("Native")?.field("ActiveTCP"))
                assertTrue(report.contains("saved"))
            }
        }
        for (phase in listOf(Phase.OFF, Phase.ERROR)) {
            assertEquals(recorded, TransportDiagnostics.withLiveSample(recorded, session.copy(phase = phase)))
        }
        assertEquals(recorded, TransportDiagnostics.withLiveSample(recorded, session.copy(sampledAt = null)))
        assertEquals(recorded, TransportDiagnostics.withLiveSample(recorded, session.copy(transport = "{}")))
    }

    @Test fun historicReadyAndMalformedEntriesCannotConcealMissingLines() {
        val text = """{"ActiveLines":14,"TotalLines":20,"Lines":[{"Stage":"ready","Ready":false,"ActiveLines":0},{"Stage":"ready","Ready":true,"ActiveLines":14},null]}"""
        val view = TransportDiagnostics.parse(text)
        assertEquals(2, view.lines.size)
        assertEquals("false", view.lines.first().field("Ready"))
        assertTrue(view.consistent(Metrics(activeLines = 14, totalLines = 20)))
        assertFalse(view.consistent(Metrics(activeLines = 20, totalLines = 20)))
        assertNull(TransportDiagnostics.parse("""{"Lines":[{"Stage":"ready"}]}""").lineActive)
        for (malformed in listOf("not json", "null", "[]", """{"Lines":123}""")) {
            assertTrue(TransportDiagnostics.parse(malformed).lines.isEmpty())
        }
    }
    @Test fun fullRuntimeExportKeepsClientReadinessWithoutConfusingWorkerState() {
        val view = TransportDiagnostics.parse("""{"Revision":"fixture","Runtime":{"Phase":"serving"},"Client":{"ActiveLines":2,"TotalLines":2,"Lines":[{"ActiveLines":2}]}}""")
        assertTrue(view.consistent(Metrics(activeLines = 2, totalLines = 2)))
        assertEquals(1, view.lines.size)
        assertEquals("fixture", view.root.field("Revision"))
        assertEquals("serving", view.root.objectField("Runtime")?.field("Phase"))
        assertFalse(TransportDiagnostics.parse("""{"Runtime":{"Phase":"serving"}}""").consistent(Metrics(activeLines = 2, totalLines = 2)))
    }

    @Test fun diagnosticsHideUnassignedAccountsFromCurrentMenuView() {
        val view = TransportDiagnostics.parse("""{"Lines":[
            {"AccountID":"a01","ActiveLines":4,"TotalLines":4},
            {"AccountID":"a02","ActiveLines":0,"TotalLines":4},
            {"AccountID":"a03","ActiveLines":0,"TotalLines":0},
            {"AccountID":"a04","ActiveLines":0,"TotalLines":0}
        ]}""")
        assertEquals(listOf("a01", "a02"), view.assignedLines.mapNotNull { it.field("AccountID") })
    }

    @Test fun laneIndicatorUsesActiveAssignedAndProfileTotals() {
        assertEquals("8/8 (60)", Presentation.lanes(active = 8, assigned = 8, totalProfile = 60))
        assertEquals("0/0", Presentation.lanes(active = 0, assigned = 0, totalProfile = null))
    }

    @Test fun recoveringWarningsDifferFromTerminalCodes() {
        assertEquals(DiagnosticLevel.WARNING, diagnosticLevel("TIMEOUT"))
        assertEquals(DiagnosticLevel.WARNING, diagnosticLevel("IMAP_APPEND_OUTCOME_UNKNOWN"))
        assertEquals(DiagnosticLevel.WARNING, diagnosticLevel("IMAP_MAILBOX_STATE_CHANGED"))
        assertEquals(DiagnosticLevel.ERROR, diagnosticLevel("IMAP_TLS_FAILED"))
        assertEquals(DiagnosticLevel.ERROR, diagnosticLevel("JOURNAL_CORRUPT"))
        assertEquals(DiagnosticLevel.INFO, diagnosticLevel("CANCELED"))
        assertEquals(DiagnosticLevel.ERROR, diagnosticLevel("NEW_UNRECOGNIZED_CODE"))
    }

    @Test fun socketTargetAndAllocationRemainDistinct() {
        val d = TransportDiagnostics.parse("""{"GrantNegotiated":true,"AllocatedAccounts":10,"TargetSocketCapacity":20}""")
        assertEquals(SocketCounts(20,20,40), d.socketCounts(Phase.CONNECTED,20,30))
        assertEquals(1,d.socketCounts(Phase.CONNECTED,20,30).band)
        assertEquals(2,d.socketCounts(Phase.CONNECTED,10,30).band)
        assertEquals(3,d.socketCounts(Phase.CONNECTED,9,30).band)
        assertEquals(2,d.socketCounts(Phase.CONNECTED,24,30).band)
        assertEquals(SocketCounts(0,null,null),d.socketCounts(Phase.OFF,20,30))
        assertEquals(SocketCounts(2,null,null),TransportDiagnostics.parse("{}").socketCounts(Phase.CONNECTING,2,30))
    }

    @Test fun socketCapacityUsesTheSameTopologyBeforeAndAfterAdmission() {
        assertEquals(60, TransportDiagnostics.parse("{}").assignedSocketCapacity(15, 60))
        assertEquals(60, TransportDiagnostics.parse("""{"StartupStage":"NOISE","TotalLines":31}""").assignedSocketCapacity(15, 60))
        assertEquals(20, TransportDiagnostics.parse("""{"AllocatedAccounts":5}""").assignedSocketCapacity(15, 60))
        assertEquals(0, TransportDiagnostics.parse("""{"AllocatedAccounts":0}""").assignedSocketCapacity(15, 60))
        assertEquals(12, TransportDiagnostics.parse("""{"Client":{"AssignedSocketCapacity":12,"AllocatedAccounts":5}}""").assignedSocketCapacity(15, 60))
    }
}
