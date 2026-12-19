package bombvault.halleluja.design.model

import org.json.JSONException
import org.json.JSONObject

class ServerRun(val name: String, val at: Long, val seconds: Long, val ok: Boolean)

/** [domain] and [target] say what the job backs up, which decides whether and how it can be started from the phone. */
class ServerJob(val name: String, val at: Long, val ok: Boolean, val running: Boolean, val domain: String = "", val target: String = "") {
    /** The route and body that start this job, or null for a kind the phone cannot start. */
    val start: Pair<String, String>? get() = when (domain) {
        "everything", "flash", "config" -> domain to ""
        "container", "vm", "files" -> domain to target
        else -> null
    }

    /** The key the server knows a running backup of this job by. */
    val key: String? get() = when (domain) {
        "flash", "config" -> domain
        "container", "vm", "files" -> "$domain:$target"
        else -> null
    }
}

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
        Run(o.optString("target").ifEmpty { o.optString("kind") }, o.optString("status"), at to end, o.optString("domain"), o.optString("target"))
    }.sortedByDescending { it.span.first }
    val jobs = runs.distinctBy { it.name }.map { ServerJob(it.name, it.span.first, it.status == "success", it.status == "running", it.domain, it.target) }
    return ServerView(jobs, runs.filter { it.status != "running" }.map { ServerRun(it.name, it.span.first, it.span.second - it.span.first, it.status == "success") })
}

private class Run(val name: String, val status: String, val span: Pair<Long, Long>, val domain: String, val target: String)
