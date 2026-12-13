package org.itom.domain

data class NetworkCandidate(
    val handle: Long, val kind: NetworkKind, val validated: Boolean,
    val suspended: Boolean = false, val captive: Boolean = false
)

/** Keep selection independent of the order in which Android delivers callbacks.
 * An unvalidated link can still carry traffic. A suspended link cannot. */
fun selectUnderlyingNetwork(candidates: List<NetworkCandidate>, preferred: Long?, previous: Long?): NetworkCandidate? {
    var best: NetworkCandidate? = null
    var bestRank = Int.MAX_VALUE
    for (candidate in candidates) {
        if (candidate.suspended) continue
        val rank = when {
            candidate.captive -> 7
            candidate.validated && candidate.handle == preferred -> 0
            candidate.validated && candidate.kind == NetworkKind.WIFI -> 1
            candidate.validated -> 2
            candidate.handle == preferred -> 3
            candidate.handle == previous -> 4
            candidate.kind == NetworkKind.WIFI -> 5
            else -> 6
        }
        if (rank < bestRank || (rank == bestRank && candidate.handle < (best?.handle ?: Long.MAX_VALUE))) {
            best = candidate
            bestRank = rank
        }
    }
    return best
}
