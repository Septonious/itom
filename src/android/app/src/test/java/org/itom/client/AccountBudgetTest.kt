package org.itom.client

import org.junit.Assert.assertEquals
import org.junit.Test

class AccountBudgetTest {
    @Test fun applicationIdSelectsOnlyTheTestingCap() {
        for (limit in listOf(2, 5, 8, 15, 20)) {
            assertEquals(minOf(8, limit), packageAccounts(limit, "org.itom.client.rc11"))
            assertEquals(limit, packageAccounts(limit, "org.itom.client"))
            assertEquals(if (BuildConfig.BUILD_TYPE == "release") limit else minOf(8, limit), packageAccounts(limit))
        }
    }
}
