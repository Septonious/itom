package org.itom.client

import org.itom.domain.ServerProfile

// Display the same limit as the native bridge. Keep the saved inventory and
// any explicit profile maximum intact when switching between packages.
internal fun packageAccounts(count: Int, applicationId: String = BuildConfig.APPLICATION_ID): Int =
    if (applicationId == "org.itom.client") count else minOf(count, 8)

internal val ServerProfile.startupLines: Int
    get() = packageAccounts(effectiveMaximumAllocatedAccounts) * 4
