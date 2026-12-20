package bombvault.halleluja.design.ui

import android.content.Context
import android.os.Environment
import androidx.annotation.PluralsRes
import androidx.annotation.StringRes
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Versions
import bombvault.halleluja.design.model.BackupModel
import bombvault.halleluja.design.model.BackupNow
import bombvault.halleluja.design.model.FilesModel
import bombvault.halleluja.design.model.Folder
import bombvault.halleluja.design.model.LockAfter
import bombvault.halleluja.design.model.Look
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.Plan
import bombvault.halleluja.design.model.RestoreModel
import bombvault.halleluja.design.model.ScheduleModel
import bombvault.halleluja.design.model.ServerJob
import bombvault.halleluja.design.model.ServerView
import bombvault.halleluja.design.model.Storage
import bombvault.halleluja.design.model.StorageModel
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.model.Timing
import bombvault.halleluja.design.model.readActivity
import bombvault.halleluja.design.phoneName
import io.github.junkerderprovinz.glimstone.GlimListSelection
import io.github.junkerderprovinz.glimstone.GlimToastAction
import io.github.junkerderprovinz.glimstone.GlimToastSeverity
import io.github.junkerderprovinz.glimstone.GlimToastState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

sealed interface PairUi {
    data class Form(val refused: PhraseError? = null) : PairUi
    data object Busy : PairUi
    data object Failed : PairUi
    data class Done(val name: String) : PairUi
}

sealed interface ServerUi {
    data object Asking : ServerUi
    data object Unreachable : ServerUi
    data class Ready(val view: ServerView) : ServerUi
}

/** Apps a quick action backs up together. */
enum class Lot { Missing, Updated }

/** What a folder is chosen for. */
enum class FolderUse { Storage, Backup, Restore }

/** The window over the page. */
sealed interface Window {
    data object AllApps : Window
    data class OneApp(val packageName: String, val fromList: Boolean) : Window
    data object PickApps : Window
    data class Quick(val lot: Lot) : Window
    data object NewPlan : Window
    data class PickFolder(val use: FolderUse) : Window
}

/** The state of the screens and what they ask of the engine and the activity. */
class AppController(
    private val context: Context,
    val host: Host,
    private val store: PhoneStore,
    private val api: EngineApi,
    val scope: CoroutineScope,
) {
    private val device = phoneName(context)
    val backup = BackupModel(api, store, FilesModel(api, Environment.getExternalStorageDirectory()), BackupNow(api, store, device))
    val restore = RestoreModel(api, store)
    val storage = StorageModel(api, store)
    private val schedule = ScheduleModel(api, store)
    val toasts = GlimToastState()

    /** The rows of the page the person marked by a long press. */
    val marked = GlimListSelection<String>()

    private var rev by mutableIntStateOf(0)
    private inline fun <T> read(f: () -> T): T {
        rev
        return f()
    }

    private fun write(f: () -> Unit) {
        f()
        rev++
    }

    var route by mutableStateOf(if (store.welcomed) OVERVIEW else WELCOME)
        private set

    var window by mutableStateOf<Window?>(null)

    // The gear opens the settings from any tab, and Back leads there again.
    private var tab = OVERVIEW

    fun go(to: String) {
        if (to.startsWith(SETTINGS) && !route.startsWith(SETTINGS) && route != WELCOME) tab = route
        show(to)
    }

    private fun show(to: String) {
        marked.clear()
        window = null
        route = to
    }

    /** One level up, or false on the first page, where Back leaves the app. */
    fun back(): Boolean {
        val i = route.lastIndexOf('/')
        when {
            i >= 0 -> show(route.substring(0, i))
            route == SETTINGS -> show(tab)
            route != OVERVIEW && route != WELCOME -> show(OVERVIEW)
            else -> return false
        }
        return true
    }

    /** Says that something worked, which the person can choose not to hear. */
    fun say(@StringRes text: Int, vararg args: Any) = sayText(context.getString(text, *args))

    private fun sayText(text: String) {
        if (!host.state.value.quiet) toasts.show(text)
    }

    fun warn(@StringRes text: Int) = toasts.show(context.getString(text), GlimToastSeverity.Fail)

    private fun many(@PluralsRes text: Int, count: Int) = context.resources.getQuantityString(text, count, count)

    /** Runs [work] and tells with [failure] when the engine does not go along. */
    private fun attempt(@StringRes failure: Int, work: suspend () -> Unit) = scope.launch {
        try {
            work()
        } catch (_: EngineRefused) {
            warn(failure)
        }
    }

    val phoneMode get() = read { store.phoneMode }
    val storageChoice: Storage? get() = read { store.storage }
    val theme get() = read { store.theme }
    val look get() = read { store.look }
    val keyWritten get() = read { store.keyWritten }
    val scheduleOn get() = read { store.scheduleOn }
    val timing get() = read { store.timing }
    val onlyWifi get() = read { store.onlyWifi }
    val onlyCharging get() = read { store.onlyCharging }
    val wifi get() = read { store.wifi }
    val lockAfter get() = read { store.lockAfter }
    val lockBiometrics get() = read { store.lockBiometrics }
    val dismissed get() = read { store.dismissed }

    fun setTheme(t: Theme) = write { store.theme = t }

    fun setLook(change: (Look) -> Look) = write { store.look = change(store.look) }

    fun setWifi(on: Boolean) = write { store.wifi = on }

    fun setLockAfter(l: LockAfter) = write { store.lockAfter = l }

    fun setLockBiometrics(on: Boolean) = write { store.lockBiometrics = on }

    fun showHints() {
        write { store.dismissed = emptySet() }
        say(R.string.ui_hints_back)
    }

    fun tabs(servers: List<Server>): List<String> = buildList {
        add(OVERVIEW)
        if (phoneMode) addAll(listOf(BACKUP, RESTORE, HISTORY))
        if (servers.isNotEmpty()) add(SERVER)
    }

    private fun storageSaved() {
        rev++
        show(STORAGE)
        say(R.string.ui_stor_saved)
    }

    /** Makes the folder at [path] on [volume] the place of the backups. */
    fun chooseStorage(volume: PhoneVolume, path: List<String>) = attempt(R.string.ui_stor_fail) {
        storage.chooseFolder(volume.volume, path, (listOf(volume.label) + path).joinToString("/"))
        storageSaved()
    }

    /** Makes [folder] on the remote called [name] at [location] the place of the backups. */
    fun chooseRemote(kind: String, name: String, location: String, folder: String) = attempt(R.string.ui_stor_fail) {
        storage.saveFolder(kind, name, location, folder)
        storageSaved()
    }

    fun welcomeDone(phone: Boolean, server: Boolean) {
        write {
            store.welcomed = true
            if (phone) store.phoneMode = true
        }
        if (phone) host.switchPhone(true)
        startTour(phone, server)
    }

    fun addPhone() = welcomeDone(phone = true, server = false)

    fun skipWelcome() {
        write { store.welcomed = true }
        show(OVERVIEW)
    }

    /** The steps of the tour that are still to come. */
    var tour by mutableStateOf<List<String>>(emptyList())
        private set
    private var tourAt = 0

    private fun startTour(phone: Boolean, server: Boolean) {
        tour = buildList {
            if (phone) addAll(listOf(TOUR_STORAGE, TOUR_ACCESS, TOUR_KEY))
            if (server) add(TOUR_SERVER)
        }
        show(SETTINGS)
    }

    fun tourStep(i: Int) {
        tourAt = i
    }

    /** Opens the page the tour points at. The steps after it wait until the person is back. */
    fun tourOpen() {
        val step = tour[tourAt]
        tour = tour.drop(tourAt + 1)
        show("$SETTINGS/$step")
    }

    fun endTour() {
        tour = emptyList()
    }

    fun backupNow() {
        if (store.storage == null) {
            go(STORAGE)
            return
        }
        attempt(R.string.ui_backup_start_fail) { if (!backup.backupAll()) warn(R.string.ui_wifi_fail) }
    }

    fun backup(packages: List<String>) {
        marked.clear()
        window = null
        attempt(R.string.ui_backup_start_fail) { backup.backup(packages) }
    }

    fun cancelBackup() = attempt(R.string.ui_backup_stop_fail) {
        backup.cancel()
        say(R.string.ui_backup_stopped)
    }

    /** Takes the marked apps out of the backup, or back in where all of them are out, with a way to undo it. */
    fun moveMarked() {
        val picked = marked.selected.toSet()
        val before = store.excluded
        val allOut = picked.all { it in before }
        marked.clear()
        exclude(if (allOut) before - picked else before + picked)
        toasts.show(
            many(if (allOut) R.plurals.ui_toast_in else R.plurals.ui_toast_out, picked.size),
            action = GlimToastAction(context.getString(R.string.ui_undo)) { exclude(before) },
        )
    }

    /** The schedule names the apps it leaves out, so it is written again with every change. */
    fun exclude(packages: Set<String>) {
        backup.exclude(packages)
        saveSchedule()
    }

    fun addFolder(path: List<String>) = attempt(R.string.ui_folder_fail) {
        if (backup.addFolder(path)) say(R.string.ui_folder_added) else warn(R.string.ui_folder_taken)
    }

    fun removeFolder(folder: Folder) = attempt(R.string.ui_folder_fail) {
        backup.removeFolder(folder)
        say(R.string.ui_folder_removed)
    }

    private fun saveSchedule() {
        rev++
        attempt(R.string.ui_sched_fail) { schedule.save() }
    }

    fun setScheduleOn(on: Boolean) {
        store.scheduleOn = on
        saveSchedule()
    }

    fun setTiming(t: Timing) {
        store.timing = t
        saveSchedule()
    }

    fun setOnlyWifi(on: Boolean) {
        store.onlyWifi = on
        saveSchedule()
    }

    fun setOnlyCharging(on: Boolean) {
        store.onlyCharging = on
        saveSchedule()
    }

    /** The person's own plans beside the main one. */
    var plans by mutableStateOf<List<Plan>>(emptyList())
        private set

    suspend fun loadPlans() {
        try {
            plans = schedule.plans()
        } catch (_: EngineRefused) {
            // The plans on screen stay until the engine answers again.
        }
    }

    fun addPlan(name: String, timing: Timing) = attempt(R.string.ui_sched_fail) {
        schedule.add(name, timing)
        loadPlans()
        say(R.string.ui_plan_added)
    }

    fun deletePlan(plan: Plan) = attempt(R.string.ui_plan_delete_fail) {
        schedule.delete(plan.id)
        loadPlans()
        say(R.string.ui_plan_deleted)
    }

    var versions by mutableStateOf<Versions?>(null)
        private set

    suspend fun loadVersions() {
        versions = try {
            api.versions()
        } catch (_: EngineRefused) {
            null
        }
    }

    var keyText by mutableStateOf<String?>(null)
        private set
    var keyFailed by mutableStateOf(false)
        private set

    suspend fun loadKey() {
        try {
            keyText = api.backupKey()
            keyFailed = false
        } catch (_: EngineRefused) {
            keyFailed = true
        }
    }

    fun keyWrittenDown() {
        write { store.keyWritten = true }
        say(R.string.ui_key_thanks)
    }

    fun copyKey() {
        host.copy(keyText ?: return)
        say(R.string.ui_key_copied)
    }

    var pair by mutableStateOf<PairUi>(PairUi.Form())
        private set

    fun pairReset() {
        pair = PairUi.Form()
    }

    fun pairGo(phrase: String) {
        val refused = host.lookAt(phrase)
        if (refused != null) {
            pair = PairUi.Form(refused)
            return
        }
        pair = PairUi.Busy
        val known = host.state.value.servers.map { it.id }.toSet()
        scope.launch {
            if (!waitFor { host.state.value.group.joining?.connected == true }) {
                host.cancelJoin()
                pair = PairUi.Failed
                return@launch
            }
            host.adopt()
            waitFor { host.state.value.servers.any { it.id !in known } }
            val servers = host.state.value.servers
            pair = (servers.firstOrNull { it.id !in known } ?: servers.firstOrNull())?.let { PairUi.Done(it.name) } ?: PairUi.Failed
        }
    }

    private suspend fun waitFor(there: () -> Boolean): Boolean {
        var waited = 0L
        while (!there() && waited < PAIR_WAIT_MS) {
            delay(POLL_MS)
            waited += POLL_MS
        }
        return there()
    }

    var serverAt by mutableIntStateOf(0)
    private var asked by mutableStateOf<Map<String, ServerUi>>(emptyMap())

    fun serverUi(server: Server): ServerUi = asked[server.id] ?: ServerUi.Asking

    suspend fun loadServer(server: Server) {
        val answer = host.activity(server)
        val view = if (answer.status == 200) readActivity(answer.body) else null
        asked = asked + (server.id to if (view == null) ServerUi.Unreachable else ServerUi.Ready(view))
    }

    /** Asks [server] for a login on its receiver and returns the address of this phone's folder there, or null. */
    suspend fun receiverLocation(server: Server): String? {
        val answer = host.tell(server, "/api/group/peer/phone-receiver", "{}")
        return if (answer.status == 200) bombvault.halleluja.design.model.receiverLocation(answer.body) else null
    }

    fun unpair(server: Server) {
        host.unpair(server)
        say(R.string.ui_unpaired, server.name)
    }

    /** Starts [job] on [server]. A container or VM job takes its name along. */
    fun startJob(server: Server, job: ServerJob) {
        val (kind, name) = job.start ?: return
        scope.launch {
            val answer = host.tell(server, "/api/group/peer/run/$kind", JSONObject().put("name", name).toString())
            if (answer.status == 200) say(R.string.ui_job_started) else warn(R.string.ui_job_start_fail)
            loadServer(server)
        }
    }

    fun stopJob(server: Server, job: ServerJob) {
        val key = job.key ?: return
        scope.launch {
            host.tell(server, "/api/group/peer/cancel", JSONObject().put("key", key).toString())
            loadServer(server)
        }
    }

    /** Picks the settings back up once a file has been put in, and lets go of the step. */
    fun settingsRestored() {
        rev++
        host.restoreCancel()
        say(R.string.ui_file_loaded)
    }

    companion object {
        const val WELCOME = "willkommen"
        const val OVERVIEW = "uebersicht"
        const val BACKUP = "sichern"
        const val RESTORE = "wiederherstellen"
        const val HISTORY = "verlauf"
        const val SERVER = "server"
        const val SETTINGS = "einstellungen"
        const val TOUR_STORAGE = "speicherort"
        const val TOUR_ACCESS = "zugriff"
        const val TOUR_KEY = "schluessel"
        const val TOUR_SERVER = "server"
        const val STORAGE = "$SETTINGS/$TOUR_STORAGE"
        const val SCHEDULE = "$SETTINGS/zeitplan"
        const val KEY = "$SETTINGS/$TOUR_KEY"
        const val ACCESS = "$SETTINGS/$TOUR_ACCESS"
        const val SERVERS = "$SETTINGS/$TOUR_SERVER"
        const val PAIR = "$SERVERS/koppeln"
        const val RECEIVER = "$STORAGE/netzwerk/bombvault"
        private const val PAIR_WAIT_MS = 20_000L
        private const val POLL_MS = 400L
    }
}
