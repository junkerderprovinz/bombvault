package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.text.Normalizer

/** A folder in the backup: the engine's file set, its path below shared storage and what it holds, or null until that is counted. */
data class Folder(val id: String, val set: String, val path: String, val bytes: Long? = null, val lastBackup: Long = 0) {
    val name: String get() = path.substringAfterLast('/')
}

/** The folders of shared storage that go into the backup, each a file set of the engine. */
class FilesModel(private val api: EngineApi, private val root: File) {
    suspend fun folders(): List<Folder> = api.fileSets().map { Folder(it.id, it.name, it.path.trim('/'), lastBackup = it.lastBackup) }

    /** Walks [folder] for its size, which takes a while with many photos in it. */
    suspend fun size(folder: Folder): Long = withContext(Dispatchers.IO) { File(root, folder.path).walkTopDown().filter(File::isFile).sumOf(File::length) }

    /** Takes the folder at [path] into the backup, or returns false when it is in there. */
    suspend fun add(path: List<String>, repo: String): Boolean {
        val at = path.joinToString("/")
        val have = api.fileSets()
        if (have.any { it.path.trim('/') == at }) return false
        api.createFileSet(setName(path, have.map { it.name }.toSet()), at, emptyList(), repo)
        return true
    }

    suspend fun remove(folder: Folder) = api.deleteFileSet(folder.id)
}

/** A name the engine accepts for the file set of the folder at [path], which allows neither spaces nor umlauts. */
fun setName(path: List<String>, taken: Set<String>): String {
    val plain = Normalizer.normalize(path.joinToString("-"), Normalizer.Form.NFD).replace(Regex("\\p{M}"), "")
    val base = plain.replace(Regex("[^A-Za-z0-9_-]+"), "-").trim('-', '_').take(NAME_MAX).ifEmpty { "folder" }
    return generateSequence(2) { it + 1 }.map { "$base-$it" }.let { sequenceOf(base) + it }.first { it !in taken }
}

private const val NAME_MAX = 100
