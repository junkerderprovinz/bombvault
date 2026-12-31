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

/**
 * Why something failed. [sentence] is the engine's own wording and [code] says what it is about, empty for a rare reason. [item] is the app,
 * the folder or the part of the phone it happened to, and [count] how much of something is missing.
 */
data class Failure(val sentence: String, val code: String = "", val item: String = "", val count: Long = 0)

/** The run the engine shows progress of. */
data class Run(
    val running: Boolean = false,
    val kind: String = "",
    val total: Int = 0,
    val done: Int = 0,
    val current: String = "",
    val failures: List<Failure> = emptyList(),
    val installs: Int = 0,
    val cancelled: Boolean = false,
)

/** What the engine can do on this phone. [records] says whether it reaches the messages, calls, contacts and calendars. */
data class AndroidStatus(
    val root: Boolean,
    val records: Boolean,
    val shizuku: Boolean,
    val storageAccess: Boolean,
    val storage: String,
    val run: Run,
)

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
    val versionCode: Long = 0,
    /** The version code in the newest backup of the app itself, 0 when there is none or it is unknown. */
    val backupVersionCode: Long = 0,
)

/**
 * One backup of one part of an app. [label] and the version are the app as it was then, empty and 0 when unknown.
 * [minSdk] and [abis] are what the app needs to run, known only for the app itself.
 */
data class AppVersion(
    val id: Long,
    val packageName: String,
    val part: String,
    val at: Long,
    val bytes: Long,
    val protected: Boolean,
    val label: String = "",
    val versionName: String = "",
    val versionCode: Long = 0,
    val minSdk: Int = 0,
    val abis: List<String> = emptyList(),
)

data class FileSet(val id: String, val name: String, val path: String, val lastBackup: Long)

/** One state of a file set in the repository. */
data class FileSnapshot(val id: String, val at: Long, val bytes: Long, val protected: Boolean = false)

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
    val failure: Failure?,
) {
    val running: Boolean get() = status == "running"
    val ok: Boolean get() = status == "success"
}

/**
 * One backup, restore or clean-up of the phone over its apps and folders. [plan] names the plan whose time had
 * come and is empty for one a person started. [subject] is the one app it was about, or a part of
 * the phone such as sms, and empty for several.
 */
data class PhoneRun(
    val id: String,
    val kind: String,
    val status: String,
    val startedAt: Long,
    val finishedAt: Long = 0,
    val plan: String = "",
    val subject: String = "",
    val apps: Int = 0,
    val folders: Int = 0,
    val failed: Int = 0,
    val bytes: Long = 0,
    val filesNew: Long = 0,
    val filesChanged: Long = 0,
    val filesRemoved: Long = 0,
    /** Why it failed, or what a backup that worked could not read. */
    val failure: Failure? = null,
    /** What a person wrote about the backup. */
    val note: String = "",
) {
    val running: Boolean get() = status == "running"
    val ok: Boolean get() = status == "success"

    /** Whether something of it did not work, which a run that was stopped can have too. */
    val hasFailures: Boolean get() = failed > 0 || status == "failed"

    /** How long it took in seconds, or 0 while it goes. */
    val seconds: Long get() = if (running) 0 else finishedAt - startedAt

    fun covers(at: Long): Boolean = at >= startedAt && (running || at <= finishedAt)
}

/** The versions of the programs the engine brings along, empty for one that did not answer, and of the libraries it links, by name. */
data class Versions(val restic: String, val rclone: String, val libraries: Map<String, String>)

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
    /** When it runs next if nothing holds it back, or 0 without a schedule. */
    val nextRunAt: Long = 0,
    val parts: List<String> = emptyList(),
    val folders: Boolean = false,
    /** Whether the saved networks go along. */
    val phone: Boolean = false,
    /** The parts with the messages, calls and contacts that go along. */
    val records: List<String> = emptyList(),
    /** Those of [records] that are read from accounts too. */
    val accounts: List<String> = emptyList(),
    /** Whether it deletes the backups of removed apps instead of making any. */
    val cleanup: Boolean = false,
    /** Spares younger backups in a clean-up, and 0 spares none. */
    val olderThanDays: Int = 0,
    /** How many backups of each app and folder stay, and 0 leaves that to the engine. */
    val keep: Int = 0,
    /** The battery level in percent it waits for, and 0 waits for none. */
    val minBattery: Int = 0,
)

/** One way to answer a [Question]. */
data class Choice(val value: String, val label: String)

/** What a storage asks before it can be used, such as which of several drives. The answer goes back as the setting [name]. */
data class Question(val name: String, val choices: List<Choice>)

/** The address restic reaches a storage at, or the [question] to answer first. [account] is empty where the storage does not name it. */
data class Connection(val location: String, val question: Question? = null, val account: String = "")

/** Where a sign-in in the browser stands. One the engine lost in a restart has failed. */
enum class SignInPhase { Waiting, Done, Failed }

/** How full a storage place is, with null for what the place cannot say. [signedOut] is set once it refuses the sign-in it was connected with. */
data class PlaceRoom(val used: Long? = null, val free: Long? = null, val signedOut: Boolean = false, val cardMissing: Boolean = false) {
    /** How much of the place is taken in percent, or null when that is unknown. */
    val percent: Int? get() = if (used == null || free == null || used + free <= 0) null else (used * 100 / (used + free)).toInt()

    val full: Boolean get() = (percent ?: 0) >= FULL_PERCENT

    private companion object {
        const val FULL_PERCENT = 90
    }
}

/** One backup of an app's part or of a folder. [added] is what it wrote, which is close to what deleting it frees. */
data class PhoneBackup(
    val id: String,
    val at: Long,
    val bytes: Long = 0,
    val added: Long = 0,
    val packageName: String = "",
    val part: String = "",
    val set: String = "",
    val protected: Boolean = false,
    val newest: Boolean = false,
)

/** An app that is gone from the phone, with the backups [ids] of it that a clean-up deletes. */
data class RemovedApp(val packageName: String, val ids: List<String>, val frees: Long, val label: String = "", val versionName: String = "")

/** The clean-up the engine runs or ran last. [freed] is null where the place cannot be measured. */
data class CleanupJob(
    val running: Boolean = false,
    val step: String = "",
    val percent: Int = 0,
    val deleted: Int = 0,
    val freed: Long? = null,
    val error: String = "",
    val endedAt: Long = 0,
)

/** The check of a place that runs or ran last. [failure] is null when everything it read was whole. */
data class CheckJob(val running: Boolean = false, val repo: String = "", val damaged: Boolean = false, val failure: Failure? = null, val endedAt: Long = 0) {
    /** Whether the check stopped before it could tell how the backups are. */
    val unfinished: Boolean get() = failure != null && !damaged
}

/** The last check of a place that came to a result. */
data class LastCheck(val at: Long, val damaged: Boolean)

/** The checks of a place: the one going on, the last result, whether the phone checks by itself once a month and how much each check reads. */
data class PlaceCheck(val job: CheckJob = CheckJob(), val last: LastCheck? = null, val auto: Boolean = true, val percent: Int = 5)

/** An app of an old phone. [minSdk] and [abis] are what it needs to run, 0 and empty when unknown. */
data class OldApp(
    val packageName: String,
    val label: String,
    val parts: List<String>,
    val at: Long,
    val bytes: Long,
    val minSdk: Int = 0,
    val abis: List<String> = emptyList(),
)

/** A folder of an old phone. [path] is empty when it lay outside the phone's storage, so it cannot be put back. */
data class OldSet(val name: String, val path: String, val at: Long, val bytes: Long)

/** What a storage place holds of an old phone. [settings] is null when its backups carry none. */
data class OldPhone(
    val device: String,
    val at: Long,
    val apps: List<OldApp>,
    val sets: List<OldSet>,
    val wifi: Boolean,
    /** The parts with its messages, calls and contacts. */
    val records: List<String>,
    val settings: Map<String, String>?,
)

data class MoveJob(
    val running: Boolean = false,
    val step: String = "",
    val total: Int = 0,
    val done: Int = 0,
    val current: String = "",
    val installs: Int = 0,
    val errors: List<String> = emptyList(),
    val endedAt: Long = 0,
)

/** The engine's HTTP API as the app's screens use it. */
class EngineApi(private val transport: Transport) {
    suspend fun status(): AndroidStatus {
        val o = get("/api/android/status")
        return AndroidStatus(
            root = o.optBoolean("root"),
            records = o.optBoolean("records"),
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
            versionCode = a.optLong("versionCode"),
            backupVersionCode = a.optLong("backupVersionCode"),
        )
    }

    /**
     * Backs up the apps, the networks, the [records] of the phone, those in [accounts] with what its accounts hold, and then the file sets
     * [folders] in one run.
     */
    suspend fun backup(
        packages: List<String>, parts: List<String>, repo: String = "", withoutPermissions: Set<String> = emptySet(),
        folders: List<String> = emptyList(), wifi: Boolean = false, records: List<String> = emptyList(), accounts: List<String> = emptyList(),
        keep: Int = 0,
    ) {
        val body = runBody(packages, parts, repo).put("withoutPermissions", JSONArray(withoutPermissions.sorted()))
            .put("records", JSONArray(records)).put("accounts", JSONArray(accounts))
        post("/api/android/apps/backup", body.put("folders", JSONArray(folders)).put("wifi", wifi).put("keep", keep))
    }

    /** The last backups, restores and clean-ups of the phone, the newest first. */
    suspend fun phoneRuns(limit: Int = 50): List<PhoneRun> = list(get("/api/android/runs?limit=$limit").optJSONArray("runs")) { r ->
        PhoneRun(
            id = r.getString("id"),
            kind = r.optString("kind"),
            status = r.optString("status"),
            startedAt = r.optLong("startedAt"),
            finishedAt = r.optLong("finishedAt"),
            plan = r.optString("plan"),
            subject = r.optString("subject"),
            apps = r.optInt("apps"),
            folders = r.optInt("folders"),
            failed = r.optInt("failed"),
            bytes = r.optLong("bytes"),
            filesNew = r.optLong("filesNew"),
            filesChanged = r.optLong("filesChanged"),
            filesRemoved = r.optLong("filesRemoved"),
            failure = failure(r),
            note = r.optString("note"),
        )
    }

    /** Changes one backup: the note of its [run], and the protection of the [versions] and folder snapshots by set it wrote. */
    suspend fun changeBackup(run: String, versions: List<Long>, folders: Map<String, String>, note: String? = null, protected: Boolean? = null) {
        val sets = folders.map { (set, snapshot) -> JSONObject().put("set", set).put("snapshot", snapshot) }
        val body = JSONObject().put("run", run).put("versions", JSONArray(versions)).put("folders", JSONArray(sets))
        send("PATCH", "/api/android/backup", body.putOpt("note", note).putOpt("protected", protected))
    }

    suspend fun versions(packageName: String): List<AppVersion> = versionsAt("/api/android/apps/$packageName/versions")

    /** The backups of every app, also of those that are gone from the phone. */
    suspend fun allVersions(): List<AppVersion> = versionsAt("/api/android/versions")

    private suspend fun versionsAt(path: String): List<AppVersion> = list(get(path).optJSONArray("versions")) { v ->
        AppVersion(
            id = v.getLong("id"),
            packageName = v.getString("package"),
            part = v.optString("part"),
            at = v.optLong("at"),
            bytes = v.optLong("bytes"),
            protected = v.optBoolean("protected"),
            label = v.optString("label"),
            versionName = v.optString("versionName"),
            versionCode = v.optLong("versionCode"),
            minSdk = v.optInt("minSdk"),
            abis = strings(v.optJSONArray("abis")),
        )
    }

    /** Stops the app run that goes now, after the app it is on. */
    suspend fun cancel(): Boolean = post("/api/android/cancel", JSONObject()).optBoolean("cancelled")

    /** Brings the backups [ids] back in one run, into their apps or as files into the folder [target] below shared storage. */
    suspend fun restoreVersions(ids: List<Long>, deviceIds: Boolean = false, target: String? = null) {
        post("/api/android/apps/restore", JSONObject().put("versions", JSONArray(ids)).put("ssaid", deviceIds).put("target", target ?: ""))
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
        val o = post("/api/repos", JSONObject().put("name", name).put("repo", belowStorage(repo))).optJSONObject("repo")
            ?: throw EngineRefused("the engine did not name the new place")
        return Repo(o.getString("id"), o.optString("name", name), o.optString("repo", repo))
    }

    suspend fun fileSets(): List<FileSet> = list(get("/api/files").optJSONArray("fileSets")) {
        FileSet(it.getString("id"), shownName(it.optString("name")), it.optString("path"), it.optLong("lastBackup"))
    }

    suspend fun createFileSet(name: String, path: String, excludes: List<String>, repo: String): FileSet {
        val body = JSONObject().put("name", engineName(name)).put("path", belowStorage(path)).put("excludes", JSONArray(excludes)).put("enabled", true).put("repo", repo)
        return FileSet(post("/api/files/sets", body).getString("id"), name, path, 0)
    }

    suspend fun deleteFileSet(id: String) {
        send("DELETE", "/api/files/sets/$id", null)
    }

    /** Lets the backups of a file set go to the place [repo], which the engine refuses once there are some elsewhere. */
    suspend fun placeFileSet(id: String, repo: String) {
        send("PATCH", "/api/files/sets/$id", JSONObject().put("repo", repo))
    }

    suspend fun backupFileSets(ids: List<String>) {
        post("/api/files/backup-all", JSONObject().put("ids", JSONArray(ids)))
    }

    suspend fun snapshots(setId: String): List<FileSnapshot> = list(get("/api/files/sets/$setId/snapshots").optJSONArray("snapshots")) {
        FileSnapshot(
            it.getString("id"), OffsetDateTime.parse(it.getString("time")).toEpochSecond(), it.optJSONObject("summary")?.optLong("total_bytes_processed") ?: 0,
            protected = PROTECTED in strings(it.optJSONArray("tags")),
        )
    }

    suspend fun runs(limit: Int = 20): List<EngineRun> = list(get("/api/runs?limit=$limit").optJSONArray("runs")) { r ->
        EngineRun(
            id = r.optString("id"),
            kind = r.optString("kind"),
            domain = r.optString("domain"),
            target = shownName(r.optString("target")),
            status = r.optString("status"),
            startedAt = r.optLong("startedAt"),
            finishedAt = r.optLong("finishedAt"),
            bytes = r.optLong("bytes"),
            failure = failure(r),
        )
    }

    /** The names of the file sets whose backup runs now. */
    suspend fun filesRunning(): List<String> = list(get("/api/runs?limit=20").optJSONArray("runs")) { r ->
        shownName(r.optString("target")).takeIf { r.optString("domain") == "files" && r.optString("status") == "running" }
    }.filterNotNull()

    /** Stops the backup of the file set [name], which the engine keys as files:name. */
    suspend fun cancelFileSet(name: String) {
        post("/api/backup/cancel", JSONObject().put("key", "files:${engineName(name)}"))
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

    suspend fun versions(): Versions = get("/api/versions").getJSONObject("versions").let { o ->
        fun text(key: String) = if (o.isNull(key)) "" else o.getString(key)
        Versions(text("restic"), text("rclone"), list(o.optJSONArray("libraries")) { it.getString("name") to it.getString("version").removePrefix("v") }.toMap())
    }

    /**
     * Signs into a storage and keeps it once it answered, under [name] or a free
     * one. [settings] are the options rclone has for the [provider].
     * [renew] is the engine's repository of a place to sign into again, whose
     * remote and folder stay. One the login does not open is refused with the
     * code [OTHER_ACCOUNT], and the old login is kept.
     */
    suspend fun connect(provider: String, settings: Map<String, String>, dir: String = "", name: String = "", renew: String = ""): Connection {
        val body = JSONObject().put("provider", provider).put("settings", JSONObject(settings)).put("dir", dir).put("name", name)
        if (renew.isNotEmpty()) body.put("repo", renew)
        val o = post("/api/android/connect", body)
        val question = o.optJSONObject("question")?.let { q ->
            Question(q.getString("name"), list(q.optJSONArray("choices")) { Choice(it.getString("value"), it.optString("help")) })
        }
        return Connection(o.optString("location"), question, o.optString("account"))
    }

    /**
     * Puts the login in [location], the address of this phone's folder on a
     * server's receiver, into the place [repo] and every other one there. A
     * server without the backups of [repo] is refused with the code
     * [OTHER_ACCOUNT], and the old login is kept.
     */
    suspend fun renewReceiver(repo: String, location: String) {
        post("/api/android/storage/login", JSONObject().put("repo", repo).put("location", location))
    }

    /**
     * Starts the sign-in of a storage and returns the address of its page, which
     * has to open in a browser of this phone. [done] and [failed] are the lines
     * that page can end with.
     */
    suspend fun startSignIn(provider: String, settings: Map<String, String>, done: String, failed: String): String =
        post("/api/android/signin", JSONObject().put("provider", provider).put("settings", JSONObject(settings)).put("done", done).put("failed", failed)).getString("url")

    suspend fun signInPhase(): SignInPhase = when (get("/api/android/signin").optString("phase")) {
        "waiting" -> SignInPhase.Waiting
        "done" -> SignInPhase.Done
        else -> SignInPhase.Failed
    }

    suspend fun cancelSignIn() {
        send("DELETE", "/api/android/signin", null)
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
            nextRunAt = t.optLong("nextRunAt"),
            parts = strings(t.optJSONArray("parts")),
            folders = t.optBoolean("folders"),
            phone = t.optBoolean("phone"),
            records = strings(t.optJSONArray("records")),
            accounts = strings(t.optJSONArray("accounts")),
            cleanup = t.optString("task") == CLEANUP,
            olderThanDays = t.optInt("olderThanDays"),
            keep = t.optInt("keep"),
            minBattery = c?.optInt("minBattery") ?: 0,
        )
    }

    /** Saves [t], whose apps are the ones the person installed but for the [excluded] ones, as a new template when it has no id. */
    suspend fun saveTemplate(t: Template, excluded: Set<String>, withoutPermissions: Set<String>, repo: String) {
        val body = JSONObject()
            .put("name", t.name)
            .put("select", JSONObject().put("user", true).put("system", false).put("exclude", JSONArray(excluded.sorted())))
            .put("parts", JSONArray(t.parts))
            .put("withoutPermissions", JSONArray(withoutPermissions.sorted()))
            .put("folders", t.folders)
            .put("phone", t.phone)
            .put("records", JSONArray(t.records))
            .put("accounts", JSONArray(t.accounts))
            .put("task", if (t.cleanup) CLEANUP else "")
            .put("olderThanDays", t.olderThanDays)
            .put("cadence", t.cadence)
            .put("keep", t.keep)
            .put("conditions", JSONObject().put("charging", t.charging).put("unmeteredWifi", t.unmeteredWifi).put("minBattery", t.minBattery))
        if (repo.isNotEmpty()) body.put("repo", repo)
        if (t.id.isEmpty()) post("/api/android/templates", body) else send("PUT", "/api/android/templates/${t.id}", body)
    }

    suspend fun deleteTemplate(id: String) {
        send("DELETE", "/api/android/templates/$id", null)
    }

    /** The key that opens this phone's backups. */
    suspend fun backupKey(): String = get("/api/backup-key").getString("key")

    suspend fun room(repo: String): PlaceRoom =
        get("/api/android/storage?repo=$repo").let { PlaceRoom(it.longOrNull("used"), it.longOrNull("free")) }

    /** What this phone has in the place [repo], the newest first. */
    suspend fun phoneBackups(repo: String): List<PhoneBackup> =
        list(get("/api/android/backups?repo=$repo").optJSONArray("backups")) { b ->
            PhoneBackup(
                id = b.getString("id"),
                at = b.optLong("at"),
                bytes = b.optLong("bytes"),
                added = b.optLong("added"),
                packageName = b.optString("package"),
                part = b.optString("part"),
                set = shownName(b.optString("set")),
                protected = b.optBoolean("protected"),
                newest = b.optBoolean("newest"),
            )
        }

    /** Deletes the backups [ids] and frees their space. The engine deletes none when one of them has to stay. */
    suspend fun startCleanup(repo: String, ids: List<String>) {
        post("/api/android/cleanup", JSONObject().put("repo", repo).put("snapshots", JSONArray(ids)))
    }

    /** The apps that are gone from the phone and have backups in the place [repo]. */
    suspend fun removedApps(repo: String): List<RemovedApp> = list(get("/api/android/removed?repo=$repo").optJSONArray("apps")) { a ->
        RemovedApp(a.getString("package"), strings(a.optJSONArray("ids")), a.optLong("bytes"), a.optString("label"), a.optString("versionName"))
    }

    /** Deletes every backup of the removed apps [packages] that is not protected. */
    suspend fun startCleanupOfApps(repo: String, packages: List<String>) {
        post("/api/android/cleanup", JSONObject().put("repo", repo).put("packages", JSONArray(packages)))
    }

    suspend fun cleanup(): CleanupJob {
        val o = get("/api/android/cleanup").getJSONObject("cleanup")
        return CleanupJob(
            running = o.optBoolean("running"),
            step = o.optString("step"),
            percent = o.optDouble("percent", 0.0).toInt(),
            deleted = o.optInt("deleted"),
            freed = o.longOrNull("freed"),
            error = o.optString("error"),
            endedAt = o.optLong("endedAt"),
        )
    }

    /** Reads part of the backups in the place [repo] to see whether they are whole. */
    suspend fun startCheck(repo: String) {
        post("/api/android/check", JSONObject().put("repo", repo))
    }

    suspend fun check(repo: String): PlaceCheck {
        val o = get("/api/android/check?repo=$repo")
        val job = o.getJSONObject("check")
        return PlaceCheck(
            job = CheckJob(job.optBoolean("running"), job.optString("repo"), job.optBoolean("damaged"), failure(job), job.optLong("endedAt")),
            last = o.optJSONObject("last")?.let { LastCheck(it.getLong("at"), it.optBoolean("damaged")) },
            auto = o.optBoolean("auto"),
            percent = o.optInt("percent"),
        )
    }

    suspend fun setAutoCheck(on: Boolean) {
        send("PUT", "/api/android/check", JSONObject().put("auto", on))
    }

    suspend fun setCheckPercent(percent: Int) {
        send("PUT", "/api/android/check", JSONObject().put("percent", percent))
    }

    /** Hands over the name of this phone and the app's choices, which go along with the next backup for a later move. */
    suspend fun keepChoices(device: String, settings: Map<String, String>) {
        send("PUT", "/api/android/choices", JSONObject().put("device", device).put("settings", JSONObject(settings)))
    }

    suspend fun deleteRepo(id: String) {
        send("DELETE", "/api/repos/$id", null)
    }

    /** Lists what the place [repo] holds of the phone whose backups [key] opens, without writing anything there. */
    suspend fun lookAtOldPhone(repo: String, key: String): OldPhone {
        val o = post("/api/android/move/look", JSONObject().put("repo", repo).put("key", key)).getJSONObject("phone")
        return OldPhone(
            device = o.optString("device"),
            at = o.optLong("at"),
            apps = list(o.optJSONArray("apps")) { a ->
                OldApp(
                    a.getString("package"), a.optString("label"), strings(a.optJSONArray("parts")), a.optLong("at"), a.optLong("bytes"),
                    a.optInt("minSdk"), strings(a.optJSONArray("abis")),
                )
            },
            sets = list(o.optJSONArray("sets")) { OldSet(shownName(it.getString("name")), it.optString("path"), it.optLong("at"), it.optLong("bytes")) },
            wifi = o.optBoolean("wifi"),
            records = strings(o.optJSONArray("records")),
            settings = o.optJSONObject("settings")?.let { s -> s.keys().asSequence().associateWith { s.getString(it) } },
        )
    }

    /** Takes over the key of the old phone and restores what was chosen. [sets] maps each folder to the patterns its backups leave out here. */
    suspend fun startMove(repo: String, key: String, apps: List<String>, sets: Map<String, List<String>>, wifi: Boolean, records: List<String>) {
        val folders = sets.map { (name, excludes) -> JSONObject().put("name", engineName(name)).put("excludes", JSONArray(excludes)) }
        post(
            "/api/android/move",
            JSONObject().put("repo", repo).put("key", key).put("apps", JSONArray(apps)).put("sets", JSONArray(folders)).put("wifi", wifi)
                .put("records", JSONArray(records)).put("confirm", true),
        )
    }

    suspend fun move(): MoveJob {
        val o = get("/api/android/move").getJSONObject("move")
        return MoveJob(
            running = o.optBoolean("running"),
            step = o.optString("step"),
            total = o.optInt("total"),
            done = o.optInt("done"),
            current = shownName(o.optString("current")),
            installs = o.optInt("installs"),
            errors = strings(o.optJSONArray("errors")),
            endedAt = o.optLong("endedAt"),
        )
    }

    /** [location] as the engine takes it: a folder relative to the shared storage, a remote unchanged. */
    private suspend fun belowStorage(location: String): String =
        if (location.startsWith("/")) location.removePrefix(status().storage.trimEnd('/') + "/") else location

    // The engine allows no space in the name of a file set.
    private fun engineName(name: String) = name.replace(' ', '_')

    private fun shownName(name: String) = if (name.startsWith("BombVault_")) name.replace('_', ' ') else name

    private fun JSONObject.longOrNull(key: String): Long? = if (isNull(key)) null else optLong(key)

    private fun runBody(packages: List<String>, parts: List<String>, repo: String) =
        JSONObject().put("packages", JSONArray(packages)).put("parts", JSONArray(parts)).put("repo", repo)

    private fun run(o: JSONObject?): Run = if (o == null) Run() else Run(
        running = o.optBoolean("running"),
        kind = o.optString("kind"),
        total = o.optInt("total"),
        done = o.optInt("done"),
        current = o.optString("current"),
        failures = failures(o),
        installs = o.optInt("installs"),
        cancelled = o.optBoolean("cancelled"),
    )

    /** The errors of a run, with the codes the engine has for them. */
    private fun failures(run: JSONObject): List<Failure> {
        val coded = list(run.optJSONArray("failures")) { Failure(it.optString("error"), it.optString("code"), shownName(it.optString("item")), it.optLong("count")) }
        return strings(run.optJSONArray("errors")).map { line -> coded.firstOrNull { it.sentence == line } ?: Failure(line) }
    }

    /** Why [o] failed, or null where it did not. */
    private fun failure(o: JSONObject): Failure? =
        o.optString("error").ifEmpty { null }?.let { Failure(it, o.optString("errorCode"), shownName(o.optString("errorItem")), o.optLong("errorCount")) }

    private suspend fun get(path: String) = send("GET", path, null)

    private suspend fun post(path: String, body: JSONObject) = send("POST", path, body)

    private suspend fun send(method: String, path: String, body: JSONObject?): JSONObject {
        val reply = transport.send(method, path, body?.toString())
        val o = try {
            JSONObject(reply.body)
        } catch (_: org.json.JSONException) {
            throw EngineRefused("the engine answered ${reply.status}")
        }
        if (reply.status !in 200..299 || !o.optBoolean("ok")) {
            throw EngineRefused(o.optString("error", "the engine answered ${reply.status}"), o.optString("code").ifEmpty { o.optString("errorCode") })
        }
        return o
    }

    private fun strings(a: JSONArray?): List<String> = if (a == null) emptyList() else (0 until a.length()).map { a.getString(it) }

    private fun <T> list(a: JSONArray?, read: (JSONObject) -> T): List<T> =
        if (a == null) emptyList() else (0 until a.length()).mapNotNull { a.optJSONObject(it)?.let(read) }

    companion object {
        /** The code of a place that answered and refused the sign-in it has. */
        const val SIGNED_OUT = "signed-out"
        const val OTHER_ACCOUNT = "other-account"
        const val CARD_MISSING = "card-missing"
        private const val CLEANUP = "cleanup"
        private const val PROTECTED = "protected"
    }
}
