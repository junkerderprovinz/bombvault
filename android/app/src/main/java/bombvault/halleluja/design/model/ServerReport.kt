package bombvault.halleluja.design.model

import org.json.JSONException
import org.json.JSONObject
import java.io.File
import java.io.IOException

enum class InstanceKind { Container, Server, Desktop }

/** How many of the areas an instance backs up are protected. */
data class Shielded(val count: Int, val of: Int)

/**
 * The answers of a paired server and [since] when it has answered without a miss, 0 once it is away. [about] and
 * [status] are empty for a server that does not know these routes.
 */
class ServerReport(val since: Long, private val activity: String, private val about: String = "", private val status: String = "") {
    val view: ServerView = readActivity(activity) ?: ServerView(emptyList(), emptyList())
    val kind: InstanceKind?
    val system: String
    val version: String
    val shielded: Shielded?

    /** Whether the server can hold a change of a phone's schedule and selection. */
    val changesPhones: Boolean

    init {
        val self = answerOf(about)
        val health = answerOf(status)
        kind = InstanceKind.entries.firstOrNull { it.name.equals(self?.optString("kind"), ignoreCase = true) }
        system = self?.optString("system").orEmpty()
        version = (self ?: health)?.optString("version").orEmpty()
        val can = health?.optJSONArray("capabilities")
        changesPhones = (0 until (can?.length() ?: 0)).any { can!!.optString(it) == PHONE_PLAN }
        val list = health?.optJSONArray("domains")
        val lights = (0 until (list?.length() ?: 0)).map { list!!.getJSONObject(it) }.filter { it.optBoolean("enabled") }.map { it.optString("protection") }.filter { it.isNotEmpty() }
        shielded = if (lights.isEmpty()) null else Shielded(lights.count { it == "green" }, lights.size)
    }

    /** The same report of a server that does not answer any more. */
    fun away() = ServerReport(0, activity, about, status)

    fun toJson(): String = JSONObject().put("since", since).put("activity", activity).put("about", about).put("status", status).toString()

    companion object {
        private const val PHONE_PLAN = "phone-plan"

        /** Reads what [toJson] wrote, or null when it is damaged. */
        fun of(json: String): ServerReport? = try {
            JSONObject(json).run { ServerReport(getLong("since"), getString("activity"), optString("about"), optString("status")) }
        } catch (_: JSONException) {
            null
        }

        private fun answerOf(body: String): JSONObject? = try {
            JSONObject(body).takeIf { it.optBoolean("ok") }
        } catch (_: JSONException) {
            null
        }
    }
}

/** Keeps the last report of each paired server in [dir], which its page shows while the server is away. */
class ServerReports(private val dir: File) {
    private fun file(id: String) = File(dir, "$id.json")

    fun read(id: String): ServerReport? = try {
        ServerReport.of(file(id).readText())
    } catch (_: IOException) {
        null
    }

    fun write(id: String, report: ServerReport) {
        try {
            dir.mkdirs()
            file(id).writeText(report.toJson())
        } catch (_: IOException) {
            // Without room for it the page of a server that is away stays bare.
        }
    }

    fun forget(id: String) {
        file(id).delete()
    }
}
