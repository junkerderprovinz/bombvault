package bombvault.halleluja.design

import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import java.net.URI
import java.net.URISyntaxException

/**
 * The address the full-screen window of [server] opens at for [way]: its own
 * address, or the relay origin of its group member. Null when that way does
 * not lead anywhere.
 */
fun windowStart(server: Server, way: Way): String? = when (way) {
    Way.Direct -> server.url.takeIf { it.isNotEmpty() }?.trimEnd('/')?.plus("/")
    Way.Relay -> server.member?.let { relayOrigin(it) + "/" }
    Way.None -> null
}

/**
 * Whether the window may load [url], which is the case for its own origin
 * only. Everything else, other hosts and other schemes alike, goes to the
 * system.
 */
fun windowStays(url: String, start: String): Boolean {
    val a = origin(url) ?: return false
    return a == origin(start)
}

/** [url] as it may be logged: no login, no query, no fragment. */
fun windowLogged(url: String): String {
    val origin = origin(url) ?: return "(not an address)"
    val path = try {
        URI(url).rawPath.orEmpty()
    } catch (_: URISyntaxException) {
        ""
    }
    return origin.first + "://" + origin.second + (if (origin.third == defaultPort(origin.first)) "" else ":${origin.third}") + path
}

/**
 * The way the window reaches [server], tried as the launcher does it: the own
 * address first, the relay when it stays silent or is known to be away.
 */
suspend fun windowWay(
    server: Server,
    known: Boolean?,
    direct: suspend () -> Boolean,
    relay: suspend () -> Boolean,
    headStart: Long = HEAD_START_MS,
): Way {
    if (server.member == null) return if (server.url.isEmpty()) Way.None else Way.Direct
    return coroutineScope {
        val own = if (server.url.isNotEmpty() && known != false) async { direct() } else null
        val group = async { relay() }
        pickWay(own, group, if (known == true) Long.MAX_VALUE else headStart).also {
            own?.cancel()
            group.cancel()
        }
    }
}

private const val HEAD_START_MS = 1000L

private fun origin(url: String): Triple<String, String, Int>? {
    val u = try {
        URI(url)
    } catch (_: URISyntaxException) {
        return null
    }
    val scheme = u.scheme?.lowercase()
    if (scheme != "http" && scheme != "https") return null
    val host = u.host?.lowercase() ?: return null
    return Triple(scheme, host, if (u.port == -1) defaultPort(scheme) else u.port)
}

private fun defaultPort(scheme: String) = if (scheme == "https") 443 else 80
