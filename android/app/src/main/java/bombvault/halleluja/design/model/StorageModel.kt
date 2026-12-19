package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import org.json.JSONException
import org.json.JSONObject
import java.io.File
import java.net.URLEncoder

/** A place of the phone that holds files: its own storage, a card or a stick. */
class Volume(val id: String, val dir: File, val freeBytes: Long)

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

    fun createFolder(name: String): Boolean = File(here(), name.trim()).let { it.isDirectory || it.mkdirs() }
}

/** Chooses where the backups are kept and tells the engine. */
class StorageModel(private val api: EngineApi, private val store: PhoneStore) {
    suspend fun chooseFolder(volume: Volume, path: List<String>, label: String): Storage {
        val dir = path.fold(volume.dir) { d, name -> File(d, name) }
        val repo = api.createRepo(label, dir.path)
        return Storage("local", label, repo.id).also { store.storage = it }
    }

    /** Stores a share, server or bucket the engine reaches through rclone and returns the location restic reaches it at. */
    suspend fun addRemote(kind: String, name: String, fields: Map<String, String>, password: String): String =
        api.addRemote(name, kind, fields, password)

    /** Puts a repository in [folder] on the remote at [location] and makes it the place of the backups. */
    suspend fun saveFolder(kind: String, name: String, location: String, folder: String): Storage {
        val at = folder.trim('/')
        val address = if (at.isEmpty()) location else if (location.endsWith(":")) location + at else "$location/$at"
        val repo = api.createRepo("$name/$at", address)
        return Storage(kind, "$name/$at".trimEnd('/'), repo.id).also { store.storage = it }
    }

    suspend fun connect(kind: String, name: String, fields: Map<String, String>, password: String, folder: String): Storage =
        saveFolder(kind, name, addRemote(kind, name, fields, password), folder)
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
