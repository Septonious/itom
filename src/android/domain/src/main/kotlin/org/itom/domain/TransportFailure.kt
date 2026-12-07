package org.itom.domain

/** Only application-defined codes may cross into the UI or diagnostics. */
fun nativeFailureCode(message: String?): String = message?.takeIf {
    it in setOf("SOCKS_PORT_IN_USE", "UNDERLYING_DNS_MISSING", "UNDERLYING_DNS_INVALID",
        "NATIVE_CONFIG", "DNS_ADDRESS", "DNS_BACKUP_REQUIRED", "DNS_DUPLICATE",
        "MAILSTREAM_STARTUP_PROFILE", "MAILSTREAM_STARTUP_IMAP", "MAILSTREAM_STARTUP_NOISE",
        "MAILSTREAM_STARTUP_STORAGE", "MAILSTREAM_STARTUP_ROSTER",
        "MAILSTREAM_STARTUP_CONTROL_BOOTSTRAP", "MAILSTREAM_STARTUP_GRANT", "MAILSTREAM_STARTUP_ROLE_ATTACH", "MAILSTREAM_STARTUP_PEER_VERIFY",
        "MAILSTREAM_STARTUP_PATH", "MAILSTREAM_SERVER_BUSY", "MAILSTREAM_STOPPED",
        "V2_STARTUP_PROFILE", "V2_STARTUP_WALLET", "V2_STARTUP_IMAP",
        "V2_STARTUP_RENDEZVOUS", "V2_STARTUP_REQUEST", "V2_STARTUP_INVITATION", "V2_STARTUP_NOISE", "V2_STARTUP_ROSTER",
        "V2_STARTUP_RUNTIME", "V2_STARTUP_PERMISSION", "V2_STARTUP_PATH", "V2_PROVIDER_UIDPLUS_REQUIRED", "V2_PROVIDER_PERMANENT_KEYWORDS_REQUIRED")
} ?: "TRANSPORT_FAILED"

fun startupStatus(raw: String): String {
    val root = TransportDiagnostics.parse(raw).root
    val label = when (root.field("StartupStage")) {
        "PROFILE" -> "Checking profile"
        "STORAGE" -> "Opening saved transport state"
        "WALLET" -> "Opening saved session"
        "IMAP" -> {
            val total = root.field("TotalLines")?.toIntOrNull()?.takeIf { it in 1..4096 }
            val selected = root.field("SelectedLines")?.toIntOrNull()
            if (total != null && selected != null && selected in 0..total) "Connecting mail lines: $selected/$total"
            else "Connecting mail lines"
        }
        "RENDEZVOUS" -> "Contacting server"
        "REQUEST" -> "Requesting server session"
        "INVITATION" -> "Waiting for server session"
        "NOISE" -> "Securing connection"
        "ROSTER", "ROLE_ATTACH" -> "Preparing mail lines"
        "CONTROL_BOOTSTRAP" -> "Connecting control mail lines"
        "GRANT" -> "Negotiating account allocation"
        "PEER_VERIFY" -> "Verifying two independent mail paths"
        "PATH" -> "Checking data path"
        "RUNTIME", "PERMISSION" -> "Finishing connection"
        "READY" -> "Starting VPN"
        else -> return "Tap to cancel"
    }
    return "$label · Tap to cancel"
}
