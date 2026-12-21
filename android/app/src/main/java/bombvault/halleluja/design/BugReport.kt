package bombvault.halleluja.design

import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.RandomAccessFile
import java.time.Instant
import java.time.LocalDate
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

/**
 * The bug report, laid out like the bundle the server's /api/diagnostics hands
 * out. The phone's choices go in whole, since none of them is a secret. The
 * preferences files that keep keys, the pairing and the servers give only the
 * keys named here or counts, so a secret added to them later stays out.
 */
object BugReport {
    /** The size of the engine's log that goes in, its newest part. */
    const val LOG_CAP = 1 shl 20

    fun name(day: LocalDate) = "bombvault-diagnostics-$day.zip"

    /** The end of a log file, enough for [zip] to keep LOG_CAP of it, or null when there is none. */
    fun readLog(file: File): String? {
        if (!file.exists()) return null
        return RandomAccessFile(file, "r").use { f ->
            val from = maxOf(0L, f.length() - 2L * LOG_CAP)
            f.seek(from)
            ByteArray((f.length() - from).toInt()).also(f::readFully).toString(Charsets.UTF_8)
        }
    }

    /**
     * What the phone knows when the report is asked for. [prefs] holds the
     * app's preferences files by name, each as SharedPreferences.getAll gives it.
     */
    class Facts(
        val version: String,
        val versionCode: Long,
        val android: String,
        val sdk: Int,
        val device: String,
        val abis: List<String>,
        val language: String,
        val look: String,
        val state: Map<String, Any?>,
        val prefs: Map<String, Map<String, Any?>>,
        val log: String?,
        val previousLog: String?,
    )

    fun zip(facts: Facts, now: Instant): ByteArray {
        val files = linkedMapOf(
            "summary.md" to summary(facts),
            "manifest.json" to "",
            "system.json" to JSONObject()
                .put("android", facts.android)
                .put("sdk", facts.sdk)
                .put("device", facts.device)
                .put("abis", JSONArray(facts.abis))
                .put("language", facts.language)
                .toString(2),
            "state.json" to JSONObject(facts.state.toSortedMap()).toString(2),
            "settings.json" to settings(facts.prefs).toString(2),
        )
        facts.log?.let { files["log.txt"] = scrubLog(it) }
        facts.previousLog?.let { files["log.previous.txt"] = scrubLog(it) }
        files["manifest.json"] = manifest(facts.version, now, files.keys).toString(2)

        val out = ByteArrayOutputStream()
        ZipOutputStream(out).use { zip ->
            for ((name, text) in files) {
                zip.putNextEntry(ZipEntry(name))
                zip.write(text.toByteArray())
                zip.closeEntry()
            }
        }
        return out.toByteArray()
    }

    private fun summary(f: Facts) = """
        |# BombVault for Android
        |
        |```
        |app:      ${f.version} (versionCode ${f.versionCode})
        |platform: android ${f.android} (sdk ${f.sdk})
        |device:   ${f.device}
        |language: ${f.language}
        |look:     ${f.look}
        |engine:   ${f.state["engine"] ?: "?"}
        |```
        |
    """.trimMargin()

    private val ABOUT = mapOf(
        "summary.md" to "A short summary to paste into a GitHub issue.",
        "manifest.json" to "What this file is, what was left out and what each member holds.",
        "system.json" to "The Android version, the device and the language.",
        "state.json" to "Whether the engine runs, what Android allows the app and how the phone stands with its servers.",
        "settings.json" to "The choices made in the app, with every secret removed.",
        "log.txt" to "The engine's output since it last started, scrubbed.",
        "log.previous.txt" to "The engine's output from the start before, scrubbed.",
    )

    private val REMOVED = listOf(
        "the engine's app key and its recovery copies",
        "the pairing secret, the group keys, the signing key and the phone's name in the group",
        "the names, addresses, certificate pins and member keys of the servers (only counts are included)",
        "the password that locks the settings copies",
        "which apps are left out of the backup or backed up without their permissions (only counts are included)",
        "credentials and query strings of the addresses in the engine's log",
    )

    private fun manifest(version: String, now: Instant, names: Collection<String>) = JSONObject()
        .put("product", "BombVault for Android")
        .put("version", version)
        .put("createdAt", now.toString())
        .put("redacted", true)
        .put("removedOnPurpose", JSONArray(REMOVED))
        .put(
            "notes",
            JSONArray(listOf("This is a support bundle, not a settings file. Do not restore from it.")),
        )
        .put("files", JSONArray(names.map { JSONObject().put("name", it).put("about", ABOUT[it]) }))

    private val ENGINE_KEYS = listOf("wanted", "useRoot", "rootState", "suCommand")

    private fun settings(prefs: Map<String, Map<String, Any?>>): JSONObject {
        val phone = prefs["phone"].orEmpty().toSortedMap().mapValues { (key, value) ->
            if (key == "excluded" || key == "withoutPermissions") value.toString().lines().count { it.isNotBlank() } else value
        }
        val engine = prefs["engine"].orEmpty().filterKeys { it in ENGINE_KEYS }.toSortedMap()
        val stored = prefs["servers"].orEmpty()
        val list = JSONArray(stored["list"] as? String ?: "[]").let { a -> (0 until a.length()).map(a::getJSONObject) }
        return JSONObject()
            .put("phone", JSONObject(phone))
            .put("look", JSONObject(prefs["look"].orEmpty().toSortedMap()))
            .put("engine", JSONObject(engine))
            .put("tile", JSONObject().put("added", prefs["tile"]?.get("added") == true))
            .put("copies", JSONObject().put("passwordSet", prefs["copies"]?.containsKey("password") == true))
            .put(
                "servers",
                JSONObject()
                    .put("count", list.size)
                    .put("members", list.count { it.optString("member").isNotEmpty() })
                    .put("withAddress", list.count { it.optString("url").isNotEmpty() })
                    .put("pinned", list.count { it.optString("pin").isNotEmpty() })
                    .put("behind", list.count { it.optBoolean("behind") })
                    .put("ignored", (stored["ignored"] as? Set<*>)?.size ?: 0),
            )
    }

    private val LOCATION = Regex("""\b(?:rclone|sftp|rest|s3|b2|azure|gs|swift):[^\s"']+|\bhttps?://[^\s"']*[^\s"').,;:]""")
    private val USERINFO = Regex("""[\w.+%-]*:[^\s/@]+@""")
    private val RCLONE_PARAM = Regex(""",([\w-]+)=("(?:[^"]|"")*"|'(?:[^']|'')*'|[^,:]*)""")
    private val QUERY = Regex("""[?#].*$""")
    private val NAMED_SECRET = Regex("""(?i)\b(password|passwd|secret|token|key)=\S+""")

    /**
     * Takes out what the server's scrubber takes out of a location: the
     * user:password@, an rclone connection string's values and a URL's query,
     * where webhook tokens live. Hosts stay, so a failing target can be told apart.
     */
    internal fun scrubLog(text: String): String {
        val tail = if (text.length > LOG_CAP) "[…older output dropped…]\n" + text.takeLast(LOG_CAP) else text
        val located = LOCATION.replace(tail) { m ->
            val loc = m.value
            if (loc.startsWith("http://") || loc.startsWith("https://")) {
                USERINFO.replace(loc, "[redacted]@").replace(QUERY, "?[redacted]")
            } else {
                RCLONE_PARAM.replace(USERINFO.replace(loc) { maskUserinfo(it.value) }, ",$1=[redacted]")
            }
        }
        return NAMED_SECRET.replace(located, "$1=[redacted]")
    }

    // In sftp:user@host:path the colon belongs to the scheme, so that form holds no password.
    private fun maskUserinfo(match: String): String {
        val user = match.removePrefix("sftp:")
        return when {
            user == match -> "[redacted]@"
            user.contains(':') -> "sftp:[redacted]@"
            else -> match
        }
    }
}
