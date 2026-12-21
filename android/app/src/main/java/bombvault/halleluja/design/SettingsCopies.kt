package bombvault.halleluja.design

import android.content.ContentUris
import android.content.Context
import android.net.Uri
import android.provider.DocumentsContract
import android.provider.DocumentsContract.Document
import android.provider.MediaStore
import androidx.core.content.edit
import androidx.core.net.toUri
import bombvault.halleluja.design.model.CopiesModel
import bombvault.halleluja.design.model.CopyShelf
import bombvault.halleluja.design.model.PasswordKeep
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import java.io.IOException

/**
 * Download/BombVault, where the copies stay when the app is removed. Android
 * lists only the files this install wrote, so copies of an earlier one are
 * neither counted nor removed.
 */
class DownloadsShelf(private val context: Context) : CopyShelf {
    override fun names(): List<String> = files().map { it.second }

    override fun write(name: String, text: String) =
        Downloads.save(context, name, "application/json", FOLDER) { it.write(text.toByteArray()) }

    override fun delete(name: String) {
        files().filter { it.second == name }.forEach {
            context.contentResolver.delete(ContentUris.withAppendedId(MediaStore.Downloads.EXTERNAL_CONTENT_URI, it.first), null, null)
        }
    }

    private fun files(): List<Pair<Long, String>> {
        val columns = arrayOf(MediaStore.Downloads._ID, MediaStore.Downloads.DISPLAY_NAME)
        val cursor = context.contentResolver.query(
            MediaStore.Downloads.EXTERNAL_CONTENT_URI, columns, "${MediaStore.Downloads.RELATIVE_PATH}=?", arrayOf(FOLDER), null,
        ) ?: throw IOException("Downloads can't be read")
        return cursor.use { c -> buildList { while (c.moveToNext()) add(c.getLong(0) to c.getString(1)) } }
    }

    companion object {
        const val FOLDER = "Download/BombVault/"
    }
}

/** A folder the person picked, reached through the access Android granted for it. */
class TreeShelf(private val context: Context, private val tree: Uri) : CopyShelf {
    private val folder = DocumentsContract.getTreeDocumentId(tree)

    override fun names(): List<String> = files().map { it.second }

    override fun write(name: String, text: String) {
        val resolver = context.contentResolver
        val parent = DocumentsContract.buildDocumentUriUsingTree(tree, folder)
        val file = DocumentsContract.createDocument(resolver, parent, "application/json", name) ?: throw IOException("the folder refused the file")
        try {
            (resolver.openOutputStream(file) ?: throw IOException("the folder refused the file")).use { it.write(text.toByteArray()) }
        } catch (e: IOException) {
            DocumentsContract.deleteDocument(resolver, file)
            throw e
        }
    }

    override fun delete(name: String) {
        files().filter { it.second == name }.forEach {
            DocumentsContract.deleteDocument(context.contentResolver, DocumentsContract.buildDocumentUriUsingTree(tree, it.first))
        }
    }

    private fun files(): List<Pair<String, String>> {
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree, folder)
        val cursor = context.contentResolver.query(children, arrayOf(Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME), null, null, null)
            ?: throw IOException("the folder can't be read")
        return cursor.use { c -> buildList { while (c.moveToNext()) add(c.getString(0) to c.getString(1)) } }
    }

    companion object {
        /** The folder as the person knows it, such as Documents/BombVault. */
        fun label(tree: Uri): String = DocumentsContract.getTreeDocumentId(tree).let { it.substringAfter(':').ifEmpty { it } }
    }
}

/** The backup password, sealed with the app's Keystore key. */
private class StoredPassword(context: Context) : PasswordKeep {
    private val prefs = context.getSharedPreferences("copies", Context.MODE_PRIVATE)

    override fun read(): CharArray? = prefs.getString(KEY, null)?.let { String(EngineKey.unwrap(it)).toCharArray() }

    override fun write(password: CharArray?) {
        prefs.edit { if (password == null) remove(KEY) else putString(KEY, EngineKey.wrap(String(password).toByteArray())) }
    }

    private companion object {
        const val KEY = "password"
    }
}

/** One model of the copies for the whole process, which the app and the engine's service share. */
object SettingsCopies {
    @Volatile
    private var model: CopiesModel? = null

    fun of(context: Context): CopiesModel = model ?: synchronized(this) {
        model ?: build(context.applicationContext).also { model = it }
    }

    private fun build(context: Context): CopiesModel {
        val prefs = PrefsValues(context.getSharedPreferences("phone", Context.MODE_PRIVATE))
        val store = PhoneStore(prefs)
        val servers = AppParts.servers ?: Servers(context)
        val backup = Backup(servers, AppParts.pairing ?: Pairing(context, servers) {}, context.lookPrefs)
        val version = context.packageManager.getPackageInfo(context.packageName, 0).versionName ?: ""
        return CopiesModel(
            prefs,
            { folder -> if (folder.isEmpty()) DownloadsShelf(context) else TreeShelf(context, folder.toUri()) },
            { backup.settings(store.snapshot()) },
            backup::secrets,
            StoredPassword(context),
            version,
        )
    }
}
