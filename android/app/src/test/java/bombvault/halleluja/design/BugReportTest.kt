package bombvault.halleluja.design

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream
import java.time.Instant
import java.time.LocalDate
import java.util.zip.ZipInputStream

class BugReportTest {

    private val prefs = mapOf(
        "phone" to mapOf(
            "theme" to "Dark",
            "sched.wifi" to true,
            "storage.kind" to "local",
            "excluded" to "com.example.diary\ncom.example.bank",
            "withoutPermissions" to "com.example.diary",
        ),
        "look" to mapOf("oled" to true, "quiet" to false, "lock" to true),
        "engine" to mapOf(
            "wanted" to true,
            "useRoot" to false,
            "rootState" to "Absent",
            "appKey" to "WRAPPED-APP-KEY",
            "recovery" to "RECOVERY-COPY",
        ),
        "tile" to mapOf("added" to true),
        "copies" to mapOf("password" to "SEALED-COPY-PASSWORD"),
        "servers" to mapOf(
            "list" to """[{"id":"a","name":"Tower at home","url":"https://tower.lan:8443","pin":"PINNED-CERT","member":"m1","seen":5,"behind":false},
                         {"id":"b","name":"Cellar","url":"","member":"m2","seen":0,"behind":true}]""",
            "memberKeys" to """{"m1":"MEMBER-KEY"}""",
            "ignored" to setOf("m9"),
        ),
        "group" to mapOf("secret" to "GROUP-SECRET", "sign" to "SIGNING-KEY", "name" to "Kitchen phone"),
    )

    private fun facts(log: String? = "engine up\n", previous: String? = null) = BugReport.Facts(
        version = "2.4.0",
        versionCode = 240,
        android = "15",
        sdk = 35,
        device = "Google Pixel 8",
        abis = listOf("arm64-v8a"),
        language = "de",
        look = "theme=dark accent=system rainbow=off",
        state = mapOf("engine" to "Running", "paired" to true),
        prefs = prefs,
        log = log,
        previousLog = previous,
    )

    private fun entries(zip: ByteArray): Map<String, String> {
        val out = linkedMapOf<String, String>()
        ZipInputStream(ByteArrayInputStream(zip)).use { z ->
            while (true) {
                val e = z.nextEntry ?: break
                out[e.name] = z.readBytes().toString(Charsets.UTF_8)
            }
        }
        return out
    }

    private val now = Instant.parse("2026-12-21T10:00:00Z")

    @Test
    fun `the name matches the one the server gives its bundle`() {
        assertEquals("bombvault-diagnostics-2026-12-21.zip", BugReport.name(LocalDate.of(2026, 12, 21)))
    }

    @Test
    fun `the zip holds the summary, the manifest, the facts and both logs`() {
        val zip = entries(BugReport.zip(facts(previous = "before\n"), now))
        assertEquals(
            listOf("summary.md", "manifest.json", "system.json", "state.json", "settings.json", "log.txt", "log.previous.txt"),
            zip.keys.toList(),
        )
        val summary = zip.getValue("summary.md")
        listOf("2.4.0 (versionCode 240)", "android 15", "Google Pixel 8", "language: de", "theme=dark").forEach {
            assertTrue("summary lacks $it", summary.contains(it))
        }
        val manifest = JSONObject(zip.getValue("manifest.json"))
        assertTrue(manifest.getBoolean("redacted"))
        assertEquals("2026-12-21T10:00:00Z", manifest.getString("createdAt"))
        assertEquals(zip.keys.toList(), (0 until manifest.getJSONArray("files").length()).map { manifest.getJSONArray("files").getJSONObject(it).getString("name") })
    }

    @Test
    fun `an engine that never ran leaves the logs out`() {
        val zip = entries(BugReport.zip(facts(log = null), now))
        assertFalse(zip.containsKey("log.txt"))
        assertFalse(zip.containsKey("log.previous.txt"))
        assertFalse(zip.getValue("manifest.json").contains("log.txt"))
    }

    @Test
    fun `no secret, address or app name reaches the zip`() {
        val log = "backup to rest:https://bob:hunter2@box.lan:8000/repo failed\nping https://ntfy.sh/topic?auth=tok123 sent\npassword=opensesame\n"
        val all = entries(BugReport.zip(facts(log), now)).values.joinToString("\n")
        listOf(
            "WRAPPED-APP-KEY", "RECOVERY-COPY", "SEALED-COPY-PASSWORD", "PINNED-CERT", "MEMBER-KEY", "GROUP-SECRET",
            "SIGNING-KEY", "Kitchen phone", "Tower at home", "tower.lan", "com.example", "hunter2", "tok123", "opensesame",
        ).forEach { assertFalse("the zip carries $it", all.contains(it)) }
        assertTrue(all.contains("rest:https://[redacted]@box.lan:8000/repo"))
    }

    @Test
    fun `settings keep the choices and count what they leave out`() {
        val settings = JSONObject(entries(BugReport.zip(facts(), now)).getValue("settings.json"))
        val phone = settings.getJSONObject("phone")
        assertEquals("Dark", phone.getString("theme"))
        assertEquals(2, phone.getInt("excluded"))
        assertEquals(1, phone.getInt("withoutPermissions"))
        assertTrue(settings.getJSONObject("look").getBoolean("oled"))
        assertEquals("Absent", settings.getJSONObject("engine").getString("rootState"))
        assertTrue(settings.getJSONObject("copies").getBoolean("passwordSet"))
        val servers = settings.getJSONObject("servers")
        assertEquals(2, servers.getInt("count"))
        assertEquals(1, servers.getInt("pinned"))
        assertEquals(1, servers.getInt("behind"))
        assertEquals(1, servers.getInt("ignored"))
    }

    @Test
    fun `a long log keeps its newest part`() {
        val log = "old line\n" + "x".repeat(BugReport.LOG_CAP) + "\nnewest line\n"
        val kept = entries(BugReport.zip(facts(log), now)).getValue("log.txt")
        assertFalse(kept.contains("old line"))
        assertTrue(kept.endsWith("newest line\n"))
    }
}
