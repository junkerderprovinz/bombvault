package bombvault.halleluja.design.model

import bombvault.halleluja.design.Answer
import bombvault.halleluja.design.Server
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext

sealed interface ServerUi {
    data object Asking : ServerUi

    /** [last] is what the server said before it went away, or null when it never answered. */
    data class Unreachable(val last: ServerReport?) : ServerUi
    data class Ready(val report: ServerReport) : ServerUi
}

/** What [ServerUi] holds of the server itself, whether that is fresh or from before it went away. */
val ServerUi.report: ServerReport?
    get() = when (this) {
        is ServerUi.Ready -> report
        is ServerUi.Unreachable -> last
        ServerUi.Asking -> null
    }

/** Asks the paired servers what they do and what they are. */
class ServerModel(
    private val activity: suspend (Server) -> Answer,
    private val ask: suspend (Server, String) -> Answer,
    private val reports: ServerReports,
    private val clock: () -> Long = { System.currentTimeMillis() / 1000 },
) {
    suspend fun look(server: Server): ServerUi {
        val before = withContext(Dispatchers.IO) { reports.read(server.id) }
        val answer = activity(server)
        if (answer.status != 200 || readActivity(answer.body) == null) {
            if (before != null && before.since > 0) keep(server, before.away())
            return ServerUi.Unreachable(before)
        }
        val (about, status) = coroutineScope {
            val about = async { bodyOf(server, "/api/group/peer/about") }
            val status = async { bodyOf(server, "/api/group/peer/status") }
            about.await() to status.await()
        }
        val report = ServerReport(before?.since?.takeIf { it > 0 } ?: clock(), answer.body, about, status)
        keep(server, report)
        return ServerUi.Ready(report)
    }

    fun forget(server: Server) = reports.forget(server.id)

    private suspend fun bodyOf(server: Server, path: String) = ask(server, path).let { if (it.status == 200) it.body else "" }

    private suspend fun keep(server: Server, report: ServerReport) = withContext(Dispatchers.IO) { reports.write(server.id, report) }
}
