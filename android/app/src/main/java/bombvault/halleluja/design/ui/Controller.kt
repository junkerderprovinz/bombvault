package bombvault.halleluja.design.ui

import android.content.Context
import android.os.Build
import android.os.Environment
import android.os.SystemClock
import androidx.annotation.PluralsRes
import androidx.annotation.StringRes
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import bombvault.halleluja.design.ApkInstaller
import bombvault.halleluja.design.BackupTile
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.PhoneAccess
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Versions
import bombvault.halleluja.design.model.BackupModel
import bombvault.halleluja.design.model.BackupNow
import bombvault.halleluja.design.model.BatteryModel
import bombvault.halleluja.design.model.BatteryState
import bombvault.halleluja.design.model.CheckModel
import bombvault.halleluja.design.model.CleanupModel
import bombvault.halleluja.design.model.CloudModel
import bombvault.halleluja.design.model.CleanupUi
import bombvault.halleluja.design.model.FilesModel
import bombvault.halleluja.design.model.Folder
import bombvault.halleluja.design.model.LockAfter
import bombvault.halleluja.design.model.Look
import bombvault.halleluja.design.model.MakerRulesModel
import bombvault.halleluja.design.model.MoveStep
import bombvault.halleluja.design.model.NoteBlock
import bombvault.halleluja.design.model.OpenPointsModel
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.Plan
import bombvault.halleluja.design.model.PlanPart
import bombvault.halleluja.design.model.RestoreModel
import bombvault.halleluja.design.model.RootStep
import bombvault.halleluja.design.model.ScheduleModel
import bombvault.halleluja.design.model.ServerJob
import bombvault.halleluja.design.model.ServerModel
import bombvault.halleluja.design.model.ServerReports
import bombvault.halleluja.design.model.ServerUi
import bombvault.halleluja.design.model.Storage
import bombvault.halleluja.design.model.StorageModel
import bombvault.halleluja.design.model.StorageRoomModel
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.model.Timing
import bombvault.halleluja.design.model.noteBlocks
import bombvault.halleluja.design.model.recordsToBringBack
import bombvault.halleluja.design.model.releasesToShow
import bombvault.halleluja.design.moveModel
import bombvault.halleluja.design.phoneName
import bombvault.halleluja.design.reason
import bombvault.halleluja.design.reasonText
import bombvault.halleluja.design.recoveryModel
import bombvault.halleluja.design.signInModel
import bombvault.halleluja.design.rootModel
import bombvault.halleluja.design.thisPhone
import io.github.junkerderprovinz.glimstone.GlimListSelection
import io.github.junkerderprovinz.glimstone.GlimToastAction
import io.github.junkerderprovinz.glimstone.GlimToastSeverity
import io.github.junkerderprovinz.glimstone.GlimToastState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.io.File

sealed interface PairUi {
    data class Form(val refused: PhraseError? = null) : PairUi
    data object Busy : PairUi
    data object Failed : PairUi

    /** The words were right, and a server has to let the phone in. */
    data object Approval : PairUi
    data class Done(val name: String) : PairUi
}

/** Apps a quick action takes together: [Lost] and [Newer] come back, the others are about backups. */
enum class Lot { Missing, Updated, Removed, Lost, Newer }

/** What a folder is chosen for. */
enum class FolderUse { Storage, Backup, Restore, Move }

/** The window over the page. */
sealed interface Window {
    data object AllApps : Window
    data class OneApp(val packageName: String, val fromList: Boolean) : Window
    data object PickApps : Window
    data class Quick(val lot: Lot) : Window

    /** The backup that ended [at]. */
    data class Stand(val at: Long) : Window
    data object NewPlan : Window
    data class OnePlan(val plan: Plan) : Window

    /** The protection and the note of the chosen backup. */
    data object OneBackup : Window
    data class PickFolder(val use: FolderUse) : Window

    /** The kinds of place in one [area] of [PLACES]. */
    data class PickPlace(val area: String) : Window
    data object Cleanup : Window
    data object Tile : Window
    data object News : Window
    data object Scan : Window
    data object Shizuku : Window
    data class Donate(val give: Give) : Window

    /** Asks for three words of the recovery key. */
    data object KeyQuiz : Window
}

/** The page Back shows from [route], or null where it leaves the app. [entry] is the setting that was opened from [tab]. */
internal fun pageBefore(route: String, entry: String, tab: String): String? = when {
    route == entry || route == AppController.SETTINGS -> tab
    '/' in route -> route.substringBeforeLast('/')
    route != AppController.OVERVIEW && route != AppController.WELCOME -> AppController.OVERVIEW
    else -> null
}

/** The way into the settings, for Back to lead out of them again. */
internal class SettingsWay {
    private var tab = AppController.OVERVIEW
    private var entry = ""

    /** Notes that the gear or a link opened [page] from [from]. */
    fun opened(page: String, from: String) {
        tab = from
        entry = page
    }

    /** Whoever sees the list of settings goes on from there, whatever was opened first. */
    fun shown(route: String) {
        if (route == AppController.SETTINGS) entry = ""
    }

    fun forget() {
        entry = ""
    }

    fun before(route: String): String? = pageBefore(route, entry, tab)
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
    val backup = BackupModel(api, store, FilesModel(api, Environment.getExternalStorageDirectory()), BackupNow(api, store, device)) { host.state.value.access.files }
    val restore = RestoreModel(api, store, thisPhone(), ApkInstaller.installs(context), context::reason)
    val storage = StorageModel(api, store)
    private val schedule = ScheduleModel(api, store)
    val battery = BatteryModel({ PhoneAccess.battery(context) }, host::openBattery)
    val makerRules = MakerRulesModel(Build.MANUFACTURER, host::openMakerPage, host::openAppDetails)
    val root = rootModel(context)
    val tile = BackupTile.model(context)
    val room = StorageRoomModel(api, store)
    val openPoints = OpenPointsModel(store, battery.state, room.state)
    val cleanup = CleanupModel(api, store, room)
    val check = CheckModel(api, store)
    val move = moveModel(context, api, store)
    val recovery = recoveryModel(context, api)
    val signIn = signInModel(context, api)
    val cloud = CloudModel(api)
    private val servers = ServerModel(host::activity, host::ask, ServerReports(File(context.filesDir, "reports")))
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
        changed()
    }

    private fun changed() {
        rev++
        openPoints.refresh()
    }

    private val running get() = host.state.value.version

    /** Whether an update brought something the person has not looked at. */
    val newsWaits get() = read { store.newsWaits(running) }

    /** Opens the news of every release since the last look, which counts as having seen them. */
    fun openNews() {
        newsShown = releasesToShow(context.assets.list("").orEmpty().asList(), store.newsSeen, running)
        write { store.newsSeen = running }
        window = Window.News
    }

    /** The releases the news window shows, the newest first. */
    var newsShown by mutableStateOf<List<String>>(emptyList())
        private set

    fun notesOf(release: String): List<NoteBlock> = noteBlocks(context.assets.open("v$release.md").bufferedReader().use { it.readText() })

    init {
        store.beginNews(running)
    }

    /** Reads again what Android may have changed while another page was in front. */
    fun resumed() {
        val before = battery.state.value
        battery.refresh()
        root.refresh()
        tile.refresh()
        noteAllowed()
        if (before == BatteryState.Optimised && battery.state.value == BatteryState.Exempt) say(R.string.ui_battery_done)
    }

    /** Whether a question of Android is open, whose answer its asker notes. */
    private var asking = false

    /** Takes in what was allowed on Android's settings page. */
    private fun noteAllowed() {
        val fresh = host.state.value.records - store.allowed
        if (asking || fresh.isEmpty()) return
        store.answered(fresh, fresh)
        if (engineRuns) saveSchedule() else changed()
    }

    private suspend fun askRecords(records: Set<PhoneRecord>): Set<PhoneRecord> {
        asking = true
        try {
            return host.askRecords(records).also { store.answered(records, it) }
        } finally {
            asking = false
        }
    }

    /** Runs [bringBack] with the [records] Android refused and with the way to leave the place of the SMS app when it was taken for them. */
    private suspend fun withRecords(records: Set<PhoneRecord>, bringBack: suspend (Set<PhoneRecord>, (suspend () -> Unit)?) -> Unit) {
        val allowed = recordsToBringBack(records, root.state.value.on, ::askRecords, host::askForSms)
        bringBack(records - allowed, if (host.state.value.standsIn) host::leaveSms else null)
        // What gave up before its end has not left the place yet.
        host.leaveSms()
    }

    private var bringingBack: Job? = null

    private fun bringBack(work: suspend () -> Unit) {
        if (bringingBack?.isActive != true) bringingBack = scope.launch { work() }
    }

    /** Brings back what the open window lists. */
    fun restoreGo() = bringBack {
        val records = PhoneRecord.of(restore.state.value.sheet?.records.orEmpty().map { it.part })
        withRecords(records) { refused, giveBack ->
            restore.restore(refused.associateWith { context.getString(it.label) + ": " + context.getString(R.string.ui_not_allowed) }, notInstalled = context.getString(R.string.ui_run_failed), giveBack)
        }
    }

    var route by mutableStateOf(if (store.welcomed) OVERVIEW else WELCOME)
        private set

    var window by mutableStateOf<Window?>(null)

    private val way = SettingsWay()

    fun go(to: String) {
        if (to.startsWith(SETTINGS) && !route.startsWith(SETTINGS)) {
            if (route != WELCOME && !moving) way.opened(to, route) else way.forget()
        }
        show(to)
    }

    private fun show(to: String) {
        marked.clear()
        window = null
        if (moving && to != MOVE && !to.startsWith(STORAGE)) leaveMove()
        route = to
        way.shown(to)
    }

    /** One level up, or false on the first page, where Back leaves the app. */
    fun back(): Boolean {
        val up = route.substringBeforeLast('/')
        when {
            route == MOVE -> moveBack()
            moving && up == STORAGE -> show(MOVE)
            up in PLACES -> {
                show(if (moving) MOVE else STORAGE)
                window = Window.PickPlace(up)
            }
            else -> show(way.before(route) ?: return false)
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

    /** Runs [work] and tells with [failure] when the engine does not go along, and why where the app has words for it. */
    private fun attempt(@StringRes failure: Int, work: suspend () -> Unit) = scope.launch {
        try {
            work()
        } catch (e: EngineRefused) {
            val why = reasonText(e.code)?.let { context.getString(it) }
            toasts.show(listOfNotNull(context.getString(failure), why).joinToString(" "), GlimToastSeverity.Fail)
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
    val keep get() = read { store.keep }
    val minBattery get() = read { store.minBattery }
    val wifi get() = read { store.wifi }
    fun recordSwitch(record: PhoneRecord, root: Boolean, granted: Set<PhoneRecord>) = read { store.switchOf(record, root, granted) }
    val accounts get() = read { store.accounts }
    val lockAfter get() = read { store.lockAfter }
    val lockBiometrics get() = read { store.lockBiometrics }
    val dismissed get() = read { store.dismissed }

    fun setTheme(t: Theme) = write { store.theme = t }

    fun setLook(change: (Look) -> Look) = write { store.look = change(store.look) }

    fun setWifi(on: Boolean) {
        store.wifi = on
        saveSchedule()
    }

    fun setRecord(record: PhoneRecord, on: Boolean) {
        write { store.records = if (on) store.records + record else store.records - record }
        scope.launch {
            if (on && !root.state.value.on) askRecords(setOf(record))
            saveSchedule()
        }
    }

    fun setAccounts(record: PhoneRecord, on: Boolean) {
        store.accounts = if (on) store.accounts + record else store.accounts - record
        saveSchedule()
    }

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
        changed()
        show(STORAGE)
        say(R.string.ui_stor_saved)
    }

    /** Makes the folder at [path] on [volume] the place of the backups. */
    fun chooseStorage(volume: PhoneVolume, path: List<String>) = attempt(R.string.ui_stor_fail) {
        storage.chooseFolder(volume.volume, path, (listOf(volume.label) + path).joinToString("/"))
        storageSaved()
    }

    /** Makes [folder] on the remote called [name] at [location] the place of the backups. */
    fun chooseRemote(kind: String, name: String, location: String, folder: String) {
        if (moving) {
            show(MOVE)
            withEngine { move.chooseRemote(kind, name, location, folder) }
            return
        }
        attempt(R.string.ui_stor_fail) {
            storage.saveFolder(kind, name, location, folder)
            storageSaved()
        }
    }

    /** Whether the backups of an old phone are being brought over, where the storage pages choose its place and not this phone's own. */
    var moving by mutableStateOf(false)
        private set

    /** Whether the move waits for the engine, which a phone that is being set up starts only now. */
    var moveWaits by mutableStateOf(false)
        private set
    private var moveWork: Job? = null
    private var moveFrom = WELCOME

    fun startMove() {
        moveFrom = route
        moving = true
        if (!store.phoneMode) host.switchPhone(true)
        show(MOVE)
    }

    /** Shows a move that went on while the app was closed. */
    fun followMove() {
        if (moving) return
        moving = true
        show(MOVE)
    }

    fun moveFolder(volume: PhoneVolume, path: List<String>) =
        withEngine { move.chooseFolder(volume.volume, path, (listOf(volume.label) + path).joinToString("/")) }

    fun moveLook(key: String) = withEngine { move.look(key) }

    /** Asks for root and looks again, since root brings in the data of the apps. */
    fun moveRoot(on: Boolean) = withEngine {
        val before = root.state.value.on
        switchRoot(on)
        if (root.state.value.on == before) return@withEngine
        // The engine starts over with the new rights.
        waitFor(RESTART_MS) { !engineRuns }
        if (waitFor(ENGINE_MS) { engineRuns }) move.lookAgain()
    }

    fun moveGo() = bringBack {
        withRecords(move.state.value.records) { refused, giveBack ->
            move.withoutRecords(refused)
            move.start(giveBack)
        }
        if (store.storage != null) changed()
    }

    fun moveDone() {
        move.seen()
        write { store.welcomed = true }
        show(OVERVIEW)
    }

    private val engineRuns get() = host.state.value.access.engine == EngineState.Running

    private fun withEngine(work: suspend () -> Unit) {
        moveWork = scope.launch {
            moveWaits = !engineRuns
            val up = waitFor(ENGINE_MS) { engineRuns }
            moveWaits = false
            if (up) work() else warn(R.string.ui_engine_failed)
        }
    }

    private fun moveBack() {
        val step = move.state.value.step
        if (step == MoveStep.Run) return
        if (step == MoveStep.Done) return moveDone()
        moveWork?.cancel()
        moveWaits = false
        scope.launch { if (!move.back()) show(moveFrom) }
    }

    private fun leaveMove() {
        moving = false
        moveWork?.cancel()
        moveWaits = false
        scope.launch { move.cancel() }
        if (!store.phoneMode) host.switchPhone(false)
    }

    fun cancelSignIn() {
        scope.launch {
            try {
                signIn.cancel()
            } catch (_: EngineRefused) {
                // An engine that does not answer has no sign-in open either.
            }
        }
    }

    fun askBattery() {
        if (!battery.ask()) warn(R.string.no_app)
    }

    fun openMakerRules() {
        if (!makerRules.open()) warn(R.string.no_app)
    }

    /** Turns root on or off and says what the root manager answered. */
    private suspend fun switchRoot(on: Boolean) {
        if (!on) return root.turnOff()
        root.turnOn()
        val now = root.state.value
        if (now.on) say(R.string.ui_root_yes) else if (now.step == RootStep.Refused) warn(R.string.ui_root_no)
    }

    fun useRoot(on: Boolean) {
        scope.launch { switchRoot(on) }
    }

    /** Lists what the clean-up window offers, after one that still runs has ended. */
    suspend fun listCleanUp(lot: Lot?) {
        do {
            if (lot == null) cleanup.open() else cleanup.openRemoved()
        } while (cleanup.state.value.phase == CleanupUi.Phase.Done)
    }

    /** Deletes what the open clean-up window lists. It goes on when that is closed. */
    fun cleanUp(lot: Lot?) {
        scope.launch {
            val ui = cleanup.state.value
            val (text, count) = if (lot == null) R.plurals.ui_clean_done to ui.chosen.size else R.plurals.ui_gone_done to ui.removed.size
            cleanup.start()
            if (cleanup.state.value.phase != CleanupUi.Phase.Done) return@launch
            if (window == Window.Cleanup || window == Window.Quick(Lot.Removed)) window = null
            sayText(many(text, count))
            restore.refresh()
            cleanup.count()
        }
    }

    /** Closes a notice for good, until the hidden ones are asked for again. */
    fun dismiss(notice: String) = write { store.dismissed += notice }

    fun welcomeDone(phone: Boolean, server: Boolean) {
        write {
            store.welcomed = true
            if (phone) {
                store.phoneMode = true
                store.keep = PhoneStore.DEFAULT_KEEP
            }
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

    fun savePermissions(app: String, on: Boolean) {
        backup.savePermissions(app, on)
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
        attempt(R.string.ui_sched_fail) {
            schedule.save()
            loadPlans()
            // A planned backup starts in the engine, which hands these on to a later phone.
            api.keepChoices(device, store.snapshot())
        }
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

    fun setKeep(n: Int) {
        store.keep = n
        saveSchedule()
    }

    fun setMinBattery(percent: Int) {
        store.minBattery = percent
        saveSchedule()
    }

    fun changeBackup(note: String, protected: Boolean) = attempt(R.string.ui_backup_fail) {
        restore.change(note, protected)
        say(R.string.ui_backup_saved)
    }

    suspend fun followCheck() {
        try {
            check.follow()
        } catch (_: EngineRefused) {
            // The row keeps saying what it knew.
        }
    }

    fun checkBackups() = attempt(R.string.ui_check_start_fail) { check.start() }
    fun setAutoCheck(on: Boolean) = attempt(R.string.ui_sched_fail) { check.setAuto(on) }
    fun setCheckPercent(percent: Int) = attempt(R.string.ui_sched_fail) { check.setPercent(percent) }

    /** The person's own plans beside the main one. */
    var plans by mutableStateOf<List<Plan>>(emptyList())
        private set

    /** When the main plan runs next in Unix seconds, or null while it is off or the engine has not said. */
    var nextRun by mutableStateOf<Long?>(null)
        private set

    suspend fun loadPlans() {
        try {
            plans = schedule.plans()
            nextRun = schedule.nextRun()
        } catch (_: EngineRefused) {
            // The plans on screen stay until the engine answers again.
        }
    }

    /** Adds a plan that backs up [parts], or a clean-up that spares backups younger than [olderThanDays] when there are none. */
    fun addPlan(name: String, timing: Timing, parts: Set<PlanPart>, olderThanDays: Int) = attempt(R.string.ui_sched_fail) {
        if (parts.isEmpty()) schedule.addCleanup(name, timing, olderThanDays) else schedule.add(name, timing, parts)
        loadPlans()
        say(R.string.ui_plan_added)
    }

    /** Changes [plan] to what [addPlan] takes, but without a [timing] it runs when it did. */
    fun changePlan(plan: Plan, name: String, timing: Timing?, parts: Set<PlanPart>, olderThanDays: Int) = attempt(R.string.ui_sched_fail) {
        schedule.change(plan.id, name, timing, parts, olderThanDays)
        loadPlans()
        say(R.string.ui_backup_saved)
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

    fun keyWrittenDown() {
        write { store.keyWritten = true }
        say(R.string.ui_key_thanks)
    }

    fun copyKey() {
        val key = recovery.state.value
        host.copy(key.words.joinToString(" ").ifEmpty { key.hex })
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
            if (!waitFor(PAIR_WAIT_MS) { host.state.value.group.joining?.connected == true }) {
                host.cancelJoin()
                pair = PairUi.Failed
                return@launch
            }
            host.adopt()
            fun added() = host.state.value.servers.firstOrNull { it.id !in known }
            waitFor(PAIR_WAIT_MS) { added() != null }
            if (added() == null && host.state.value.group.waiting) {
                pair = PairUi.Approval
                while (added() == null && pair == PairUi.Approval) delay(POLL_MS)
                if (pair != PairUi.Approval) return@launch
            }
            pair = (added() ?: host.state.value.servers.firstOrNull())?.let { PairUi.Done(it.name) } ?: PairUi.Failed
        }
    }

    /** Pairs with the [code] of a scan, which can name a relay of its own after the words. */
    fun scanned(code: String) {
        window = null
        say(R.string.ui_scan_done)
        pairGo(code)
    }

    private suspend fun waitFor(atMost: Long, there: () -> Boolean): Boolean {
        var waited = 0L
        while (!there() && waited < atMost) {
            delay(POLL_MS)
            waited += POLL_MS
        }
        return there()
    }

    var serverAt by mutableIntStateOf(0)
    private var asked by mutableStateOf<Map<String, ServerUi>>(emptyMap())

    fun serverUi(server: Server): ServerUi = asked[server.id] ?: ServerUi.Asking

    suspend fun loadServer(server: Server) {
        val ui = servers.look(server)
        asked = asked + (server.id to ui)
        if (ui !is ServerUi.Ready) return
        openPoints.server(server.id, server.name, ui.report.view)
        val now = SystemClock.elapsedRealtime()
        if (ui.report.changesPhones && now - (visited[server.id] ?: -VISIT_AGAIN_MS) >= VISIT_AGAIN_MS) {
            visited[server.id] = now
            host.visitPlan(server)
        }
    }

    /** When each server last saw this phone's plan, so an open page does not carry it there with every look. */
    private val visited = mutableMapOf<String, Long>()

    fun letPlan(server: Server, on: Boolean) {
        host.letPlan(server, on)
        changed()
    }

    /** Shows what a visit to a server brought along. */
    suspend fun planVisited() {
        changed()
        loadPlans()
        backup.loadFolders()
    }

    /** Asks for what a server put into the backup and Android has not let the app read. */
    fun allowAsked() {
        val records = store.askedRecords
        if (records.isEmpty()) {
            host.openFilesAccess()
            return
        }
        scope.launch {
            askRecords(records)
            saveSchedule()
        }
    }

    /** Asks [server] for a login on its receiver and returns the address of this phone's folder there, or null. */
    suspend fun receiverLocation(server: Server): String? {
        val answer = host.tell(server, "/api/group/peer/phone-receiver", "{}")
        return if (answer.status == 200) bombvault.halleluja.design.model.receiverLocation(answer.body) else null
    }

    fun unpair(server: Server) {
        host.unpair(server)
        openPoints.forgetServer(server.id)
        servers.forget(server)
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

    fun unlockSettings(password: String) {
        scope.launch { host.importing.unlock(password) }
    }

    /** Picks the settings back up once a file has been put in, and lets go of the step. */
    fun settingsRestored() {
        changed()
        host.importing.cancel()
        say(R.string.ui_file_loaded)
    }

    companion object {
        private const val VISIT_AGAIN_MS = 60_000L
        const val WELCOME = "willkommen"
        const val MOVE = "umzug"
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
        const val SIGN_IN_AGAIN = "$STORAGE/anmelden"
        private const val PAIR_WAIT_MS = 20_000L

        /** Longer than the engine itself waits for its first answer. */
        private const val ENGINE_MS = 100_000L
        private const val RESTART_MS = 5000L
        private const val POLL_MS = 400L
    }
}
