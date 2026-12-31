package bombvault.halleluja.design

import android.content.Context
import android.os.Environment
import android.os.PowerManager
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PlanServers
import bombvault.halleluja.design.model.PlanVisits
import bombvault.halleluja.design.model.PrefsValues
import bombvault.halleluja.design.model.RemotePlan
import bombvault.halleluja.design.model.Took
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

/** Takes this phone's plan to the servers that may change it, over the group's relay. */
class PlanKeeper(private val context: Context, private val servers: Servers) {
    private val store = PhoneStore(PrefsValues(context.getSharedPreferences("phone", Context.MODE_PRIVATE)))
    private val plan = RemotePlan(EngineApi(LoopbackTransport()), store, phoneName(context), Environment.getExternalStorageDirectory(), PhoneAccess::allFiles)

    /** Which servers the person agreed to. */
    val agreed = PlanServers(PrefsValues(context.getSharedPreferences("planServers", Context.MODE_PRIVATE)), servers::memberKey)

    private fun concerns(server: Server) = server.member?.let { agreed.mayChange(it) || agreed.owesWord(it) } == true

    /** Whether there are backups to speak of. A run that is under way keeps the plan it started with. */
    private fun ready() = Engine.state == EngineState.Running && !Engine.busy() && store.phoneMode && store.storage != null

    /** Visits [server] over [pairing] if the person agreed to it, or owes it the word that this is over. */
    suspend fun visit(server: Server, pairing: Pairing) {
        val member = server.member ?: return
        if (!concerns(server) || agreed.mayChange(member) && !ready()) return
        turn.withLock {
            PlanVisits(plan, agreed, tell = { _, body -> pairing.post(server, PATH, body) }, onTaken = { _, took -> taken(server, took) }).visit(member)
        }
        visited.update { it + 1 }
    }

    /** Visits every server that may change the plan, with a connection of its own while no page of the app has one. */
    suspend fun visitAll() {
        val due = servers.all().filter(::concerns)
        if (due.isEmpty()) return
        val awake = context.getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "bombvault:plan")
        awake.acquire(VISIT_MAX_MS)
        val open = AppParts.pairing?.takeIf { it.connected }
        val pairing = open ?: Pairing(context, servers) {}.also { it.start() }
        try {
            withTimeoutOrNull(VISIT_MAX_MS) {
                for (server in due) {
                    withTimeoutOrNull(REACH_MS) { while (!pairing.reaches(server.member!!)) delay(300) } ?: continue
                    visit(server, pairing)
                }
            }
        } finally {
            if (open == null) pairing.stop()
            if (awake.isHeld) awake.release()
        }
    }

    private fun taken(server: Server, took: Took) {
        val what = when {
            took.schedule && took.selection -> R.string.notice_plan_both
            took.schedule -> R.string.notice_plan_when
            else -> R.string.notice_plan_what
        }
        val waits = store.askedRecords.isNotEmpty() || store.askedFolders.isNotEmpty()
        val text = listOfNotNull(what, R.string.notice_plan_needs.takeIf { waits }).joinToString(" ") { context.getString(it) }
        Notices(context).show(NoticeKind.Changed, NOTIFICATION, context.getString(R.string.notice_plan, server.name), text)
    }

    companion object {
        private const val PATH = "/api/group/peer/phone-plan"
        private const val NOTIFICATION = 11
        private const val REACH_MS = 15_000L
        private const val VISIT_MAX_MS = 60_000L

        /** One visit at a time, since the service and the open app both make them. */
        private val turn = Mutex()

        private val visited = MutableStateFlow(0)

        /** Counts the visits, after which the screens read the choices again. */
        val visits = visited.asStateFlow()
    }
}
