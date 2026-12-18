package bombvault.halleluja.design

import kage.Age
import kage.crypto.scrypt.ScryptIdentity
import kage.crypto.scrypt.ScryptRecipient
import kage.errors.IncorrectIdentityException
import kage.errors.ScryptIdentityException
import org.json.JSONArray
import org.json.JSONException
import org.json.JSONObject
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.nio.CharBuffer
import java.util.Base64

/** The group a phone belongs to, without anything that opens it. */
data class GroupInfo(val id: String, val name: String, val relay: String)

/** Everything a settings file carries in the clear. */
data class SettingsBackup(
    val servers: List<Server>,
    val memberKeys: Map<String, String>,
    val phone: Map<String, Boolean>,
    val group: GroupInfo?,
    val launcher: Map<String, String>,
)

/**
 * The settings file. What opens the pairing goes in as an age file locked with
 * a password, base64 under "age", as ArrowLoop writes its own.
 */
object SettingsFile {
    const val KIND = "bombvault-settings"
    const val VERSION = 1

    enum class Why { Kind, Version, Broken }

    class Refused(val why: Why) : Exception(why.name)

    class WrongPassword(cause: Throwable? = null) : Exception("wrong password", cause)

    /** A file read in: the clear part, and the age file of the secrets when there is one. */
    class Parsed(val backup: SettingsBackup, val lockedPart: ByteArray?) {
        val locked: Boolean get() = lockedPart != null

        /** Whether the group's secret has to come from the twelve words, because the file holds none. */
        val needsWords: Boolean get() = backup.group != null && lockedPart == null

        fun unlock(password: CharArray): Map<String, String> = open(lockedPart ?: throw Refused(Why.Broken), password)
    }

    private const val WORK_EXPORT = 16
    private const val WORK_MAX = 18
    private const val SALT_LEN = 16
    private const val AGE_VERSION_LINE = "age-encryption.org/v1"
    private const val HEADER_MAX = 4096

    /**
     * Writes the file. [secrets] go in only under [password], which is
     * cleared once it has been used.
     */
    fun build(backup: SettingsBackup, secrets: Map<String, String>, password: CharArray?): String {
        val json = JSONObject()
            .put("kind", KIND)
            .put("version", VERSION)
            .put("servers", JSONArray(backup.servers.map(::serverJson)))
            .put("memberKeys", JSONObject(backup.memberKeys))
            .put("phone", JSONObject(backup.phone))
            .put("launcher", JSONObject(backup.launcher))
        backup.group?.let { json.put("group", JSONObject().put("id", it.id).put("name", it.name).put("relay", it.relay)) }
        if (password != null && secrets.isNotEmpty()) {
            json.put("secrets", JSONObject().put("age", seal(JSONObject(secrets).toString().toByteArray(), password)))
        } else {
            password?.fill('\u0000')
        }
        return json.toString(2)
    }

    /** Reads [text], or throws [Refused] for a file that is not a settings file of this version. */
    fun parse(text: String): Parsed {
        val json = try {
            JSONObject(text)
        } catch (_: JSONException) {
            throw Refused(Why.Kind)
        }
        if (json.optString("kind") != KIND) throw Refused(Why.Kind)
        if (json.optInt("version") != VERSION) throw Refused(Why.Version)
        try {
            val servers = json.getJSONArray("servers").let { list -> (0 until list.length()).map { serverOf(list.getJSONObject(it)) } }
            val phone = json.getJSONObject("phone").let { o -> o.keys().asSequence().associateWith { o.getBoolean(it) } }
            val group = json.optJSONObject("group")?.let { GroupInfo(it.getString("id"), it.getString("name"), it.getString("relay")) }
            val locked = json.optJSONObject("secrets")?.let { ageOf(it.getString("age")) }
            return Parsed(SettingsBackup(servers, strings(json.getJSONObject("memberKeys")), phone, group, strings(json.getJSONObject("launcher"))), locked)
        } catch (_: JSONException) {
            throw Refused(Why.Broken)
        }
    }

    /** Opens an age file locked with a password, clearing [password] on the way out. */
    fun open(age: ByteArray, password: CharArray): Map<String, String> {
        val bytes = utf8(password)
        try {
            checkHeader(age)
            val out = ByteArrayOutputStream()
            Age.decryptStream(listOf(ScryptIdentity(bytes, WORK_MAX)), ByteArrayInputStream(age), out)
            return strings(JSONObject(String(out.toByteArray())))
        // The header was checked above, so what the scrypt identity can still refuse is the password.
        } catch (e: ScryptIdentityException) {
            throw WrongPassword(e)
        } catch (e: IncorrectIdentityException) {
            throw WrongPassword(e)
        } catch (_: Exception) {
            throw Refused(Why.Broken)
        } finally {
            bytes.fill(0)
            password.fill('\u0000')
        }
    }

    private fun seal(plain: ByteArray, password: CharArray): String {
        val bytes = utf8(password)
        try {
            val out = ByteArrayOutputStream()
            Age.encryptStream(listOf(ScryptRecipient(bytes, WORK_EXPORT)), ByteArrayInputStream(plain), out, false)
            return Base64.getEncoder().encodeToString(out.toByteArray())
        } finally {
            bytes.fill(0)
            password.fill('\u0000')
        }
    }

    private fun ageOf(encoded: String): ByteArray {
        val age = try {
            Base64.getDecoder().decode(encoded)
        } catch (_: IllegalArgumentException) {
            throw Refused(Why.Broken)
        }
        checkHeader(age)
        return age
    }

    // The header names its own cost, and a crafted file could ask for
    // gigabytes, so it is read before any key is derived.
    private fun checkHeader(age: ByteArray) {
        val end = String(age, 0, minOf(age.size, HEADER_MAX), Charsets.ISO_8859_1).indexOf("\n---")
        if (end < 0) throw Refused(Why.Broken)
        val lines = String(age, 0, end, Charsets.ISO_8859_1).split('\n')
        val stanza = lines.getOrNull(1)?.split(' ')
        val sane = lines.firstOrNull() == AGE_VERSION_LINE && stanza != null && stanza.size == 4 &&
            stanza[0] == "->" && stanza[1] == "scrypt" && lines.count { it.startsWith("-> ") } == 1
        if (!sane) throw Refused(Why.Broken)
        val salt = try {
            Base64.getDecoder().decode(stanza!![2])
        } catch (_: IllegalArgumentException) {
            throw Refused(Why.Broken)
        }
        val work = stanza[3].toIntOrNull()
        if (salt.size != SALT_LEN || work == null || work !in 1..WORK_MAX) throw Refused(Why.Broken)
    }

    private fun utf8(password: CharArray): ByteArray {
        val encoded = Charsets.UTF_8.encode(CharBuffer.wrap(password))
        val bytes = ByteArray(encoded.remaining()).also { encoded.get(it) }
        encoded.array().fill(0)
        return bytes
    }

    private fun serverJson(s: Server) = JSONObject()
        .put("id", s.id).put("name", s.name).put("url", s.url).put("pin", s.pin ?: "")
        .put("member", s.member ?: "").put("seen", s.seen).put("behind", s.behind)

    private fun serverOf(o: JSONObject) = Server(
        o.getString("id"),
        o.getString("name"),
        o.getString("url"),
        o.optString("pin").ifEmpty { null },
        o.optString("member").ifEmpty { null },
        o.optLong("seen"),
        o.optBoolean("behind"),
    )

    private fun strings(o: JSONObject): Map<String, String> = o.keys().asSequence().associateWith { o.getString(it) }
}
