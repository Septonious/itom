package org.itom.domain

import kotlinx.serialization.decodeFromString
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class ProfileAccountCeilingTest {
    @Test fun defaultsAndExplicitLimitsAreValidatedAndPersisted() {
        val accounts = (1..15).map { n ->
            MailAccount("a$n", "Mail $n", "imap.example.invalid", credentialRef = "keystore:a$n", providerId = "test")
        }
        val p = ServerProfile(profileId = "test", name = "Test", serverId = "a".repeat(32),
            userId = "12345678", providerId = "test", encryptionKeyRef = "keystore:key",
            mailboxNamespace = "itom-test", accounts = accounts)
        assertEquals(15, p.effectiveMaximumAllocatedAccounts)
        assertEquals(3, p.profileAccountMinimum)
        for (limit in listOf(3, 8, 15)) {
            val selected = p.copy(maximumAllocatedAccounts = limit)
            Validation.profile(selected)
            assertEquals(limit, Codec.json.decodeFromString<ServerProfile>(Codec.exportPublic(selected)).effectiveMaximumAllocatedAccounts)
        }
        for (limit in listOf(-1, 1, 2, 16)) {
            assertFailsWith<DomainError> { Validation.profile(p.copy(maximumAllocatedAccounts = limit)) }
        }
        assertEquals(14, p.copy(accounts = accounts.dropLast(1)).effectiveMaximumAllocatedAccounts)
    }
}
