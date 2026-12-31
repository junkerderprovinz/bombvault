package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AndroidStatus
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject
import java.io.File
import java.security.MessageDigest
import kotlin.reflect.KMutableProperty0

/** Why the phone turned down a change of a server, under the [code] the server reads. */
enum class Refusal(val code: String) {
    /** The person changed something on the phone after the server's page was opened. */
    Changed("changed"),

    /** It names something a server may not touch. */
    Fields("fields"),
    Values("values"),

    /** An app, folder or plan that is not on the phone, or a part only root reaches. */
    Missing("missing"),
    Failed("failed"),
}

/** What a change came to: why it was [refused], or else whether it moved the [schedule] or the [selection]. */
data class Took(val refused: Refusal? = null, val schedule: Boolean = false, val selection: Boolean = false)

/**
 * This phone's schedule and selection as a server of the group sees them, and
 * the only way it may change them. A change names only what [Wish] knows, fits
 * the phone as the server last saw it and goes in whole or not at all.
 */
class RemotePlan(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val device: String,
    private val root: File,
    private val filesAllowed: () -> Boolean,
) {
    private val schedule = ScheduleModel(api, store)
    private val files = FilesModel(api, root)

    /** The engine's part of what can be changed. */
    private class Held(val status: AndroidStatus, val folders: List<Folder>, val plans: List<Plan>)

    private suspend fun held() = Held(api.status(), files.folders(), schedule.plans().filter { !it.cleanup && it.timing != null })

    /** What a server gets to see: the settings, the state they are in, what there is to choose and what waits for the person. */
    suspend fun report(): JSONObject {
        settle()
        val held = held()
        val settings = settings(held)
        return JSONObject()
            .put("state", stateOf(settings))
            .put("settings", settings)
            .put("choices", choices(held, api.apps().filter { !it.system }.map { it.packageName to it.label }))
            .put("needs", JSONArray(store.askedRecords.map { it.engine } + listOfNotNull(FILES.takeIf { store.askedFolders.isNotEmpty() })))
    }

    /** Puts [wanted] in, or returns null when the person does not agree any more. */
    suspend fun take(wanted: JSONObject, agreed: () -> Boolean): Took? {
        val wish = try {
            Wish.read(wanted.getJSONObject("settings"))
        } catch (e: WishRefused) {
            return Took(e.why)
        } catch (_: JSONException) {
            return Took(Refusal.Values)
        }
        val held = held()
        val installed = api.apps().map { it.packageName }.toSet()
        val now = settings(held)
        if (!agreed()) return null
        if (wanted.optString("state") != stateOf(now)) return Took(Refusal.Changed)
        if (!fits(wish, held, installed)) return Took(Refusal.Missing)

        val undo = wayBack()
        return try {
            write(wish, held)
            schedule.save()
            wish.plans?.forEach { (id, timing) ->
                val plan = held.plans.first { it.id == id }
                if (plan.timing != timing) schedule.change(id, plan.name, timing, plan.parts)
            }
            wish.folders?.let { move(it, held.folders) }
            api.keepChoices(device, store.snapshot())
            val then = settings(held())
            fun moved(names: List<String>) = names.any { now[it].toString() != then[it].toString() }
            Took(schedule = moved(WHEN), selection = moved(WHAT))
        } catch (_: EngineRefused) {
            undo()
            try {
                schedule.save()
            } catch (_: EngineRefused) {
                // The next change on the phone writes the plans again.
            }
            Took(Refusal.Failed)
        }
    }

    /** Takes in the folders that waited for the app to read files. */
    private suspend fun settle() {
        val waiting = store.askedFolders
        if (waiting.isEmpty() || !filesAllowed()) return
        waiting.filter { File(root, it).isDirectory }.forEach { files.add(it.split('/'), place()) }
        store.askedFolders = emptySet()
    }

    private fun place() = store.storage?.repo.orEmpty()

    private fun fits(wish: Wish, held: Held, installed: Set<String>): Boolean {
        val reaches = held.status.root || held.status.records
        val added = wish.folders.orEmpty() - folders(held)
        return (wish.excluded.orEmpty() - store.excluded).all { it in installed } &&
            (!filesAllowed() || added.all { File(root, it).isDirectory }) &&
            (reaches || (wish.records.orEmpty() - records(held)).isEmpty()) &&
            wish.plans.orEmpty().keys.all { id -> held.plans.any { it.id == id } } &&
            (held.status.root || wish.wifi != true)
    }

    private fun write(wish: Wish, held: Held) {
        wish.on?.let { store.scheduleOn = it }
        wish.timing?.let { store.timing = it }
        wish.onlyWifi?.let { store.onlyWifi = it }
        wish.onlyCharging?.let { store.onlyCharging = it }
        wish.minBattery?.let { store.minBattery = it }
        wish.excluded?.let { store.excluded = it }
        wish.accounts?.let { store.accounts = it }
        if (held.status.root) wish.wifi?.let { store.wifi = it }
        wish.records?.let { wanted ->
            val before = records(held)
            store.records = store.records - (before - wanted) + wanted
            store.askedRecords = (store.askedRecords + (wanted - before)) - store.recordsFor(held.status)
        }
    }

    private suspend fun move(wanted: Set<String>, there: List<Folder>) {
        val added = wanted - there.map { it.path }.toSet()
        if (filesAllowed()) added.forEach { files.add(it.split('/'), place()) } else store.askedFolders = added
        there.filter { it.path !in wanted }.forEach { files.remove(it) }
    }

    private fun records(held: Held) = store.recordsFor(held.status) + store.askedRecords

    private fun folders(held: Held) = held.folders.map { it.path }.toSet() + store.askedFolders

    private fun settings(held: Held) = JSONObject()
        .put("on", store.scheduleOn)
        .put("cadence", store.timing.cadence)
        .put("onlyWifi", store.onlyWifi)
        .put("onlyCharging", store.onlyCharging)
        .put("minBattery", store.minBattery)
        .put("excluded", JSONArray(store.excluded.sorted()))
        .put("folders", JSONArray(folders(held).sorted()))
        .put("records", JSONArray(records(held).sorted().map { it.engine }))
        .put("accounts", JSONArray(store.accounts.sorted().map { it.engine }))
        .put("wifi", held.status.root && store.wifi)
        .put("plans", JSONArray(held.plans.sortedBy { it.id }.map { JSONObject().put("id", it.id).put("cadence", it.timing!!.cadence) }))

    private fun choices(held: Held, apps: List<Pair<String, String>>): JSONObject {
        val records = if (held.status.root || held.status.records) PhoneRecord.entries else emptyList()
        return JSONObject()
            .put("apps", JSONArray(apps.map { (name, label) -> JSONObject().put("package", name).put("label", label) }))
            .put("folders", JSONArray(if (filesAllowed()) nearFolders() else emptyList<String>()))
            .put("records", JSONArray(records.map { it.engine }))
            .put("accounts", JSONArray(records.filter { it.inAccounts }.map { it.engine }))
            .put("wifi", held.status.root)
            .put("plans", JSONArray(held.plans.map { JSONObject().put("id", it.id).put("name", it.name) }))
    }

    /** The folders of shared storage and those one level below, which is where people keep what they choose. */
    private fun nearFolders(): List<String> = subfolders(root)
        .flatMap { top -> listOf(top.name) + subfolders(top).map { "${top.name}/${it.name}" } }
        .take(FOLDERS_MAX)

    private fun subfolders(dir: File): List<File> =
        dir.listFiles { f -> f.isDirectory && !f.name.startsWith(".") }.orEmpty().sortedBy { it.name.lowercase() }

    /** Names [settings], so a change made from older ones is told apart. */
    private fun stateOf(settings: JSONObject): String {
        val text = JSONArray((WHEN + WHAT).map { settings.get(it).let { v -> if (it == "plans") planLines(v as JSONArray) else v } }).toString()
        return MessageDigest.getInstance("SHA-256").digest(text.toByteArray()).take(16).joinToString("") { "%02x".format(it) }
    }

    private fun planLines(plans: JSONArray) = JSONArray((0 until plans.length()).map { plans.getJSONObject(it).run { getString("id") + " " + getString("cadence") } })

    /** Takes note of what [write] and [move] change in the store and returns the way back. */
    private fun wayBack(): () -> Unit {
        val undo = listOf(
            keep(store::scheduleOn), keep(store::timing), keep(store::onlyWifi), keep(store::onlyCharging), keep(store::minBattery),
            keep(store::excluded), keep(store::wifi), keep(store::accounts), keep(store::records), keep(store::askedRecords), keep(store::askedFolders),
        )
        return { undo.forEach { it() } }
    }

    private fun <T> keep(choice: KMutableProperty0<T>): () -> Unit = choice.get().let { before -> { choice.set(before) } }

    companion object {
        private const val FILES = "files"
        private const val FOLDERS_MAX = 500
        private val WHEN = listOf("on", "cadence", "onlyWifi", "onlyCharging", "minBattery", "plans")
        private val WHAT = listOf("excluded", "folders", "records", "accounts", "wifi")
    }
}

private class WishRefused(val why: Refusal) : Exception()

/** The parts of a schedule and a selection a server may name. What it leaves out is null and stays as it is. */
private class Wish(
    val on: Boolean?,
    val timing: Timing?,
    val onlyWifi: Boolean?,
    val onlyCharging: Boolean?,
    val minBattery: Int?,
    val excluded: Set<String>?,
    val folders: Set<String>?,
    val records: Set<PhoneRecord>?,
    val accounts: Set<PhoneRecord>?,
    val wifi: Boolean?,
    val plans: Map<String, Timing>?,
) {
    companion object {
        private val FIELDS = setOf("on", "cadence", "onlyWifi", "onlyCharging", "minBattery", "excluded", "folders", "records", "accounts", "wifi", "plans")
        private val PLAN_FIELDS = setOf("id", "cadence")
        private const val LIST_MAX = 5_000
        private const val NAME_MAX = 1_000
        private const val DAYS_MAX = 366
        private const val DAY = 24 * 60

        fun read(o: JSONObject): Wish {
            only(o, FIELDS)
            return Wish(
                on = o.typed("on"),
                timing = o.typed<String>("cadence")?.let(::timing),
                onlyWifi = o.typed("onlyWifi"),
                onlyCharging = o.typed("onlyCharging"),
                minBattery = o.typed<Int>("minBattery")?.also { if (it !in 0..100) refuse() },
                excluded = o.words("excluded"),
                folders = o.words("folders")?.onEach { if (!isFolder(it)) refuse() },
                records = o.words("records")?.map(::record)?.toSet(),
                accounts = o.words("accounts")?.map(::record)?.onEach { if (!it.inAccounts) refuse() }?.toSet(),
                wifi = o.typed("wifi"),
                plans = o.typed<JSONArray>("plans")?.let { list -> items(list).associate { plan(it as? JSONObject ?: refuse()) } },
            )
        }

        private fun plan(o: JSONObject): Pair<String, Timing> {
            only(o, PLAN_FIELDS)
            return (o.typed<String>("id") ?: refuse()) to timing(o.typed<String>("cadence") ?: refuse())
        }

        private fun only(o: JSONObject, fields: Set<String>) {
            if (o.keys().asSequence().any { it !in fields }) throw WishRefused(Refusal.Fields)
        }

        private fun refuse(): Nothing = throw WishRefused(Refusal.Values)

        private inline fun <reified T> JSONObject.typed(key: String): T? = if (has(key)) get(key) as? T ?: refuse() else null

        private fun JSONObject.words(key: String): Set<String>? = typed<JSONArray>(key)?.let { list ->
            items(list).map { word -> (word as? String)?.takeIf { it.isNotEmpty() && it.length <= NAME_MAX && it.none(Char::isISOControl) } ?: refuse() }.toSet()
        }

        private fun items(list: JSONArray): List<Any> = if (list.length() > LIST_MAX) refuse() else (0 until list.length()).map { list.get(it) }

        private fun record(name: String) = PhoneRecord.entries.firstOrNull { it.engine == name } ?: refuse()

        private fun timing(cadence: String): Timing {
            val timing = Timing.of(cadence)
            val fits = timing != null && timing.count >= 1 && timing.restDays <= DAYS_MAX && timing.minutes in 0 until DAY && timing.cadence == cadence
            return if (fits) timing else refuse()
        }

        /** A path below shared storage, without a hidden folder or a way back up. */
        private fun isFolder(path: String) = path.split('/').all { it.isNotBlank() && !it.startsWith(".") && it.none { c -> c in "\\:*?\"<>|" } }
    }
}
