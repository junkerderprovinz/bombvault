package bombvault.halleluja.design.ui

import bombvault.halleluja.design.Answer
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.LockState
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.ShizukuApps
import bombvault.halleluja.design.ShizukuEdition
import bombvault.halleluja.design.ShizukuState
import bombvault.halleluja.design.model.CopiesModel
import bombvault.halleluja.design.model.ImportModel
import bombvault.halleluja.design.model.MakerPage
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.PlanNote
import bombvault.halleluja.design.model.Volume
import kotlinx.coroutines.flow.StateFlow

data class Access(
    val supported: Boolean = true,
    val engine: EngineState = EngineState.Off,
    val files: Boolean = false,
    val shizuku: ShizukuState = ShizukuState.Missing,
    val shizukuApps: ShizukuApps = ShizukuApps(),
    val detail: String = "",
)

data class Joining(val names: List<String>, val connected: Boolean)

/** Where the phone stands with its servers. [waiting] says that one of them has to let it in first. */
data class Group(val paired: Boolean = false, val connected: Boolean = false, val waiting: Boolean = false, val joining: Joining? = null)

/** A permission an app asks for, under the name the system gives it. */
data class Permission(val name: String, val granted: Boolean)

/** What the activity knows and the screens show: the phone's access, the paired servers and the lock. */
data class HostState(
    val access: Access = Access(),
    val servers: List<Server> = emptyList(),
    /** How the last change of each server went that may change the schedule and the selection, by its id, and null before the first. */
    val planners: Map<String, PlanNote?> = emptyMap(),
    val group: Group = Group(),
    val camera: Boolean = false,
    /** The records Android lets the app read without root. */
    val records: Set<PhoneRecord> = emptySet(),
    /** The name of the SMS app, or of the one before while [standsIn] says that this app took its place. */
    val smsApp: String = "",
    val standsIn: Boolean = false,
    val lock: LockState = LockState(),
    val lockOn: Boolean = false,
    val lockAvailable: Boolean = false,
    val oled: Boolean = false,
    val quiet: Boolean = false,
    /** The kinds of notices that reach the person, which Android can block too. */
    val notices: Set<NoticeKind> = emptySet(),
    /** Whether the keyboard is open. */
    val typing: Boolean = false,
    val version: String = "",
    val versionCode: Long = 0,
)

/** A place on the phone that holds files, named the way the system names it. */
class PhoneVolume(val volume: Volume, val label: String, val removable: Boolean)

/** The activity's side of the screens: everything that needs an Activity, a permission or a page of the phone. */
interface Host {
    val state: StateFlow<HostState>
    fun switchPhone(on: Boolean)
    fun askShizuku()

    /** Opens the app of an installed [edition]. */
    fun openShizuku(edition: ShizukuEdition)
    fun openFilesAccess()

    /** Asks Android to leave the app out of battery optimisation. Returns false when this phone has no page for it. */
    fun openBattery(): Boolean

    /** Returns false when this phone lacks [page] or keeps it from other apps. */
    fun openMakerPage(page: MakerPage): Boolean

    /** Android's own page about this app. Returns false when this phone has none. */
    fun openAppDetails(): Boolean

    /** Asks for the camera, or opens its settings page once Android stops asking. */
    fun askCamera()

    /** Asks for the permissions of [records], or opens the settings page for those Android stopped asking for. Returns the records it allows. */
    suspend fun askRecords(records: Set<PhoneRecord>): Set<PhoneRecord>

    /** Gets leave to write messages, from Shizuku or by standing in for the SMS app, and returns whether that worked. */
    suspend fun askForSms(): Boolean

    /** Hands the place of the SMS app back when this app took it. Android ends the process at that moment. */
    suspend fun leaveSms()
    fun setLock(on: Boolean)
    fun useOled(on: Boolean)
    fun useQuiet(on: Boolean)

    /** Switches a kind of notice, and asks Android or opens its page when a notice that is on would still be blocked there. */
    fun useNotice(kind: NoticeKind, on: Boolean)

    /** Looks at a pairing phrase, and says why it is no phrase when it is not. */
    fun lookAt(phrase: String): PhraseError?
    fun adopt()
    fun cancelJoin()
    fun leave()

    /** Takes [server] off the phone, and the whole group with it when it is the last one. */
    fun unpair(server: Server)
    fun paste(): String
    fun copy(text: String)

    /** Asks Android where the bug report goes and writes its ZIP there. */
    fun saveReport()

    /** Writes the settings file to Downloads, locked as [copies] locks its copies or else with [password], open when that is empty. */
    fun exportSettings(password: String)

    /** The automatic copies of the settings file and the password that locks them. */
    val copies: CopiesModel

    /** Lets the person pick the folder the copies go to. */
    fun pickCopyFolder()

    /** Lets the person pick a settings file, which then goes through [importing]. */
    fun pickSettings()
    val importing: ImportModel
    fun volumes(): List<PhoneVolume>

    /** What [packageName] may do of what it asks for, or nothing for an app that is not installed. */
    fun permissions(packageName: String): List<Permission>

    /** The server's own interface, in the remote window. */
    fun openWindow(server: Server)

    /** What runs on [server], asked over the group and at its own address. */
    suspend fun activity(server: Server): Answer

    /** Asks a route of [server] through the group, and says how it answered. */
    suspend fun ask(server: Server, path: String): Answer

    /** Posts [body] to a route of [server] through the group, and says how it answered. */
    suspend fun tell(server: Server, path: String, body: String): Answer

    /** Lets [server] change the schedule and the selection, or ends that. */
    fun letPlan(server: Server, on: Boolean)

    /** Takes the plan to [server] and brings back what was changed there, if it may. */
    suspend fun visitPlan(server: Server)

    fun link(url: String)

    /** Puts the system bars on [color], with icons that read on it. */
    fun paintBars(color: Int)
}
