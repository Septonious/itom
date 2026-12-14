package org.itom.domain

import kotlinx.serialization.json.*
import kotlin.test.*
import org.junit.Test

class DNSSettingsTest {
    @Test fun finalDefaultsAndExistingSettingsUseDirectDNS() {
        val expected = DNSSettings(primary = "31.131.251.83", backup = "77.88.8.8")
        assertEquals(expected, AppSettings().dnsResolver)
        assertFalse(expected.itomFallback)
        for (version in listOf(3, 4, 5)) {
            val old = Codec.settings("""{"schema_version":$version,"traffic":{"dns":"server-tcp"}}""")
            assertEquals(expected, old.dnsResolver)
            assertEquals("configured", old.traffic.dns)
            assertFalse(old.traffic.automaticDirectFallback)
        }
    }

    @Test fun savedDefaultPairChangesOnceWithoutOverridingCustomSettings() {
        val old = DNSSettings(backup = "185.22.234.229", itomFallback = true)
        val current = DNSSettings(itomFallback = true)
        val custom = old.copy(primary = "192.0.2.90")
        val single = old.copy(backup = "", itomFallback = false)
        val defaults = old.copy(itomFallback = false)
        for ((saved, expected) in listOf(defaults to DNSSettings(), old to current, custom to custom, single to single)) {
            val settings = AppSettings(schemaVersion = 5, dnsResolver = saved)
            val raw = Codec.json.encodeToString(AppSettings.serializer(), settings)
            val migrated = Codec.settings(raw)
            assertEquals(6, migrated.schemaVersion)
            assertEquals(expected, migrated.dnsResolver)
            val decoded = Codec.decodeVault("""{"version":2,"settings":$raw}""")
            assertTrue(decoded.migrated)
            assertEquals(migrated, decoded.document.settings)
            assertFalse(Codec.decodeVault(Codec.encode(decoded.document)).migrated)
        }
        val manual = VaultDocument(settings = AppSettings(dnsResolver = old))
        assertEquals(old, Codec.vault(Codec.encode(manual)).settings.dnsResolver)
    }

    @Test fun customResolversAndIMAPFallbackSurviveVaultRoundtrip() {
        for (fallback in listOf(false, true)) {
            val dns = DNSSettings("192.0.2.53", "192.0.2.54", itomFallback = fallback)
            val original = VaultDocument(settings = AppSettings(dnsResolver = dns), revision = 19)
            val decoded = Codec.vault(Codec.encode(original))
            assertEquals(original.settings, decoded.settings)
            assertEquals(19L, decoded.revision)
            val raw = Codec.json.encodeToJsonElement(dns).jsonObject
            assertEquals(dns.primary, raw.getValue("primary").jsonPrimitive.content)
            assertEquals(fallback, raw.getValue("itom_fallback").jsonPrimitive.boolean)
            assertEquals(setOf("primary", "backup", "itom_fallback"), raw.keys)
        }
    }

    @Test fun invalidOrMissingBackupCannotEnableIMAPFallback() {
        val defaults = DNSSettings()
        for (dns in listOf(defaults.copy(primary = "resolver.example"), defaults.copy(primary = ""),
            defaults.copy(primary = "0.0.0.0"), defaults.copy(backup = defaults.primary),
            defaults.copy(backup = "", itomFallback = true))) {
            assertFailsWith<DomainError> { Validation.settings(AppSettings(dnsResolver = dns)) }
        }
        Validation.settings(AppSettings(dnsResolver = defaults.copy(backup = "")))
    }
}
