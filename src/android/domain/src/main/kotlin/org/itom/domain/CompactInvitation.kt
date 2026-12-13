package org.itom.domain

import java.security.MessageDigest
import kotlinx.serialization.json.*

// E2 is authenticated and inflated before parsing. Extract only strict,
// fixed-width rows. Rebuild deterministic IDs locally, then use the same
// invitation validator and vault transaction as every other import.
internal object CompactInvitation {
    private const val BAD = "INVITATION_FORMAT"
    private fun JsonElement.row(width: Int) = jsonArray.also { demand(it.size == width, BAD) }
    private fun JsonElement.text(): String = jsonPrimitive.also { demand(it.isString, BAD) }.content
    private fun JsonElement.number() = jsonPrimitive.also { demand(!it.isString, BAD) }
    private fun pair(server: String, user: String): String {
        val hash = MessageDigest.getInstance("SHA-256").digest("$server/$user".toByteArray(Charsets.UTF_8))
        return hash.take(16).joinToString("") { (it.toInt() and 255).toString(16).padStart(2, '0') }
    }
    fun expand(text: String): String {
        Codec.preflight(text, Codec.INVITATION_LIMIT)
        try {
            val root = Codec.json.parseToJsonElement(text).row(10)
            val server = root[0].text()
            val uid = root[1].text()
            demand(server.length == 32 && Validation.validUserId(uid), BAD)
            val id = "itom-" + server.take(16)
            val provider = "imap-" + server.take(8)
            val res = root[6].row(6)
            val resources = TransportResources(res[0].text(), res[1].number().int, res[2].number().int,
                res[3].number().int, res[4].number().int, res[5].number().int)
            val rows = root[7].jsonArray
            demand(rows.size in 2..20, "ACCOUNT_COUNT")
            val credentials = mutableMapOf<String, MailCredential>()
            val accounts = rows.map { element ->
                val row = element.row(7)
                val aid = row[0].text()
                val user = row[1].text()
                val ref = "keystore:$id-$aid"
                val tls = when (row[5].text()) {
                    "tls" -> "imaps"
                    "starttls" -> "starttls"
                    else -> throw DomainError(BAD)
                }
                credentials[ref] = MailCredential(user, row[2].text())
                MailAccount(aid, user, row[3].text(), row[4].number().int, tls, credentialRef = ref,
                    providerId = provider, dialIP = row[6].text())
            }
            val legacy = root[8].takeUnless { it is JsonNull }?.row(4)?.let {
                DNSTransport(it[0].text(), it[1].jsonArray.map { ip -> ip.text() }, it[2].number().boolean, it[3].number().boolean)
            }
            val reserved = root[9].row(2)
            val profile = ServerProfile(profileId = id, name = root[2].text(), serverId = server,
                userId = uid, providerId = provider, encryptionKeyRef = "keystore:$id-key",
                mailboxNamespace = root[3].text(), accounts = accounts, transportProfile = "imap-tcp-v1",
                transportResources = resources, dnsTransport = legacy,
                futureResolvers = FutureResolvers(reserved[0].text(), reserved[1].text()))
            val inv = Invitation(2, profile, pair(server, uid), root[4].text(), credentials, root[5].number().long, 2)
            return Json.encodeToString(Invitation.serializer(), inv)
        } catch (e: DomainError) { throw e }
        catch (_: Exception) { throw DomainError(BAD) }
    }
}
