package bombvault.halleluja.design.model

import org.json.JSONException
import org.json.JSONObject

class ServerRun(val name: String, val at: Long, val seconds: Long, val ok: Boolean)

class ServerJob(val name: String, val at: Long, val ok: Boolean, val running: Boolean)

/** What a paired server reports about its backups. */
class ServerView(val jobs: List<ServerJob>, val runs: List<ServerRun>) {
    /** The job whose newest run failed most recently. */
    val warning: ServerJob? get() = jobs.filter { !it.ok && !it.running }.maxByOrNull { it.at }
}

/** Reads the answer of /api/group/peer/activity, or null for anything that is not one. */
fun readActivity(body: String): ServerView? {
    val root = try {
        JSONObject(body)
    } catch (_: JSONException) {
        return null
    }
    if (!root.optBoolean("ok")) return null
    val list = root.optJSONArray("runs") ?: return ServerView(emptyList(), emptyList())
    val runs = (0 until list.length()).map { list.getJSONObject(it) }.map { o ->
        val at = o.optLong("startedAt")
        val end = if (o.isNull("finishedAt")) at else o.optLong("finishedAt")
        Triple(o.optString("target").ifEmpty { o.optString("kind") }, o.optString("status"), at to end)
    }.sortedByDescending { it.third.first }
    val jobs = runs.distinctBy { it.first }.map { (name, status, span) -> ServerJob(name, span.first, status == "success", status == "running") }
    return ServerView(jobs, runs.filter { it.second != "running" }.map { (name, status, span) -> ServerRun(name, span.first, span.second - span.first, status == "success") })
}
