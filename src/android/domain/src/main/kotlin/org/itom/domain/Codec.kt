package org.itom.domain

import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import java.util.Base64
import java.nio.ByteBuffer
import java.io.ByteArrayOutputStream
import java.util.zip.Inflater
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

object Codec {
    val json = Json { ignoreUnknownKeys = false; encodeDefaults = true; isLenient = false; coerceInputValues = false; prettyPrint = true }
    const val INVITATION_LIMIT = 128 * 1024
    const val VAULT_LIMIT = 8 * 1024 * 1024

    data class ProfileLint(val code: String, val line: Int = 0, val column: Int = 0)

    /** Reject duplicate keys, excessive nesting and invalid JSON before decoding. */
    fun preflight(text: String, limit: Int, onSyntaxError: ((String, Int) -> Unit)? = null) {
        demand(text.toByteArray(Charsets.UTF_8).size <= limit, "DOCUMENT_TOO_LARGE")
        var pos = 0
        fun ws() { while (pos < text.length && text[pos] in " \n\r\t") pos++ }
        fun char(c: Char) { ws(); demand(pos < text.length && text[pos] == c, "INVALID_JSON"); pos++ }
        fun string(): String {
            ws(); val start = pos; char('"')
            while (pos < text.length) {
                val c = text[pos]
                demand(c.code >= 0x20, "INVALID_JSON")
                pos++
                if (c == '"') return json.decodeFromString(text.substring(start, pos))
                if (c == '\\') {
                    demand(pos < text.length, "INVALID_JSON")
                    val escape = text[pos]
                    demand(escape in "\"\\/bfnrtu", "INVALID_JSON"); pos++
                    if (escape == 'u') repeat(4) {
                        demand(pos < text.length && text[pos] in "0123456789abcdefABCDEF", "INVALID_JSON"); pos++
                    }
                }
            }
            throw DomainError("INVALID_JSON")
        }
        fun value(depth: Int) {
            demand(depth <= 32, "JSON_TOO_DEEP"); ws(); demand(pos < text.length, "INVALID_JSON")
            when (text[pos]) {
                '{' -> {
                    pos++; ws(); val keys = hashSetOf<String>()
                    if (pos < text.length && text[pos] == '}') { pos++; return }
                    while (true) {
                        val key = string(); demand(keys.add(key), "DUPLICATE_JSON_KEY")
                        char(':'); value(depth + 1); ws(); demand(pos < text.length, "INVALID_JSON")
                        if (text[pos] == '}') { pos++; break }; char(',')
                    }
                }
                '[' -> {
                    pos++; ws(); if (pos < text.length && text[pos] == ']') { pos++; return }
                    while (true) { value(depth + 1); ws(); demand(pos < text.length, "INVALID_JSON"); if (text[pos] == ']') { pos++; break }; char(',') }
                }
                '"' -> { string() }
                else -> {
                    val start = pos
                    while (pos < text.length && text[pos] !in ",]} \n\r\t") pos++
                    val token = text.substring(start, pos)
                    if (token !in setOf("true", "false", "null") && !token.matches(Regex("-?(0|[1-9][0-9]*)(\\.[0-9]+)?([eE][+-]?[0-9]+)?"))) {
                        pos = start; throw DomainError("INVALID_JSON")
                    }
                }
            }
        }
        try {
            value(0); ws(); demand(pos == text.length, "INVALID_JSON")
            json.parseToJsonElement(text)
        } catch (e: DomainError) { onSyntaxError?.invoke(e.code, pos); throw e }
        catch (_: Exception) { onSyntaxError?.invoke("INVALID_JSON", pos); throw DomainError("INVALID_JSON") }
    }
    fun lintInvitation(text: String, now: Long): ProfileLint? {
        var issue: ProfileLint? = null
        return try {
            val raw = invitationText(text)
            preflight(raw, INVITATION_LIMIT) { code, index ->
                val prefix = raw.take(index.coerceIn(0, raw.length))
                issue = ProfileLint(code, prefix.count { it == '\n' } + 1, prefix.length - prefix.lastIndexOf('\n'))
            }
            invitation(raw, now)
            null
        } catch (e: DomainError) { issue ?: ProfileLint(e.code) }
    }
    const val INVITATION_LINK_PREFIX = "itom://import#"
    const val INVITATION_LINK_LIMIT = (INVITATION_LIMIT + 28) * 4 / 3 + 32
    private const val ENCRYPTED_PREFIX = "e1."
    private const val E2_PREFIX = "e2."
    private const val E3_PREFIX = "e3."
    // Public, version-stable bearer format. Never use for separate-key links or storage.
    private const val E3_FORMAT_KEY = "Aopn9brc2H2xJwH6N0QYL7AfoYu-c5M7HLKdBY4SMXU"
    fun isQuickInvitation(input: String) = input.trim().startsWith(INVITATION_LINK_PREFIX + E3_PREFIX)
    private const val COMPACT_PREFIX = "z1."
    private const val ENCRYPTED_AAD = "itom-invitation-e1"

    fun requiresInvitationKey(input: String): Boolean = input.trim().let {
        it.startsWith(INVITATION_LINK_PREFIX + ENCRYPTED_PREFIX) || it.startsWith(INVITATION_LINK_PREFIX + E2_PREFIX)
    }

    private fun decodeCanonical(encoded: String, maxBytes: Int): ByteArray {
        demand(encoded.isNotEmpty() && encoded.length <= (maxBytes * 4 + 2) / 3 &&
            encoded.all { it in 'A'..'Z' || it in 'a'..'z' || it in '0'..'9' || it == '-' || it == '_' }, "INVITATION_FORMAT")
        val bytes = try { Base64.getUrlDecoder().decode(encoded) } catch (_: IllegalArgumentException) { throw DomainError("INVITATION_FORMAT") }
        if (bytes.size > maxBytes || Base64.getUrlEncoder().withoutPadding().encodeToString(bytes) != encoded) {
            bytes.fill(0)
            throw DomainError("INVITATION_FORMAT")
        }
        return bytes
    }

    // Do not allow concatenated streams, trailing data, dictionary requests or
    // decompression bombs. The decoded invitation passes the original strict
    // JSON/credential validation unchanged.
    private fun inflateInvitation(bytes: ByteArray): ByteArray {
        val inflater = Inflater()
        val output = ByteArrayOutputStream()
        val chunk = ByteArray(4096)
        try {
            inflater.setInput(bytes)
            while (!inflater.finished()) {
                val n = inflater.inflate(chunk)
                demand(n > 0 || inflater.finished(), "INVITATION_FORMAT")
                demand(output.size() + n <= INVITATION_LIMIT, "INPUT_LIMIT")
                output.write(chunk, 0, n)
            }
            demand(inflater.remaining == 0, "INVITATION_FORMAT")
            return output.toByteArray()
        } catch (e: DomainError) { throw e }
        catch (_: Exception) { throw DomainError("INVITATION_FORMAT") }
        finally { inflater.end(); chunk.fill(0) }
    }

    private fun unlockInvitation(bytes: ByteArray, unlockKey: String?, aad: String): ByteArray {
        if (unlockKey.isNullOrBlank()) throw DomainError("INVITATION_KEY_REQUIRED")
        val key = try { decodeCanonical(unlockKey.trim(), 32) } catch (_: DomainError) { throw DomainError("INVITATION_KEY_INVALID") }
        try {
            demand(key.size == 32 && bytes.size > 28, "INVITATION_KEY_INVALID")
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key, "AES"), GCMParameterSpec(128, bytes, 0, 12))
            cipher.updateAAD(aad.toByteArray(Charsets.US_ASCII))
            return cipher.doFinal(bytes, 12, bytes.size - 12)
        } catch (_: Exception) { throw DomainError("INVITATION_KEY_INVALID") }
        finally { key.fill(0) }
    }

    fun invitationText(input: String, unlockKey: String? = null): String {
        val text = input.trim()
        if (!text.startsWith(INVITATION_LINK_PREFIX)) return input
        demand(text.length <= INVITATION_LINK_LIMIT, "INPUT_LIMIT")
        val encoded = text.removePrefix(INVITATION_LINK_PREFIX)
        val quick = encoded.startsWith(E3_PREFIX)
        val e2 = encoded.startsWith(E2_PREFIX)
        val aad = when {
            quick -> "itom-invitation-e3"
            e2 -> "itom-invitation-e2"
            encoded.startsWith(ENCRYPTED_PREFIX) -> ENCRYPTED_AAD
            else -> null
        }
        val encrypted = aad != null
        val compressed = encoded.startsWith(COMPACT_PREFIX) || encrypted
        val payload = if (compressed) encoded.substring(3) else encoded
        val bytes = decodeCanonical(payload, INVITATION_LIMIT + if (encrypted) 28 else 0)
        var decrypted: ByteArray? = null
        var inflated: ByteArray? = null
        try {
            val content = if (aad != null) unlockInvitation(bytes, if (quick) E3_FORMAT_KEY else unlockKey, aad).also { decrypted = it } else bytes
            val raw = if (compressed) inflateInvitation(content).also { inflated = it } else content
            val decoded = try { Charsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(raw)).toString() }
            catch (_: Exception) { throw DomainError("INVITATION_FORMAT") }
            return if (e2 || quick) CompactInvitation.expand(decoded) else decoded
        } finally { inflated?.fill(0); decrypted?.fill(0); bytes.fill(0) }
    }
    fun formatInvitation(text: String): String {
        val raw = invitationText(text)
        preflight(raw, INVITATION_LIMIT)
        return json.encodeToString(JsonElement.serializer(), json.parseToJsonElement(raw))
    }
    fun invitation(text: String, now: Long, unlockKey: String? = null): Invitation {
        val raw = invitationText(text, unlockKey)
        preflight(raw, INVITATION_LIMIT)
        val result = try { json.decodeFromString<Invitation>(raw) } catch (_: Exception) { throw DomainError("INVITATION_FORMAT") }
        Validation.invitation(result, now); return result
    }
    fun decodeVault(text: String): DecodedVault {
        preflight(text, VAULT_LIMIT)
        return try {
            val root = json.parseToJsonElement(text).jsonObject
            when (root["version"]?.jsonPrimitive?.int ?: 1) {
                1 -> DecodedVault(VaultMigration.fromV1(root), migrated = true)
                2 -> {
                    val adapted = upgradeVaultSettings(root)
                    DecodedVault(json.decodeFromJsonElement<VaultDocument>(adapted).also(Validation::vault), migrated = adapted != root)
                }
                else -> throw DomainError("VAULT_VERSION")
            }
        } catch (e: DomainError) { throw e } catch (_: Exception) { throw DomainError("VAULT_FORMAT") }
    }
    internal fun upgradeVaultSettings(root: JsonObject): JsonObject {
        val settings = root["settings"]?.jsonObject ?: return root
        var adapted = settings
        var version = adapted["schema_version"]?.jsonPrimitive?.int ?: 3
        if (version == 3) {
            adapted = JsonObject(adapted + ("schema_version" to JsonPrimitive(4)))
            version = 4
        }
        if (version == 4) {
            adapted = JsonObject(adapted + mapOf(
                "schema_version" to JsonPrimitive(5),
                "rtt_color_thresholds_ms" to json.encodeToJsonElement(RttThresholds()),
                "diagnostics_enabled" to JsonPrimitive(false),
            ))
        }
        adapted = upgradeDNSTraffic(adapted)
        return if (adapted == settings) root else JsonObject(root + ("settings" to adapted))
    }
    private fun upgradeDNSTraffic(settings: JsonObject): JsonObject {
        val traffic = settings["traffic"]?.jsonObject ?: return settings
        if (traffic["dns"]?.jsonPrimitive?.content != "server-tcp") return settings
        return JsonObject(settings + ("traffic" to JsonObject(traffic + ("dns" to JsonPrimitive("configured")))))
    }
    fun vault(text: String): VaultDocument = decodeVault(text).document
    fun settings(text: String): AppSettings {
        preflight(text, 1024 * 1024)
        val result = try {
            val root = json.parseToJsonElement(text).jsonObject
            val version = root["schema_version"]?.jsonPrimitive?.int ?: throw DomainError("SETTINGS_VERSION")
            var migrated = if (version == 2) {
                demand("app_routing" !in root, "INVALID_V2_SETTINGS")
                JsonObject(root + ("schema_version" to JsonPrimitive(3)) + ("app_routing" to json.encodeToJsonElement(AppPolicy())))
            } else root
            if (migrated["schema_version"]?.jsonPrimitive?.int == 3) {
                migrated = JsonObject(migrated + ("schema_version" to JsonPrimitive(4)))
            }
            if (migrated["schema_version"]?.jsonPrimitive?.int == 4) {
                migrated = JsonObject(migrated + mapOf(
                    "schema_version" to JsonPrimitive(5),
                    "rtt_color_thresholds_ms" to json.encodeToJsonElement(RttThresholds()),
                    "diagnostics_enabled" to JsonPrimitive(false),
                ))
            }
            json.decodeFromJsonElement<AppSettings>(upgradeDNSTraffic(migrated))
        } catch (e: DomainError) { throw e } catch (_: Exception) { throw DomainError("SETTINGS_FORMAT") }
        Validation.settings(result); return result
    }
    fun encode(vault: VaultDocument): String { Validation.vault(vault); return json.encodeToString(vault) }
    /** Deliberately not a pairing bundle: secrets cannot be exported from this screen. */
    fun exportPublic(profile: ServerProfile): String = json.encodeToString(profile)
}
