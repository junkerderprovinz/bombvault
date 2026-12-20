package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import org.json.JSONObject

/** An engine that answers each route with its [answers] in turn and repeats the last one. */
class FakeEngine(vararg answers: Pair<String, String>) : Transport {
    private val queues = answers.groupBy({ it.first }, { it.second }).mapValues { it.value.toMutableList() }.toMutableMap()
    val sent = mutableListOf<Pair<String, JSONObject>>()

    fun answer(route: String, vararg bodies: String) {
        queues[route] = bodies.toMutableList()
    }

    fun bodies(route: String): List<JSONObject> = sent.filter { it.first == route }.map { it.second }

    override suspend fun send(method: String, path: String, body: String?): Reply {
        val route = "$method ${path.substringBefore('?')}"
        sent += route to JSONObject(body ?: "{}")
        val queue = queues[route] ?: return Reply(200, """{"ok":true}""")
        return Reply(200, if (queue.size > 1) queue.removeAt(0) else queue.first())
    }
}

fun phoneStore() = PhoneStore(MemoryValues()).also {
    it.phoneMode = true
    it.storage = Storage("local", "Card", "r1")
}
