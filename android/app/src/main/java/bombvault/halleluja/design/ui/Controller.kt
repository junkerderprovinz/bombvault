package bombvault.halleluja.design.ui

import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import android.content.Context
import android.os.Environment
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.model.BackupModel
import bombvault.halleluja.design.model.FilesModel
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.Repeat
import bombvault.halleluja.design.model.RestoreModel
import bombvault.halleluja.design.model.ScheduleModel
import bombvault.halleluja.design.model.ServerJob
import bombvault.halleluja.design.model.ServerView
import bombvault.halleluja.design.model.Storage
import bombvault.halleluja.design.model.StorageModel
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.model.readActivity
import io.github.junkerderprovinz.glimstone.GlimToastAction
import io.github.junkerderprovinz.glimstone.GlimToastState
import bombvault.halleluja.design.model.stepTime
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

/** The state of the screens and what they ask of the engine and the activity. */
class AppController(
    private val context: Context,
    val host: Host,
    private val store: PhoneStore,
    private val api: EngineApi,
    val scope: CoroutineScope,
) {
    val backup = BackupModel(api, store, FilesModel(api, Environment.getExternalStorageDirectory()))
    val restore = RestoreModel(api, store)
    val storage = StorageModel(api, store)
    private val schedule = ScheduleModel(api, store)
    val toasts = GlimToastState()

    private var rev by mutableIntStateOf(0)
    private inline fun <T> read(f: () -> T): T {
        rev
        return f()
    }

    private fun write(f: () -> Unit) {
        f()
        rev++
    }

    var route by mutableStateOf(if (store.welcomed) "" else WELCOME)
        private set

    fun go(to: String) {
        route = to
    }

    /** One level up, or false on a tab where Back leaves the app. */
    fun back(): Boolean {
        val i = route.lastIndexOf('/')
        if (i < 0) return false
        route = route.substring(0, i)
        return true
    }

    val welcomed get() = read { store.welcomed }
    val phoneMode get() = read { store.phoneMode }
    val storageChoice: Storage? get() = read { store.storage }
    val theme get() = read { store.theme }
    val keyWritten get() = read { store.keyWritten }
    val scheduleOn get() = read { store.scheduleOn }
    val scheduleMinutes get() = read { store.scheduleMinutes }
    val repeat get() = read { store.repeat }
    val onlyWifi get() = read { store.onlyWifi }
    val onlyCharging get() = read { store.onlyCharging }
    val excluded get() = read { store.excluded }
    val lastRun get() = read { store.lastRun }
    fun group(key: String) = read { store.group(key) }
    fun setGroup(key: String, on: Boolean) = write { store.setGroup(key, on) }

    fun setTheme(t: Theme) = write { store.theme = t }

    fun tabs(servers: List<Server>): List<String> =
        buildList {
            if (phoneMode) {
                add(BACKUP)
                add(RESTORE)
            }
            if (servers.isNotEmpty()) add(SERVER)
            add(SETTINGS)
        }

    fun setStorage(s: Storage) = write { store.storage = s }

    fun failedText(): String = context.getString(R.string.ui_stor_fail)

    fun storageSaved() {
        rev++
        toasts.show(context.getString(R.string.ui_stor_saved))
        route = "$SETTINGS/speicherort"
    }

    fun welcomeDone(phone: Boolean, server: Boolean) {
        write {
            store.welcomed = true
            if (phone) store.phoneMode = true
        }
        if (phone) host.switchPhone(true)
        startTour(phone, server)
        route = SETTINGS
    }

    fun addPhone() {
        write {
            store.welcomed = true
            store.phoneMode = true
        }
        host.switchPhone(true)
        startTour(true, false)
    }

    fun skipWelcome() = write { store.welcomed = true }

    var tour by mutableStateOf<List<String>>(emptyList())
        private set

    private fun startTour(phone: Boolean, server: Boolean) {
        tour = buildList {
            if (phone) addAll(listOf("storage", "access", "key"))
            if (server) add("server")
        }
    }

    fun endTour() {
        tour = emptyList()
    }

    fun backupNow() {
        scope.launch {
            if (store.group("handy")) {
                try {
                    api.backupWifi()
                } catch (_: EngineRefused) {
                    toasts.show(context.getString(R.string.ui_wifi_fail))
                }
            }
            val apps = store.group("apps")
            val perms = store.group("handy")
            if (apps || perms) backup.backupAll(apps, perms)
            backup.backupFiles(store.group("media"), store.group("files"))
            backup.refresh()
        }
    }

    /** Brings back the file sets named [names], which the engine holds when they were backed up. */
    fun restoreSets(names: List<String>) {
        scope.launch {
            try {
                api.fileSets().filter { it.name in names }.forEach { api.restoreFileSet(it.id) }
                toasts.show(context.getString(R.string.ui_restore_started))
            } catch (_: EngineRefused) {
                toasts.show(context.getString(R.string.ui_restore_start_fail))
            }
        }
    }

    fun restoreWifi() {
        scope.launch {
            try {
                api.restoreWifi()
                toasts.show(context.getString(R.string.ui_restore_started))
            } catch (_: EngineRefused) {
                toasts.show(context.getString(R.string.ui_restore_start_fail))
            }
        }
    }

    fun restorePermissions(packages: List<String>) {
        scope.launch {
            try {
                api.restore(packages, listOf("perms"), store.storage?.repo ?: "")
                toasts.show(context.getString(R.string.ui_restore_started))
            } catch (_: EngineRefused) {
                toasts.show(context.getString(R.string.ui_restore_start_fail))
            }
        }
    }

    fun cancelBackup() {
        scope.launch {
            backup.cancel()
            toasts.show(context.getString(R.string.ui_backup_stopped))
        }
    }

    fun backupSelected() {
        scope.launch { backup.backupSelected() }
    }

    fun excludeSelected() {
        val picked = backup.state.value.selected
        val allOut = picked.all { it in store.excluded }
        val before = store.excluded
        backup.excludeSelected()
        rev++
        toasts.show(
            context.getString(if (allOut) R.string.ui_toast_in else R.string.ui_toast_out),
            action = GlimToastAction(context.getString(R.string.ui_undo)) {
                store.excluded = before
                rev++
                scope.launch { backup.refresh() }
            },
        )
    }

    fun saveSchedule() {
        rev++
        scope.launch {
            try {
                schedule.save()
            } catch (_: EngineRefused) {
                toasts.show(context.getString(R.string.ui_sched_fail))
            }
        }
    }

    fun setScheduleOn(on: Boolean) {
        store.scheduleOn = on
        saveSchedule()
    }

    fun stepSchedule(by: Int) {
        store.scheduleMinutes = stepTime(store.scheduleMinutes, by)
        saveSchedule()
    }

    fun setRepeat(r: Repeat) {
        store.repeat = r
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
        toasts.show(context.getString(R.string.ui_key_thanks))
    }

    val engineUp: Boolean get() = host.state.value.access.engine == EngineState.Running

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
        scope.launch {
            var waited = 0
            while (host.state.value.group.joining?.connected != true && waited < PAIR_WAIT_MS) {
                delay(POLL_MS)
                waited += POLL_MS.toInt()
            }
            if (host.state.value.group.joining?.connected != true) {
                host.cancelJoin()
                pair = PairUi.Failed
                return@launch
            }
            host.adopt()
            waited = 0
            while (host.state.value.servers.isEmpty() && waited < PAIR_WAIT_MS) {
                delay(POLL_MS)
                waited += POLL_MS.toInt()
            }
            val name = host.state.value.servers.firstOrNull()?.name
            pair = if (name == null) PairUi.Failed else PairUi.Done(name)
        }
    }

    var serverAt by mutableIntStateOf(0)
    var serverUi by mutableStateOf<ServerUi>(ServerUi.Asking)
        private set
    var warningClosed by mutableStateOf("")

    suspend fun loadServer(server: Server) {
        if (serverUi !is ServerUi.Ready) serverUi = ServerUi.Asking
        val answer = host.activity(server)
        val view = if (answer.status == 200) readActivity(answer.body) else null
        serverUi = if (view == null) ServerUi.Unreachable else ServerUi.Ready(view)
    }

    /** Asks [server] for a login on its receiver and returns the address of this phone's folder there, or null. */
    suspend fun receiverLocation(server: Server): String? {
        val answer = host.tell(server, "/api/group/peer/phone-receiver", "{}")
        return if (answer.status == 200) bombvault.halleluja.design.model.receiverLocation(answer.body) else null
    }

    fun unpair(server: Server) {
        host.unpair(server)
        toasts.show(context.getString(R.string.ui_unpaired))
    }

    /** Starts [job] on [server]. A container or VM job takes its [name]. */
    fun startJob(server: Server, job: ServerJob) {
        val (kind, name) = job.start ?: return
        scope.launch {
            val answer = host.tell(server, "/api/group/peer/run/$kind", JSONObject().put("name", name).toString())
            toasts.show(context.getString(if (answer.status == 200) R.string.ui_job_started else R.string.ui_job_start_fail))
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

    fun copyKey() {
        val key = keyText ?: return
        host.copy(key)
        toasts.show(context.getString(R.string.ui_key_copied))
    }

    /** Picks the settings back up once a file has been put in, and lets go of the step. */
    fun settingsRestored() {
        rev++
        host.restoreCancel()
        toasts.show(context.getString(R.string.ui_file_loaded))
    }

    companion object {
        const val WELCOME = "willkommen"
        const val BACKUP = "sichern"
        const val RESTORE = "wiederherstellen"
        const val SERVER = "server"
        const val SETTINGS = "einstellungen"
        private const val PAIR_WAIT_MS = 20_000
        private const val POLL_MS = 400L
    }
}
