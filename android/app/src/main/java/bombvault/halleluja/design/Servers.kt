package bombvault.halleluja.design

import android.content.Context
import android.net.Uri
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

/**
 * A BombVault the app opens. [pin] is the SHA-256 of the certificate the
 * person trusted, for a server whose certificate Android cannot verify.
 * [member] is its instance id when the server came from the paired group,
 * [seen] the Unix second the group last had it in reach, 0 when unknown, and
 * [behind] says it did not come along when the group moved into a fortress.
 */
data class Server(
    val id: String,
    val name: String,
    val url: String,
    val pin: String?,
    val member: String? = null,
    val seen: Long = 0,
    val behind: Boolean = false,
) {
    val origin: String get() = originOf(url)

    /** Whether the app has a way in: the own address, or the relay for a member of the group. */
    val opens: Boolean get() = url.isNotEmpty() || member != null

    /** The fields the launcher sees; the pin stays in the app. */
    fun toJson(): JSONObject =
        JSONObject().put("id", id).put("name", name).put("url", url).put("member", member != null).put("seen", seen)
            .put("behind", behind)
}

/** The scheme, host and port of [url], the way the WebView reports an origin. */
fun originOf(url: String): String {
    val u = Uri.parse(url)
    val port = if (u.port == -1) "" else ":${u.port}"
    return "${u.scheme}://${u.host}$port"
}

/**
 * Splits [list] into the servers the app keeps and the names of those saved
 * by address alone, which only a pairing brings back.
 */
fun withoutAddressOnly(list: List<Server>): Pair<List<Server>, List<String>> {
    val (kept, gone) = list.partition { it.member != null }
    return kept to gone.map { it.name }
}

/**
 * Adds the servers of [file] to [here]. One that is there already, by id, by
 * group member or by address, stays as it is and only takes over a pin it
 * lacks, so a restore never replaces a certificate the person trusted.
 */
fun mergeServers(here: List<Server>, file: List<Server>): List<Server> {
    val out = here.toMutableList()
    for (s in file) {
        val i = out.indexOfFirst {
            it.id == s.id || (s.member != null && it.member == s.member) || (s.url.isNotEmpty() && it.url == s.url)
        }
        when {
            i < 0 -> out += if (out.any { it.id == s.id }) s.copy(id = UUID.randomUUID().toString()) else s
            out[i].pin == null && s.pin != null && out[i].url == s.url -> out[i] = out[i].copy(pin = s.pin)
        }
    }
    return out
}

/** The server list, kept in the app's own preferences. */
class Servers(context: Context) {
    private val prefs = context.getSharedPreferences("servers", Context.MODE_PRIVATE)

    @Synchronized
    fun all(): List<Server> {
        val list = JSONArray(prefs.getString(KEY, "[]"))
        return (0 until list.length()).map {
            val o = list.getJSONObject(it)
            Server(
                o.getString("id"),
                o.getString("name"),
                o.getString("url"),
                o.optString("pin").ifEmpty { null },
                o.optString("member").ifEmpty { null },
                o.optLong("seen"),
                o.optBoolean("behind"),
            )
        }
    }

    fun get(id: String): Server? = if (id == PHONE) phone() else all().firstOrNull { it.id == id }

    /** The engine running on this phone, while it answers. It is no entry of the list. */
    fun phone(): Server? = Engine.port.takeIf { it > 0 && Engine.state == EngineState.Running }
        ?.let { Server(PHONE, "BombVault", "http://127.0.0.1:$it", null) }

    /** The server a page at [origin] belongs to, at its own address or over the relay. */
    fun forOrigin(origin: String): Server? = all().firstOrNull {
        (it.url.isNotEmpty() && it.origin == origin) || (it.member != null && relayOrigin(it.member) == origin)
    } ?: phone()?.takeIf { it.origin == origin }

    fun forMember(member: String): Server? = all().firstOrNull { it.member == member }

    /**
     * Puts group member [member] in the list, last in reach at [seen], under
     * the name and address the group knows it by, and as left behind by the
     * move into a fortress where [behind] says so. An empty [url] keeps the
     * address already there.
     */
    @Synchronized
    fun adopt(member: String, name: String, url: String, seen: Long, behind: Boolean = false) {
        if (member in ignored()) return
        val list = all()
        val known = list.firstOrNull { it.member == member }
        if (known == null) {
            write(list + Server(UUID.randomUUID().toString(), name, url, null, member, seen, behind))
            return
        }
        val next = url.ifEmpty { known.url }
        // Another address is another certificate, so the trust does not move with it.
        val pin = known.pin?.takeIf { known.origin == originOf(next) }
        val updated = known.copy(name = name.ifEmpty { known.name }, url = next, pin = pin, seen = maxOf(known.seen, seen), behind = behind)
        write(list.map { if (it.id == known.id) updated else it })
    }

    /** Drops the servers saved by address alone and keeps their names for [addressGone]. */
    @Synchronized
    fun letGoOfAddresses() {
        val (kept, gone) = withoutAddressOnly(all())
        if (gone.isEmpty()) return
        write(kept)
        prefs.edit().putString(GONE, JSONArray(addressGone() + gone).toString()).apply()
    }

    /** The names of the servers [letGoOfAddresses] dropped, until [dismissAddressGone]. */
    fun addressGone(): List<String> {
        val names = JSONArray(prefs.getString(GONE, "[]"))
        return (0 until names.length()).map { names.getString(it) }
    }

    fun dismissAddressGone() = prefs.edit().remove(GONE).apply()

    @Synchronized
    fun removeAll() {
        write(emptyList())
        prefs.edit().remove(IGNORED).apply()
    }

    /** Takes one member off the list and keeps the group from putting it back. */
    @Synchronized
    fun forget(id: String) {
        val gone = all().firstOrNull { it.id == id } ?: return
        write(all().filterNot { it.id == id })
        gone.member?.let { prefs.edit().putStringSet(IGNORED, ignored() + it).apply() }
    }

    /** Lets every member back in, as a fresh pairing does. */
    @Synchronized
    fun clearIgnored() = prefs.edit().remove(IGNORED).apply()

    private fun ignored(): Set<String> = prefs.getStringSet(IGNORED, emptySet()) ?: emptySet()

    /** The key group member [member] signs with, as the phone pinned it. */
    fun memberKey(member: String): ByteArray? =
        JSONObject(prefs.getString(KEYS, "{}")!!).optString(member).takeIf { it.isNotEmpty() }?.let { PageWire.unb64(it) }

    /** Pins [key] for [member], unless one is pinned already and [replace] is not set. */
    @Synchronized
    fun pinMemberKey(member: String, key: ByteArray, replace: Boolean = false) {
        val keys = JSONObject(prefs.getString(KEYS, "{}")!!)
        if (keys.has(member) && !replace) return
        prefs.edit().putString(KEYS, keys.put(member, PageWire.b64(key)).toString()).apply()
    }

    /** The keys pinned for the group's members, as base64 by member. */
    fun memberKeys(): Map<String, String> = JSONObject(prefs.getString(KEYS, "{}")!!).let { o -> o.keys().asSequence().associateWith { o.getString(it) } }

    @Synchronized
    fun merge(file: List<Server>, keys: Map<String, String>) {
        write(mergeServers(all(), file))
        for ((member, key) in keys) pinMemberKey(member, PageWire.unb64(key))
    }

    @Synchronized
    fun forgetMemberKeys() = prefs.edit().remove(KEYS).apply()

    @Synchronized
    fun trust(id: String, pin: String) = write(all().map { if (it.id == id) it.copy(pin = pin) else it })

    private fun write(list: List<Server>) {
        val out = JSONArray()
        for (s in list) out.put(s.toJson().put("pin", s.pin ?: "").put("member", s.member ?: ""))
        prefs.edit().putString(KEY, out.toString()).apply()
    }

    companion object {
        private const val KEY = "list"
        private const val KEYS = "memberKeys"
        private const val GONE = "addressGone"
        private const val IGNORED = "ignored"

        /** The id of the entry for the engine on this phone. */
        const val PHONE = "phone"
    }
}
