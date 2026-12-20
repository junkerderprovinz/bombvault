package bombvault.halleluja.design

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.util.Base64

class SettingsFileTest {
    private val secrets = mapOf(
        "secret" to Base64.getEncoder().encodeToString(ByteArray(16) { (it + 7).toByte() }),
        "sign" to Base64.getEncoder().encodeToString(ByteArray(32) { (it * 3).toByte() }),
    )

    private val backup = SettingsBackup(
        servers = listOf(
            Server("a", "Tower", "https://tower.lan:3443/", "AB:CD", "m1", 1700, false),
            Server("b", "Office", "https://192.168.1.10:3443/", "EF:01"),
            Server("c", "Parents", "", null, "m2", 0, true),
        ),
        memberKeys = mapOf("m1" to "a2V5"),
        phone = mapOf("oled" to true, "quiet" to false, "lock" to true),
        group = GroupInfo("phone-id", "My phone", "wss://relay.example/ws"),
        launcher = mapOf("bv-theme" to "dark", "bv-accent" to "teal"),
    )

    @Test
    fun theFileNamesItsKindAndVersion() {
        val json = JSONObject(SettingsFile.build(backup, secrets, null))

        assertEquals("bombvault-settings", json.getString("kind"))
        assertEquals(1, json.getInt("version"))
    }

    @Test
    fun everyServerComesBackWithItsPinAndItsOrigin() {
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, null))

        assertEquals(backup.servers, parsed.backup.servers)
        assertEquals(backup, parsed.backup)
    }

    @Test
    fun aServerAddedByAddressAloneKeepsItsPin() {
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, null))

        assertEquals("EF:01", parsed.backup.servers.first { it.id == "b" }.pin)
    }

    @Test
    fun withoutAPasswordNoSecretIsWritten() {
        val text = SettingsFile.build(backup, secrets, null)

        for (value in secrets.values) assertFalse(text.contains(value))
        assertFalse(JSONObject(text).has("secrets"))
        assertFalse(SettingsFile.parse(text).locked)
    }

    @Test
    fun withAPasswordNoSecretIsWrittenInTheClear() {
        val text = SettingsFile.build(backup, secrets, "correct horse".toCharArray())

        for (value in secrets.values) assertFalse(text.contains(value))
        assertFalse(text.contains("correct horse"))
        assertFalse(text.contains("tower.lan"))
        assertFalse(text.contains("My phone"))
        assertTrue(SettingsFile.parse(text).locked)
    }

    @Test
    fun aLockedFileIsAnAgeFileWithAScryptRecipient() {
        val locked = JSONObject(SettingsFile.build(backup, secrets, "pw".toCharArray()))
        val age = Base64.getDecoder().decode(locked.getString("age"))
        val header = String(age, Charsets.ISO_8859_1).lines()

        assertEquals(setOf("kind", "version", "age"), locked.keys().asSequence().toSet())
        assertEquals("age-encryption.org/v1", header[0])
        assertTrue(header[1].startsWith("-> scrypt "))
        assertEquals("16", header[1].split(" ")[3])
    }

    @Test
    fun thePasswordOpensTheSecretsAgain() {
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, "correct horse".toCharArray()))

        assertEquals(secrets, parsed.unlock("correct horse".toCharArray()))
    }

    @Test
    fun aLockedFileShowsItsContentAfterThePassword() {
        val origin = SettingsFile.Origin(1_790_000_000, "1.2.3")
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, "pw".toCharArray(), origin = origin))

        assertFalse(parsed.readable)
        parsed.unlock("pw".toCharArray())

        assertEquals(backup, parsed.backup)
        assertEquals(origin, parsed.origin)
        assertTrue(parsed.withCredentials)
        assertFalse(parsed.needsWords)
    }

    @Test
    fun aPasswordAloneBringsNoCredentialsAlong() {
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, "pw".toCharArray(), withCredentials = false))

        assertTrue(parsed.locked)
        assertEquals(emptyMap<String, String>(), parsed.unlock("pw".toCharArray()))
        assertEquals(backup, parsed.backup)
        assertFalse(parsed.withCredentials)
        assertTrue(parsed.needsWords)
    }

    @Test
    fun credentialsNeverGoInWithoutAPassword() {
        val text = SettingsFile.build(backup, secrets, null, withCredentials = true)

        assertFalse(JSONObject(text).has("credentials"))
        assertFalse(SettingsFile.parse(text).withCredentials)
    }

    @Test
    fun aFileOfTheFirstVersionWithLockedSecretsStillOpens() {
        val age = javaClass.getResource("/age-interop.txt")!!.readText().trim()
        val parsed = SettingsFile.parse(fileWith(Base64.getDecoder().decode(age)))

        assertTrue(parsed.locked)
        assertTrue(parsed.readable)
        assertEquals(backup, parsed.backup)
        assertFalse(parsed.needsWords)
        assertEquals("AQIDBAUGBwgJCgsMDQ4PEA==", parsed.unlock("interop password".toCharArray())["secret"])
    }

    @Test
    fun aWrongPasswordOpensNothing() {
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, "correct horse".toCharArray()))

        try {
            parsed.unlock("battery staple".toCharArray())
            fail("the wrong password opened the file")
        } catch (_: SettingsFile.WrongPassword) {
        }
    }

    @Test
    fun aFileOfAnotherKindIsRefused() {
        val other = """{"kind":"arrowloop-settings","version":1,"settings":{},"config":{}}"""

        try {
            SettingsFile.parse(other)
            fail("another kind was taken")
        } catch (e: SettingsFile.Refused) {
            assertEquals(SettingsFile.Why.Kind, e.why)
        }
    }

    @Test
    fun aNewerVersionIsRefused() {
        try {
            SettingsFile.parse("""{"kind":"bombvault-settings","version":3}""")
            fail("a newer version was taken")
        } catch (e: SettingsFile.Refused) {
            assertEquals(SettingsFile.Why.Version, e.why)
        }
    }

    @Test
    fun textThatIsNotJsonIsRefused() {
        try {
            SettingsFile.parse("not a settings file")
            fail("plain text was taken")
        } catch (e: SettingsFile.Refused) {
            assertEquals(SettingsFile.Why.Kind, e.why)
        }
    }

    @Test
    fun aGroupMeansTheWordsAreNeededWithoutAPassword() {
        val parsed = SettingsFile.parse(SettingsFile.build(backup, secrets, null))

        assertTrue(parsed.needsWords)
        assertFalse(SettingsFile.parse(SettingsFile.build(backup.copy(group = null), emptyMap(), null)).needsWords)
        assertFalse(SettingsFile.parse(SettingsFile.build(backup, secrets, "pw".toCharArray())).needsWords)
    }

    @Test
    fun aWorkFactorOfThirtyIsRefusedBeforeAnyKeyIsDerived() {
        val file = fileWith(ageHeader(salt = ByteArray(16), work = 30))

        try {
            SettingsFile.parse(file)
            fail("an expensive derivation was taken")
        } catch (e: SettingsFile.Refused) {
            assertEquals(SettingsFile.Why.Broken, e.why)
        }
    }

    @Test
    fun theLimitsOfTheWorkFactorHold() {
        assertTrue(SettingsFile.parse(fileWith(ageHeader(ByteArray(16), 18))).locked)
        for (work in listOf(0, 19)) {
            try {
                SettingsFile.parse(fileWith(ageHeader(ByteArray(16), work)))
                fail("work factor $work was taken")
            } catch (e: SettingsFile.Refused) {
                assertEquals(SettingsFile.Why.Broken, e.why)
            }
        }
    }

    @Test
    fun aSaltOfTheWrongSizeIsRefused() {
        for (size in listOf(8, 15, 17, 32)) {
            try {
                SettingsFile.parse(fileWith(ageHeader(ByteArray(size), 16)))
                fail("a salt of $size bytes was taken")
            } catch (e: SettingsFile.Refused) {
                assertEquals(SettingsFile.Why.Broken, e.why)
            }
        }
    }

    @Test
    fun openingARefusedHeaderNeverReachesScrypt() {
        val age = ageHeader(ByteArray(16), 30)

        try {
            SettingsFile.open(age, "pw".toCharArray())
            fail("an expensive derivation ran")
        } catch (e: SettingsFile.Refused) {
            assertEquals(SettingsFile.Why.Broken, e.why)
        }
    }

    @Test
    fun thePasswordArrayIsClearedAfterUse() {
        val password = "correct horse".toCharArray()

        SettingsFile.build(backup, secrets, password)

        assertTrue(password.all { it == '\u0000' })
    }

    @Test
    fun aFileFromGoAgeOpensWithItsPassword() {
        val text = javaClass.getResource("/age-interop.txt")!!.readText().trim()
        val age = Base64.getDecoder().decode(text)

        val opened = SettingsFile.open(age, "interop password".toCharArray())

        assertEquals("AQIDBAUGBwgJCgsMDQ4PEA==", opened["secret"])
        assertEquals("c2lnbmluZyBzZWVkIGZvciB0aGUgaW50ZXJvcCB0ZXN0", opened["sign"])
    }

    @Test
    fun aFileFromGoAgeStaysClosedToAWrongPassword() {
        val age = Base64.getDecoder().decode(javaClass.getResource("/age-interop.txt")!!.readText().trim())

        try {
            SettingsFile.open(age, "battery staple".toCharArray())
            fail("the wrong password opened the file")
        } catch (_: SettingsFile.WrongPassword) {
        }
    }

    // An age header as a file carries it, with a body that only a derivation could tell is not real.
    private fun ageHeader(salt: ByteArray, work: Int): ByteArray {
        val b64 = Base64.getEncoder().withoutPadding()
        val header = "age-encryption.org/v1\n-> scrypt ${b64.encodeToString(salt)} $work\nAAAA\n--- AAAA\n"
        return header.toByteArray() + ByteArray(64)
    }

    private fun fileWith(age: ByteArray): String {
        val json = JSONObject(SettingsFile.build(backup, secrets, null))
        return json.put("secrets", JSONObject().put("age", Base64.getEncoder().encodeToString(age))).toString()
    }
}
