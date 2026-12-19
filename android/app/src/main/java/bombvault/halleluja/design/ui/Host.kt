package bombvault.halleluja.design.ui

import bombvault.halleluja.design.Answer
import bombvault.halleluja.design.EngineState
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.model.Volume
import kotlinx.coroutines.flow.StateFlow

enum class ShizukuLevel { None, Off, On }

data class Access(
    val supported: Boolean = true,
    val engine: EngineState = EngineState.Off,
    val files: Boolean = false,
    val battery: Boolean = false,
    val rootOn: Boolean = false,
    val rootDenied: Boolean = false,
    val shizuku: ShizukuLevel = ShizukuLevel.None,
    val detail: String = "",
) {
    val anyAccess: Boolean get() = files || rootOn || shizuku == ShizukuLevel.On
}

data class Joining(val names: List<String>, val connected: Boolean)

data class Group(val paired: Boolean = false, val connected: Boolean = false, val joining: Joining? = null)

/** What the activity knows and the screens show: the phone's access, the paired servers and the lock. */
data class HostState(
    val access: Access = Access(),
    val servers: List<Server> = emptyList(),
    val group: Group = Group(),
    val lockOn: Boolean = false,
    val lockAvailable: Boolean = false,
    val oled: Boolean = false,
    val version: String = "",
    val deviceName: String = "",
)

/** A place on the phone that holds files, named the way the system names it. */
class PhoneVolume(val volume: Volume, val label: String, val removable: Boolean)

/** The activity's side of the screens: everything that needs an Activity, a permission or the WebView. */
interface Host {
    val state: StateFlow<HostState>
    fun switchPhone(on: Boolean)
    fun switchRoot(on: Boolean)
    fun askShizuku()
    fun openFilesAccess()
    fun openBattery()
    fun setLock(on: Boolean)
    fun useOled(on: Boolean)

    /** Looks at a pairing phrase, and says why it is no phrase when it is not. */
    fun lookAt(phrase: String): PhraseError?
    fun adopt()
    fun cancelJoin()
    fun leave()
    fun paste(): String
    fun volumes(): List<PhoneVolume>

    /** The server's own interface, in the remote window. */
    fun openWindow(server: Server)

    /** What runs on [server], asked over the group and at its own address. */
    suspend fun activity(server: Server): Answer
    fun link(url: String)
}
