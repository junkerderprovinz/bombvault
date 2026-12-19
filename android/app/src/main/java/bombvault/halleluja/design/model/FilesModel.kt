package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.FileSet
import java.io.File

private val PHOTO = setOf("jpg", "jpeg", "png", "heic", "heif", "webp", "gif", "dng", "bmp")
private val VIDEO = setOf("mp4", "mkv", "mov", "3gp", "webm", "avi", "m4v")

/** How many photos and videos a folder holds and how much room they take. */
data class MediaStats(val photos: Int = 0, val photoBytes: Long = 0, val videos: Int = 0, val videoBytes: Long = 0) {
    val bytes: Long get() = photoBytes + videoBytes
}

/** What a folder of the phone holds, shown in the backup before anything ran. */
data class FolderStats(val name: String, val dir: File, val bytes: Long = 0)

/** The folders of shared storage the Dateien group offers, with the engine's file sets behind them. */
class FilesModel(private val api: EngineApi, private val root: File) {
    private val camera get() = File(root, "DCIM")

    fun media(): MediaStats {
        var s = MediaStats()
        camera.walkTopDown().filter { it.isFile }.forEach { f ->
            s = when (f.extension.lowercase()) {
                in PHOTO -> s.copy(photos = s.photos + 1, photoBytes = s.photoBytes + f.length())
                in VIDEO -> s.copy(videos = s.videos + 1, videoBytes = s.videoBytes + f.length())
                else -> s
            }
        }
        return s
    }

    /** The folders of [FOLDERS] that exist on this phone. */
    fun folders(): List<FolderStats> = FOLDERS.map { (name, path) -> FolderStats(name, File(root, path)) }.filter { it.dir.isDirectory }
        .map { it.copy(bytes = it.dir.walkTopDown().filter { f -> f.isFile }.sumOf { f -> f.length() }) }

    /** Makes sure the file sets of [wanted] exist and returns their ids, creating what is missing. */
    suspend fun ensure(wanted: List<Wanted>, repo: String): List<FileSet> {
        val have = api.fileSets().associateBy { it.name }
        return wanted.map { w -> have[w.name] ?: api.createFileSet(w.name, w.path.path, w.excludes, repo) }
    }

    fun photoSet() = Wanted(PHOTOS, camera, VIDEO.map { "*.$it" })

    fun videoSet() = Wanted(VIDEOS, camera, PHOTO.map { "*.$it" })

    fun folderSet(f: FolderStats) = Wanted("$FOLDER_PREFIX${f.name}", f.dir, emptyList())

    class Wanted(val name: String, val path: File, val excludes: List<String>)

    companion object {
        const val PHOTOS = "BombVault Fotos"
        const val VIDEOS = "BombVault Videos"
        const val FOLDER_PREFIX = "BombVault Ordner "

        /** The names the person knows and where each lies below shared storage. */
        val FOLDERS = listOf(
            "DCIM" to "DCIM",
            "Pictures" to "Pictures",
            "Documents" to "Documents",
            "Download" to "Download",
            "WhatsApp" to "Android/media/com.whatsapp/WhatsApp/Media",
        )
    }
}
