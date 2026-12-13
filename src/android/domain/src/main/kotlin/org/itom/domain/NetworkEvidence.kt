package org.itom.domain

enum class NetworkEvidence(val label: String) {
    DISABLED("Detection off"), UNAVAILABLE("No physical network"), CAPTIVE("Sign-in required"),
    VALIDATED("Android validated"), UNKNOWN("Unverified network"), POSSIBLE_WHITELIST("Possible whitelist")
}

/** One instance per VPN generation. Never issues a network request or changes a route. */
class WhitelistMonitor {
    private var handle: Long? = null
    private var lastProbe = 0L
    private var replies = 0
    private var firstAt = 0L

    fun observe(
        enabled: Boolean, network: Long?, validated: Boolean, captive: Boolean, usable: Boolean,
        now: Long, probeAt: Long, freshReply: Boolean
    ): NetworkEvidence {
        val known = when {
            !enabled -> NetworkEvidence.DISABLED
            network == null -> NetworkEvidence.UNAVAILABLE
            captive -> NetworkEvidence.CAPTIVE
            !usable -> NetworkEvidence.UNKNOWN
            validated -> NetworkEvidence.VALIDATED
            else -> null
        }
        // Exclude the observation already in the snapshot at a handover.
        if (handle != network || known != null || !freshReply || probeAt <= 0 || probeAt < lastProbe) {
            handle = network
            replies = 0
            lastProbe = probeAt
            return known ?: NetworkEvidence.UNKNOWN
        }
        if (probeAt > lastProbe) {
            lastProbe = probeAt
            if (replies == 0) firstAt = now
            replies = minOf(3, replies + 1)
        }
        return if (replies >= 3 && now - firstAt >= 2000) NetworkEvidence.POSSIBLE_WHITELIST
            else NetworkEvidence.UNKNOWN
    }
}
