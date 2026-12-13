package org.itom.domain

import kotlinx.serialization.json.*
import java.io.ByteArrayOutputStream
import java.util.Base64
import java.util.zip.DeflaterOutputStream
import org.junit.Test
import kotlin.test.*

class CompactInvitationTest {
    private val fixture: JsonObject by lazy {
        val raw = requireNotNull(javaClass.getResourceAsStream("/rc17-invitation.json")).bufferedReader().use { it.readText() }
        Codec.json.parseToJsonElement(raw).jsonObject
    }
    private fun field(name: String) = fixture.getValue(name).jsonPrimitive.content
    private fun compact(raw: ByteArray): String {
        val output = ByteArrayOutputStream()
        DeflaterOutputStream(output).use { it.write(raw) }
        return Codec.INVITATION_LINK_PREFIX + "z1." + Base64.getUrlEncoder().withoutPadding().encodeToString(output.toByteArray())
    }
    private fun normalized(invitation: Invitation): JsonObject = JsonObject(Codec.json.encodeToJsonElement(Invitation.serializer(), invitation).jsonObject - "expires_unix_seconds")
    @Test fun goExportRoundTripPreservesAllAccountFields() {
        val legacy = Codec.invitation(field("legacy"), 1)
        val compressed = Codec.invitation(field("compact"), 1)
        val encrypted = Codec.invitation(field("encrypted"), 1, field("key"))
        assertTrue(normalized(legacy) == normalized(compressed), "Compact import changed fields")
        assertTrue(normalized(legacy) == normalized(encrypted), "Encrypted import changed fields")
        assertEquals(15, compressed.profile.accounts.size)
        assertEquals("testmail@example.invalid", compressed.credentials.getValue(compressed.profile.accounts[0].credentialRef).username)
        assertEquals("testmail004@example.invalid", compressed.credentials.getValue(compressed.profile.accounts[3].credentialRef).username)
        assertEquals("testmail19@example.invalid", compressed.credentials.getValue(compressed.profile.accounts[8].credentialRef).username)
        assertTrue(compressed.credentials.getValue(compressed.profile.accounts[0].credentialRef).password != compressed.credentials.getValue(compressed.profile.accounts[5].credentialRef).password)
        assertTrue(field("compact").length < field("legacy").length / 5)
        assertTrue(Codec.requiresInvitationKey(field("encrypted")))
        assertFalse(Codec.requiresInvitationKey(field("compact")))
    }
    @Test fun quickFormatAcceptsGoExportWithoutPromptAndRejectsDamage() {
        val link = requireNotNull(javaClass.getResourceAsStream("/rc3-e3.txt")).bufferedReader().use { it.readText().trim() }
        assertTrue(Codec.isQuickInvitation(link))
        assertFalse(Codec.requiresInvitationKey(link))
        assertEquals(normalized(Codec.invitation(field("legacy"), 1)), normalized(Codec.invitation(link, 1)))
        val damaged = link.replaceRange(50, 51, if (link[50] == 'A') "B" else "A")
        assertEquals("INVITATION_KEY_INVALID", assertFailsWith<DomainError> { Codec.invitation(damaged, 1) }.code)
        assertEquals("INVITATION_KEY_REQUIRED", assertFailsWith<DomainError> { Codec.invitation(link.replace("#e3.", "#e2."), 1) }.code)
    }

    @Test fun goE2MatchesLegacyInvitationAndAuthenticatesItsVersion() {
        val raw = requireNotNull(javaClass.getResourceAsStream("/rc1-e2.json")).bufferedReader().use { it.readText() }
        val fields = Codec.json.parseToJsonElement(raw).jsonObject
        val link = fields.getValue("encrypted").jsonPrimitive.content
        val key = fields.getValue("key").jsonPrimitive.content
        assertTrue(Codec.requiresInvitationKey(link))
        val decoded = Codec.invitation(link, 1, key)
        assertTrue(normalized(decoded) == normalized(Codec.invitation(field("legacy"), 1)))
        assertEquals(FutureResolvers(), decoded.profile.futureResolvers)
        assertEquals("INVITATION_KEY_REQUIRED", assertFailsWith<DomainError> { Codec.invitation(link, 1) }.code)
        assertEquals("INVITATION_KEY_INVALID", assertFailsWith<DomainError> { Codec.invitation(link.replace("#e2.", "#e1."), 1, key) }.code)
        assertEquals("INVITATION_KEY_INVALID", assertFailsWith<DomainError> { Codec.invitation(link, 1, field("key")) }.code)
    }
    @Test fun lockedLinksRequireCorrectSeparateKey() {
        val link = field("encrypted")
        assertEquals("INVITATION_KEY_REQUIRED", assertFailsWith<DomainError> { Codec.invitation(link, 1) }.code)
        val wrong = Base64.getUrlEncoder().withoutPadding().encodeToString(ByteArray(32))
        assertEquals("INVITATION_KEY_INVALID", assertFailsWith<DomainError> { Codec.invitation(link, 1, wrong) }.code)
        val raw = Base64.getUrlDecoder().decode(link.substringAfter("e1.")); raw[raw.lastIndex] = (raw.last().toInt() xor 1).toByte()
        val tampered = Codec.INVITATION_LINK_PREFIX + "e1." + Base64.getUrlEncoder().withoutPadding().encodeToString(raw)
        assertEquals("INVITATION_KEY_INVALID", assertFailsWith<DomainError> { Codec.invitation(tampered, 1, field("key")) }.code)
    }
    @Test fun strictInflationRejectsExcessTruncationAndTrailingData() {
        val huge = compact(ByteArray(Codec.INVITATION_LIMIT + 1) { 0x20 })
        assertEquals("INPUT_LIMIT", assertFailsWith<DomainError> { Codec.invitationText(huge) }.code)
        val raw = Base64.getUrlDecoder().decode(field("compact").substringAfter("z1."))
        for (invalid in listOf(raw.copyOf(raw.size - 1), raw + byteArrayOf(0), raw + raw)) {
            val link = Codec.INVITATION_LINK_PREFIX + "z1." + Base64.getUrlEncoder().withoutPadding().encodeToString(invalid)
            assertEquals("INVITATION_FORMAT", assertFailsWith<DomainError> { Codec.invitationText(link) }.code)
        }
        val duplicate = compact("{\"a\":1,\"a\":2}".toByteArray())
        assertEquals("DUPLICATE_JSON_KEY", assertFailsWith<DomainError> { Codec.invitation(duplicate, 1) }.code)
        assertEquals("INVITATION_FORMAT", assertFailsWith<DomainError> { Codec.invitationText(field("compact") + "=") }.code)
    }
}
