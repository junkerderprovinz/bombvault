package bombvault.halleluja.design

import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import bombvault.halleluja.design.model.CopiesModel
import bombvault.halleluja.design.model.CopyNames
import bombvault.halleluja.design.model.CopyShelf
import bombvault.halleluja.design.model.MemoryValues
import bombvault.halleluja.design.model.PasswordKeep
import bombvault.halleluja.design.model.ScheduleModel
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId

/** An engine and two servers whose nightly backups went well, seen at [now] in seconds. */
class Example(private val now: Long) : Transport {
    private class App(val id: String, val label: String, val version: String, val megabytes: Long)

    private val apps = listOf(
        App("de.danoeh.antennapod", "AntennaPod", "3.9.0", 412),
        App("im.vector.app", "Element", "1.6.40", 268),
        App("app.alextran.immich", "Immich", "2.3.1", 96),
        App("com.fsck.k9", "K-9 Mail", "10.1", 187),
        App("com.nextcloud.client", "Nextcloud", "3.33.0", 341),
        App("net.osmand.plus", "OsmAnd", "5.2.8", 1840),
        App("org.thoughtcrime.securesms", "Signal", "7.62.1", 1215),
    )
    private val folders = listOf("DCIM" to 18_400L, "Documents" to 620L, "Music" to 7_300L)

    val servers = listOf(
        Server("s1", "Tower", "https://192.168.1.20:3443/", null, member = "s1"),
        Server("s2", "Offsite", "", null, member = "s2"),
    )

    /** The moment of the backup [nights] nights before the last one, at two in the morning. */
    private fun night(nights: Long): Long {
        val today = Instant.ofEpochSecond(now).atZone(ZoneId.systemDefault()).toLocalDate()
        val last = today.atTime(LocalTime.of(2, 0)).atZone(ZoneId.systemDefault()).toEpochSecond()
        return (if (last + TOOK < now) last else last - DAY) - nights * DAY
    }

    override suspend fun send(method: String, path: String, body: String?): Reply {
        val answer = when (path.substringBefore('?')) {
            "/api/android/status" -> json("root" to true, "records" to true, "storageAccess" to true, "storage" to "/storage/emulated/0")
            "/api/android/apps" -> json("apps" to JSONArray(apps.map(::app)))
            "/api/android/versions" -> json("versions" to JSONArray((0 until NIGHTS).flatMap { n -> apps.mapIndexed { i, a -> version(a, n, i) } }))
            "/api/android/runs" -> json("runs" to JSONArray((0 until NIGHTS).map(::run)))
            "/api/android/wifi" -> json("saved" to 9, "lastBackup" to night(0))
            "/api/android/storage" -> json("used" to 268 * GB, "free" to 756 * GB)
            "/api/android/templates" -> json("templates" to JSONArray(listOf(plan())))
            "/api/android/check" -> json(
                "check" to json("running" to false),
                "last" to json("at" to night(5) + TOOK + 900, "damaged" to false, "automatic" to true),
                "auto" to true,
                "percent" to 5,
            )
            "/api/android/move" -> json("move" to json("running" to false))
            "/api/versions" -> json("versions" to json("restic" to "0.20.0", "rclone" to "1.77.0", "libraries" to JSONArray().put(json("name" to "Adiantum", "version" to "v1.1.1"))))
            "/api/files" -> json("fileSets" to JSONArray(folders.map { (name, _) -> json("id" to name, "name" to name, "path" to name, "lastBackup" to night(0)) }))
            else -> folders.firstOrNull { (name, _) -> path == "/api/files/sets/$name/snapshots" }?.let { (name, size) ->
                json("snapshots" to JSONArray((0 until NIGHTS).map { snapshot(name, size, it) }))
            } ?: json()
        }
        return Reply(200, answer.toString())
    }

    /** What ran on [server] last, as its group is told. */
    fun activity(server: Server): String {
        val jobs = if (server.id == "s1") {
            listOf("nextcloud" to "container", "immich" to "container", "paperless" to "container", "homeassistant" to "vm", "flash" to "flash")
        } else {
            listOf("documents" to "files", "photos" to "files")
        }
        val runs = jobs.mapIndexed { i, (name, domain) ->
            val at = night(0) + HOUR + i * 600
            json("target" to name, "domain" to domain, "kind" to "backup", "status" to "success", "startedAt" to at, "finishedAt" to at + 240)
        }
        return json("runs" to JSONArray(runs)).toString()
    }

    /** What [server] is. */
    fun about(server: Server): String {
        val tower = server.id == "s1"
        return json("kind" to if (tower) "container" else "server", "system" to if (tower) "Unraid" else "Debian", "version" to "10.10.1").toString()
    }

    /** How well the areas of [server] are protected. */
    fun status(server: Server): String {
        val lights = if (server.id == "s1") listOf("green", "green", "green", "amber") else listOf("green")
        return json("version" to "10.10.1", "domains" to JSONArray(lights.map { json("enabled" to true, "protection" to it) })).toString()
    }

    private fun app(a: App) = json(
        "package" to a.id, "label" to a.label, "versionName" to a.version, "versionCode" to 1, "lastBackup" to night(0) + 60,
        "bytes" to a.megabytes * MB, "parts" to JSONArray(listOf("apk", "data", "perms")), "updatedAt" to night(5) * 1000,
    )

    private fun version(a: App, nights: Long, i: Int) = json(
        "id" to nights * 100 + i + 1, "package" to a.id, "part" to "apk", "at" to night(nights) + 60, "bytes" to a.megabytes * MB,
        "label" to a.label, "versionName" to a.version, "versionCode" to 1,
    )

    private fun run(nights: Long) = json(
        "id" to "run$nights", "kind" to "backup", "status" to "success", "startedAt" to night(nights), "finishedAt" to night(nights) + TOOK,
        "plan" to ScheduleModel.NAME, "apps" to apps.size, "folders" to folders.size, "bytes" to 412 * MB,
        "filesNew" to 38 + nights, "filesChanged" to 112 - nights, "filesRemoved" to 4,
    )

    private fun snapshot(name: String, size: Long, nights: Long) = json(
        "id" to "$name$nights", "time" to Instant.ofEpochSecond(night(nights) + 200).toString(),
        "summary" to json("total_bytes_processed" to size * MB),
    )

    private fun plan() = json(
        "id" to "main", "name" to ScheduleModel.NAME, "cadence" to "daily 02:00", "nextRunAt" to night(-1),
        "conditions" to json("charging" to true, "unmeteredWifi" to true),
    )

    private fun json(vararg fields: Pair<String, Any>) = JSONObject(mapOf("ok" to true) + fields)

    private companion object {
        const val NIGHTS = 14L
        const val HOUR = 3600L
        const val DAY = 24 * HOUR
        const val TOOK = 6 * 60L
        const val MB = 1024L * 1024
        const val GB = 1024 * MB
    }
}

/** Three nights of copies in a folder that lives in memory. */
fun exampleCopies(servers: List<Server> = emptyList()): CopiesModel {
    val files = (1..3).associate { CopyNames.of(Instant.now().minusSeconds(it * 86_400L)) to "" }.toMutableMap()
    val shelf = object : CopyShelf {
        override fun names() = files.keys.toList()
        override fun write(name: String, text: String) { files[name] = text }
        override fun delete(name: String) { files.remove(name) }
    }
    val password = object : PasswordKeep {
        var kept: CharArray? = null
        override fun read() = kept?.copyOf()
        override fun write(password: CharArray?) { kept = password }
    }
    return CopiesModel(MemoryValues(), { shelf }, { SettingsBackup(servers, emptyMap(), emptyMap(), null, emptyMap()) }, ::emptyMap, password, "example")
}
