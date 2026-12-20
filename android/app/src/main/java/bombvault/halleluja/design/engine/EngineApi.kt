package bombvault.halleluja.design.engine

import org.json.JSONArray
import org.json.JSONObject
import java.time.OffsetDateTime

/** One answer of the engine: the status and the text of the body. */
class Reply(val status: Int, val body: String)

/** Carries a request to the engine; the app's own sends it over loopback. */
interface Transport {
    suspend fun send(method: String, path: String, body: String? = null): Reply
}

/** The engine said no, or could not be asked. [message] is its own wording. */
class EngineRefused(message: String, val code: String = "") : Exception(message)

/** The run the engine shows progress of. */
data class Run(
    val running: Boolean = false,
    val kind: String = "",
    val total: Int = 0,
    val done: Int = 0,
    val current: String = "",
    val errors: List<String> = emptyList(),
    val installs: Int = 0,
    val cancelled: Boolean = false,
)

data class AndroidStatus(val root: Boolean, val shizuku: Boolean, val storageAccess: Boolean, val storage: String, val run: Run)

data class AppEntry(
    val packageName: String,
    val label: String,
    val versionName: String,
    val system: Boolean,
    val icon: String,
    val lastBackup: Long,
    val bytes: Long,
    val parts: List<String>,
    /** When the app itself last changed, in seconds. */
    val updatedAt: Long = 0,
)

data class AppVersion(val id: Long, val packageName: String, val part: String, val at: Long, val bytes: Long, val protected: Boolean)

data class FileSet(val id: String, val name: String, val path: String, val lastBackup: Long)

/** One state of a file set in the repository. */
data class FileSnapshot(val id: String, val at: Long, val bytes: Long)

/** A run the engine wrote down. [finishedAt] is 0 while it goes. */
data class EngineRun(
    val id: String,
    val kind: String,
    val domain: String,
    val target: String,
    val status: String,
    val startedAt: Long,
    val finishedAt: Long,
    val bytes: Long,
    val error: String,
) {
    val running: Boolean get() = status == "running"
    val ok: Boolean get() = status == "success"
}

/** The versions of the programs the engine brings along, empty for one that did not answer. */
data class Versions(val restic: String, val rclone: String)

data class Repo(val id: String, val name: String, val repo: String)

data class WifiState(val saved: Int, val lastBackup: Long)

data class Template(
    val id: String,
    val name: String,
    val cadence: String,
    val charging: Boolean,
    val unmeteredWifi: Boolean,
    val builtin: Boolean,
    val lastRunAt: Long = 0,
)

/** The engine's HTTP API as the app's screens use it. */
class EngineApi(private val transport: Transport) {
    suspend fun status(): AndroidStatus {
        val o = get("/api/android/status")
        return AndroidStatus(
            root = o.optBoolean("root"),
            shizuku = o.optBoolean("shizuku"),
            storageAccess = o.optBoolean("storageAccess"),
            storage = o.optString("storage"),
            run = run(o.optJSONObject("run")),
        )
    }

    suspend fun apps(): List<AppEntry> = list(get("/api/android/apps").optJSONArray("apps")) { a ->
        AppEntry(
            packageName = a.getString("package"),
            label = a.optString("label", a.getString("package")),
            versionName = a.optString("versionName"),
            system = a.optBoolean("system"),
            icon = a.optString("icon"),
            lastBackup = a.optLong("lastBackup"),
            bytes = a.optLong("bytes"),
            parts = strings(a.optJSONArray("parts")),
            updatedAt = a.optLong("updatedAt") / 1000,
        )
    }

    suspend fun backup(packages: List<String>, parts: List<String>, repo: String = "") {
        post("/api/android/apps/backup", runBody(packages, parts, repo))
    }

    suspend fun restore(packages: List<String>, parts: List<String>, repo: String = "", deviceIds: Boolean = false) {
        post("/api/android/apps/restore", runBody(packages, parts, repo).put("ssaid", deviceIds))
    }

    suspend fun versions(packageName: String): List<AppVersion> =
        list(get("/api/android/apps/$packageName/versions").optJSONArray("versions")) { v ->
            AppVersion(
                id = v.getLong("id"),
                packageName = v.optString("package", packageName),
                part = v.optString("part"),
                at = v.optLong("at"),
                bytes = v.optLong("bytes"),
                protected = v.optBoolean("protected"),
            )
        }

    /** Stops the app run that goes now, after the app it is on. */
    suspend fun cancel(): Boolean = post("/api/android/cancel", JSONObject()).optBoolean("cancelled")

    suspend fun restoreVersion(id: Long) {
        post("/api/android/versions/$id/restore", JSONObject())
    }

    suspend fun wifi(): WifiState = get("/api/android/wifi").let { WifiState(it.optInt("saved"), it.optLong("lastBackup")) }

    suspend fun backupWifi(repo: String) {
        post("/api/android/wifi/backup", JSONObject().put("repo", repo))
    }

    suspend fun restoreWifi() {
        post("/api/android/wifi/restore", JSONObject())
    }

    suspend fun repos(): List<Repo> = list(get("/api/repos").optJSONArray("repos")) { Repo(it.getString("id"), it.optString("name"), it.optString("repo")) }

    suspend fun createRepo(name: String, repo: String): Repo {
        val o = post("/api/repos", JSONObject().put("name", name).put("repo", repo)).optJSONObject("repo")
            ?: throw EngineRefused("the engine did not name the new place")
        return Repo(o.getString("id"), o.optString("name", name), o.optString("repo", repo))
    }

    suspend fun fileSets(): List<FileSet> = list(get("/api/files").optJSONArray("fileSets")) {
        FileSet(it.getString("id"), it.optString("name"), it.optString("path"), it.optLong("lastBackup"))
    }

    suspend fun createFileSet(name: String, path: String, excludes: List<String>, repo: String): FileSet {
        val body = JSONObject().put("name", name).put("path", path).put("excludes", JSONArray(excludes)).put("enabled", true).put("repo", repo)
        return FileSet(post("/api/files/sets", body).getString("id"), name, path, 0)
    }

    suspend fun deleteFileSet(id: String) {
        send("DELETE", "/api/files/sets/$id", null)
    }

    suspend fun backupFileSets(ids: List<String>) {
        post("/api/files/backup-all", JSONObject().put("ids", JSONArray(ids)))
    }

    suspend fun snapshots(setId: String): List<FileSnapshot> = list(get("/api/files/sets/$setId/snapshots").optJSONArray("snapshots")) {
        FileSnapshot(it.getString("id"), OffsetDateTime.parse(it.getString("time")).toEpochSecond(), it.optJSONObject("summary")?.optLong("total_bytes_processed") ?: 0)
    }

    suspend fun runs(limit: Int = 20): List<EngineRun> = list(get("/api/runs?limit=$limit").optJSONArray("runs")) { r ->
        EngineRun(
            id = r.optString("id"),
            kind = r.optString("kind"),
            domain = r.optString("domain"),
            target = r.optString("target"),
            status = r.optString("status"),
            startedAt = r.optLong("startedAt"),
            finishedAt = r.optLong("finishedAt"),
            bytes = r.optLong("bytes"),
            error = r.optString("error"),
        )
    }

    /** Stops the backup of the file set [name], which the engine keys as files:name. */
    suspend fun cancelFileSet(name: String) {
        post("/api/backup/cancel", JSONObject().put("key", "files:$name"))
    }

    /** Brings [snapshotId] of a file set back, to [target] below shared storage or to where it came from. */
    suspend fun restoreFileSet(id: String, snapshotId: String, target: String? = null) {
        val body = JSONObject().put("snapshotId", snapshotId).put("confirm", true)
        if (target != null) body.put("targetPath", target)
        post("/api/files/sets/$id/restore", body)
    }

    /** Sets when the file sets back themselves up, and leaves every other setting of the engine alone. */
    suspend fun scheduleFiles(cadence: String) {
        val settings = get("/api/settings").getJSONObject("settings")
        if (settings.optString("filesSchedule") == cadence && settings.optBoolean("filesEnabled")) return
        send("PUT", "/api/settings", settings.put("filesSchedule", cadence).put("filesEnabled", true))
    }

    suspend fun versions(): Versions = get("/api/versions").let { o ->
        fun text(key: String) = if (o.isNull(key)) "" else o.getString(key)
        Versions(text("restic"), text("rclone"))
    }

    /** Stores an SMB, WebDAV, SFTP or S3 remote and returns the location restic reaches it at. */
    suspend fun addRemote(name: String, type: String, fields: Map<String, String>, password: String): String {
        val body = JSONObject().put("name", name).put("type", type).put("password", password)
        for ((k, v) in fields) body.put(k, v)
        return post("/api/offsite/rclone-remote", body).getString("location")
    }

    suspend fun templates(): List<Template> = list(get("/api/android/templates").optJSONArray("templates")) { t ->
        val c = t.optJSONObject("conditions")
        Template(
            id = t.getString("id"),
            name = t.optString("name"),
            cadence = t.optString("cadence"),
            charging = c?.optBoolean("charging") ?: false,
            unmeteredWifi = c?.optBoolean("unmeteredWifi") ?: false,
            builtin = t.optBoolean("builtin"),
            lastRunAt = t.optLong("lastRunAt"),
        )
    }

    /** Saves a template for the apps the person installed but for the [excluded] ones, new when [id] is empty. */
    suspend fun saveTemplate(
        id: String,
        name: String,
        cadence: String,
        parts: List<String>,
        excluded: Set<String>,
        charging: Boolean,
        unmeteredWifi: Boolean,
        repo: String,
    ) {
        val body = JSONObject()
            .put("name", name)
            .put("select", JSONObject().put("user", true).put("system", false).put("exclude", JSONArray(excluded.sorted())))
            .put("parts", JSONArray(parts))
            .put("cadence", cadence)
            .put("conditions", JSONObject().put("charging", charging).put("unmeteredWifi", unmeteredWifi))
        if (repo.isNotEmpty()) body.put("repo", repo)
        if (id.isEmpty()) post("/api/android/templates", body) else send("PUT", "/api/android/templates/$id", body)
    }

    suspend fun deleteTemplate(id: String) {
        send("DELETE", "/api/android/templates/$id", null)
    }

    /** The key that opens this phone's backups. */
    suspend fun backupKey(): String = get("/api/backup-key").getString("key")

    private fun runBody(packages: List<String>, parts: List<String>, repo: String) =
        JSONObject().put("packages", JSONArray(packages)).put("parts", JSONArray(parts)).put("repo", repo)

    private fun run(o: JSONObject?): Run = if (o == null) Run() else Run(
        running = o.optBoolean("running"),
        kind = o.optString("kind"),
        total = o.optInt("total"),
        done = o.optInt("done"),
        current = o.optString("current"),
        errors = strings(o.optJSONArray("errors")),
        installs = o.optInt("installs"),
        cancelled = o.optBoolean("cancelled"),
    )

    private suspend fun get(path: String) = send("GET", path, null)

    private suspend fun post(path: String, body: JSONObject) = send("POST", path, body)

    private suspend fun send(method: String, path: String, body: JSONObject?): JSONObject {
        val reply = transport.send(method, path, body?.toString())
        val o = try {
            JSONObject(reply.body)
        } catch (_: org.json.JSONException) {
            throw EngineRefused("the engine answered ${reply.status}")
        }
        if (reply.status !in 200..299 || !o.optBoolean("ok")) throw EngineRefused(o.optString("error", "the engine answered ${reply.status}"), o.optString("code"))
        return o
    }

    private fun strings(a: JSONArray?): List<String> = if (a == null) emptyList() else (0 until a.length()).map { a.getString(it) }

    private fun <T> list(a: JSONArray?, read: (JSONObject) -> T): List<T> =
        if (a == null) emptyList() else (0 until a.length()).mapNotNull { a.optJSONObject(it)?.let(read) }
}
