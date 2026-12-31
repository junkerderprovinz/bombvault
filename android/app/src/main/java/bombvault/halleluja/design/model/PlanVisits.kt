package bombvault.halleluja.design.model

import bombvault.halleluja.design.Answer
import bombvault.halleluja.design.engine.EngineRefused
import org.json.JSONException
import org.json.JSONObject
import java.util.Base64

/** How the change [id] of a server went [at] a second, why it was [refused], and whether the server was [told]. */
data class PlanNote(val id: String, val refused: Refusal?, val at: Long, val told: Boolean = false) {
    internal fun toJson() = JSONObject().put("id", id).put("refused", refused?.code ?: "").put("at", at).put("told", told)

    internal companion object {
        fun of(o: JSONObject) = PlanNote(o.getString("id"), Refusal.entries.firstOrNull { it.code == o.getString("refused") }, o.getLong("at"), o.getBoolean("told"))
    }
}

/**
 * The servers that may change this phone's schedule and selection. The person
 * agrees to the server that holds the key [keyOf] names at that moment, so one
 * with another key has to be agreed to anew.
 */
class PlanServers(private val v: Values, private val keyOf: (member: String) -> ByteArray?) {
    private fun entry(member: String) = JSONObject(v.text(member, "{}"))

    private fun change(member: String, edit: JSONObject.() -> Unit) = synchronized(LOCK) { v.put(member, entry(member).apply(edit).toString()) }

    private fun keyNow(member: String): String? = keyOf(member)?.let { Base64.getEncoder().encodeToString(it) }

    fun mayChange(member: String): Boolean = keyNow(member)?.let { it == entry(member).optString(KEY) } == true

    fun agree(member: String) {
        val key = keyNow(member) ?: return
        change(member) {
            put(KEY, key)
            remove(OWES)
        }
    }

    /** Ends the consent. The server still has to hear it, which [owesWord] keeps in mind. */
    fun withdraw(member: String) = change(member) {
        if (has(KEY)) put(OWES, true)
        remove(KEY)
        remove(NOTE)
    }

    fun owesWord(member: String): Boolean = entry(member).optBoolean(OWES)

    fun wordGiven(member: String) = change(member) { remove(OWES) }

    fun forgetAll() = v.all().keys.forEach { v.put(it, "{}") }

    fun note(member: String): PlanNote? = entry(member).optJSONObject(NOTE)?.let(PlanNote::of)

    fun note(member: String, note: PlanNote) = change(member) { if (has(KEY)) put(NOTE, note.toJson()) }

    private companion object {
        val LOCK = Any()
        const val KEY = "key"
        const val OWES = "owes"
        const val NOTE = "note"
    }
}

/** Shows a server what this phone backs up and takes in what was changed there, if the person agreed to that. */
class PlanVisits(
    private val plan: RemotePlan,
    private val servers: PlanServers,
    private val tell: suspend (member: String, body: String) -> Answer?,
    private val onTaken: (member: String, Took) -> Unit,
    private val clock: () -> Long = { System.currentTimeMillis() / 1000 },
) {
    suspend fun visit(member: String) {
        if (!servers.mayChange(member)) {
            if (servers.owesWord(member) && tell(member, """{"allowed":false}""")?.status == 200) servers.wordGiven(member)
            return
        }
        try {
            val wanted = report(member) ?: return
            val took = plan.take(wanted) { servers.mayChange(member) } ?: return
            servers.note(member, PlanNote(wanted.getString("id"), took.refused, clock()))
            if (took.schedule || took.selection) onTaken(member, took)
            report(member)
        } catch (_: EngineRefused) {
            // The next visit asks the engine again.
        } catch (_: JSONException) {
            // An answer that does not read brings no change.
        }
    }

    /** Says what the phone backs up and what became of the last change, and returns the one that waits. */
    private suspend fun report(member: String): JSONObject? {
        val note = servers.note(member)?.takeIf { !it.told }
        val body = plan.report().put("allowed", true)
        if (note != null) {
            val outcome = JSONObject().put("id", note.id).put("result", if (note.refused == null) "taken" else "refused")
            body.put("outcome", if (note.refused == null) outcome else outcome.put("reason", note.refused.code))
        }
        val answer = tell(member, body.toString())?.takeIf { it.status == 200 } ?: return null
        if (note != null) servers.note(member, note.copy(told = true))
        return JSONObject(answer.body).optJSONObject("wanted")
    }
}

/** When a phone nobody looks at visits its servers: once a run is over, and every hour while it charges on Wi-Fi. */
class VisitTimes {
    private var ran = false
    private var last: Long? = null

    fun due(busy: Boolean, plugged: Boolean, at: Long): Boolean {
        if (busy) {
            ran = true
            return false
        }
        val due = ran || plugged && last.let { it == null || at - it >= EVERY_MS }
        if (due) {
            ran = false
            last = at
        }
        return due
    }

    private companion object {
        const val EVERY_MS = 60 * 60 * 1000L
    }
}
