package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import org.json.JSONException
import org.json.JSONObject
import java.io.File
import java.net.URLEncoder

/** A place of the phone that holds files: its own storage, a card or a stick. */
class Volume(val id: String, val dir: File)

/** Why a folder cannot be called that. */
enum class NameFault { Characters, Taken }

/** Walks the folders of a [Volume], one level at a time. */
class FolderPicker(val volume: Volume) {
    var path: List<String> = emptyList()
        private set

    private fun here() = path.fold(volume.dir) { dir, name -> File(dir, name) }

    fun children(): List<String> =
        here().listFiles { f -> f.isDirectory && !f.name.startsWith(".") }?.map { it.name }?.sortedBy { it.lowercase() } ?: emptyList()

    fun enter(name: String) {
        path = path + name
    }

    fun up() {
        path = path.dropLast(1)
    }

    /** Goes back to the folder [depth] levels below the volume's root. */
    fun goTo(depth: Int) {
        path = path.take(depth)
    }

    /** The folders here whose name holds [text]. */
    fun matching(text: String): List<String> = children().filter { it.contains(text.trim(), ignoreCase = true) }

    /** Makes a folder called [name] here and steps into it, or says why that name does not work. */
    fun create(name: String): NameFault? {
        val wanted = name.trim()
        val dir = File(here(), wanted)
        return when {
            wanted.any { it in FORBIDDEN } || wanted.all { it == '.' } -> NameFault.Characters
            children().any { it.equals(wanted, ignoreCase = true) } -> NameFault.Taken
            !dir.mkdirs() -> NameFault.Characters
            else -> null.also { enter(wanted) }
        }
    }

    private companion object {
        const val FORBIDDEN = "\\/:*?\"<>|"
    }
}

/** Chooses where the backups are kept and tells the engine. Without [backsUp] the place is only looked at. */
class StorageModel(private val api: EngineApi, private val store: PhoneStore, private val backsUp: Boolean = true) {
    suspend fun chooseFolder(volume: Volume, path: List<String>, label: String): Storage {
        val dir = path.fold(volume.dir) { d, name -> File(d, name) }
        val repo = api.createRepo(label, dir.path)
        return Storage("local", label, repo.id, dir.path).also { use(it) }
    }

    /**
     * Signs into a share, server or bucket and returns the location restic
     * reaches it at. [fields] are host, port, url, user, share for the
     * share or bucket and dir for the folder a server starts in.
     */
    suspend fun addRemote(kind: String, name: String, fields: Map<String, String>, password: String): String =
        api.connect(kind, settingsOf(kind, fields, password), PLACES.firstNotNullOfOrNull { fields[it] } ?: "", name).location

    /**
     * Signs into a share, server or bucket that is a [place] already. [fields]
     * are those of [addRemote], and one left out stays as it was.
     */
    suspend fun renewRemote(place: Storage, fields: Map<String, String>, password: String) {
        api.connect(place.kind, settingsOf(place.kind, fields, password), renew = place.repo)
    }

    /** Signs a [place] on a server's receiver in again. [location] is what [receiverLocation] made of the server's answer. */
    suspend fun renewReceiver(place: Storage, location: String) = api.renewReceiver(place.repo, location)

    private fun settingsOf(kind: String, fields: Map<String, String>, password: String): Map<String, String> {
        val names = NAMES[kind].orEmpty()
        return (fields.filterKeys { it !in PLACES } + ("pass" to password)).mapKeys { (k, _) -> names[k] ?: k }
    }

    /** Puts a repository in [folder] on the remote at [location] and makes it the place of the backups. */
    suspend fun saveFolder(kind: String, name: String, location: String, folder: String): Storage {
        val at = folder.trim('/')
        val address = if (at.isEmpty()) location else if (location.last() in ":/") location + at else "$location/$at"
        val repo = api.createRepo("$name/$at", address)
        return Storage(kind, "$name/$at".trimEnd('/'), repo.id).also { use(it) }
    }

    private suspend fun use(place: Storage) {
        store.storage = place
        if (!backsUp) return
        ScheduleModel(api, store).save()
        for (set in api.fileSets()) {
            try {
                api.placeFileSet(set.id, place.repo)
            } catch (_: EngineRefused) {
                // A folder with backups stays where they are.
            }
        }
    }

    private companion object {
        val PLACES = listOf("share", "dir")

        /** The fields that rclone knows under another name for one kind of storage. */
        val NAMES = mapOf("s3" to mapOf("url" to "endpoint", "user" to "access_key_id", "pass" to "secret_access_key"))
    }
}

/** The restic address of the user's folder on a server's receiver, from the login the server handed out. */
fun receiverLocation(body: String): String? {
    val o = try {
        JSONObject(body)
    } catch (_: JSONException) {
        return null
    }
    val host = o.optString("host")
    val user = o.optString("user")
    val password = o.optString("password")
    if (!o.optBoolean("ok") || host.isEmpty() || user.isEmpty() || password.isEmpty()) return null
    fun esc(v: String) = URLEncoder.encode(v, "UTF-8").replace("+", "%20")
    return "rest:http://${esc(user)}:${esc(password)}@$host:${o.optInt("port")}/${esc(user)}"
}
