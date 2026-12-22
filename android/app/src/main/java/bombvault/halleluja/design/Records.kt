package bombvault.halleluja.design

import android.accounts.AccountManager
import android.annotation.SuppressLint
import android.app.AppOpsManager
import android.content.AttributionSource
import android.content.ContentProviderClient
import android.content.ContentProviderOperation
import android.content.ContentResolver
import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.content.ContextWrapper
import android.database.Cursor
import android.net.Uri
import android.os.Binder
import android.os.Build
import android.os.IBinder
import android.os.Looper
import android.os.Process
import android.provider.CallLog
import android.provider.ContactsContract.Data
import android.provider.ContactsContract.RawContacts
import android.provider.Telephony
import android.util.Base64
import androidx.annotation.RequiresApi
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileNotFoundException
import kotlin.system.exitProcess

/**
 * Reads and writes the messages, calls and contacts of the phone. The engine
 * starts it with app_process as root, so the app itself asks for none of the
 * permissions. The last line it prints is how many records it read or added.
 */
object Records {
    @JvmStatic
    fun main(args: Array<String>) {
        try {
            val (verb, kind, path) = args
            println(run(verb, kind, File(path)))
        } catch (e: Throwable) {
            System.err.println(e)
            exitProcess(1)
        }
        // The threads that answer other processes would keep it running.
        exitProcess(0)
    }

    private fun run(verb: String, kind: String, file: File): Int {
        val phone = RootContext(systemContext())
        val records = when (kind) {
            "sms" -> Messages(phone)
            "calls" -> Calls(phone)
            "contacts" -> Contacts(phone)
            else -> error("unknown records $kind")
        }
        return when (verb) {
            "export" -> records.read().let { found ->
                file.writeText(JSONArray(found).toString())
                found.size
            }
            "import" -> records.add(JSONArray(file.readText()).objects)
            else -> error("unknown verb $verb")
        }
    }
}

private interface RecordSource {
    fun read(): List<JSONObject>

    /** Adds what is missing and returns how many that were. */
    fun add(saved: List<JSONObject>): Int
}

/** The system's own context, which a process without an app has to ask for. */
@SuppressLint("PrivateApi", "DiscouragedPrivateApi")
private fun systemContext(): Context {
    @Suppress("DEPRECATION")
    Looper.prepareMainLooper()
    val thread = Class.forName("android.app.ActivityThread")
    return thread.getMethod("getSystemContext").invoke(thread.getMethod("systemMain").invoke(null)) as Context
}

/** Introduces the process as root, the one package name Android accepts from its user. */
private class RootContext(base: Context) : ContextWrapper(base) {
    private val resolver = object : ContentResolver(this) {}

    override fun getPackageName() = "root"

    override fun getOpPackageName() = "root"

    @RequiresApi(Build.VERSION_CODES.S)
    override fun getAttributionSource(): AttributionSource = AttributionSource.Builder(Process.myUid()).setPackageName(packageName).build()

    override fun getContentResolver() = resolver

    /** Opens a provider without an app behind the caller, which the public way refuses. */
    @SuppressLint("PrivateApi", "DiscouragedPrivateApi")
    fun provider(authority: String): ContentProviderClient {
        val manager = Class.forName("android.app.ActivityManager").getMethod("getService").invoke(null)!!
        val open = Class.forName("android.app.IActivityManager")
            .getMethod("getContentProviderExternal", String::class.java, Int::class.java, IBinder::class.java, String::class.java)
        val holder = open.invoke(manager, authority, 0, Binder(), null) ?: error("the phone has no $authority")
        val provider = holder.javaClass.getField("provider").get(holder)
        return ContentProviderClient::class.java
            .getDeclaredConstructor(ContentResolver::class.java, Class.forName("android.content.IContentProvider"), String::class.java, Boolean::class.java)
            .apply { isAccessible = true }
            .newInstance(resolver, provider, authority, true)
    }
}

/** A table whose rows stand on their own. Phones leave out columns, so it takes those of [columns] that are there. */
private open class Table(
    phone: RootContext,
    private val uri: Uri,
    private val columns: List<String>,
    private val key: List<String>,
    private val where: String? = null,
) : RecordSource {
    private val provider = phone.provider(uri.authority!!)

    override fun read(): List<JSONObject> = provider.rows(uri, where, "date, _id") { it.json(columns) }

    override fun add(saved: List<JSONObject>): Int {
        val missing = missingRecords(saved, read(), keyOf(key))
        val added = missing.chunked(CHUNK).sumOf { part -> provider.bulkInsert(uri, part.map { it.values() }.toTypedArray()) }
        check(added == missing.size) { "Android took $added of ${missing.size}" }
        return added
    }
}

/** What came in and went out. Drafts and messages that wait to be sent stay out, so that no phone sends one again. */
private class Messages(private val phone: RootContext) : Table(
    phone, Telephony.Sms.CONTENT_URI,
    listOf(
        "address", "date", "date_sent", "protocol", "read", "status", "type", "reply_path_present", "subject", "body", "service_center",
        "locked", "error_code", "seen",
    ),
    key = listOf("date", "type", "address", "body"),
    where = "type IN (${Telephony.Sms.MESSAGE_TYPE_INBOX}, ${Telephony.Sms.MESSAGE_TYPE_SENT})",
) {
    override fun add(saved: List<JSONObject>): Int = phone.allowed("android:write_sms") { super.add(saved) }
}

private class Calls(phone: RootContext) : Table(
    phone, CallLog.Calls.CONTENT_URI,
    listOf("number", "date", "duration", "type", "new", "is_read", "presentation", "countryiso", "name", "features"),
    key = listOf("date", "number", "duration", "type"),
)

/** The contacts that live on the phone alone. Those of an account come back with its next sync. */
private class Contacts(private val phone: RootContext) : RecordSource {
    private val provider = phone.provider(RawContacts.CONTENT_URI.authority!!)

    override fun read(): List<JSONObject> {
        val accounts = AccountManager.get(phone).accounts.map { it.name to it.type }.toSet()
        return withData { onThePhone(it.getString(1), it.getString(2), accounts) }.map { (id, contact) ->
            photo(id)?.let { contact.getJSONArray("data").put(JSONObject().put("mimetype", PHOTO_ROW).put(PHOTO + BYTES, encoded(it))) }
            contact
        }
    }

    override fun add(saved: List<JSONObject>): Int {
        val missing = missingRecords(saved, withData { true }.map { it.second }, ::contactKey)
        missing.forEach { provider.applyBatch(insertion(it)) }
        return missing.size
    }

    /** The contacts that [wanted] takes by their row, with everything but their photos. */
    private fun withData(wanted: (Cursor) -> Boolean): List<Pair<Long, JSONObject>> {
        val columns = arrayOf("_id", "account_name", "account_type", "starred")
        val contacts = provider.rows(RawContacts.CONTENT_URI, "deleted=0", "_id", columns) { row ->
            if (wanted(row)) row.getLong(0) to JSONObject().put("starred", row.getInt(3)).put("data", JSONArray()) else null
        }.filterNotNull()
        val byId = contacts.toMap()
        // The groups are numbered anew on each phone.
        provider.rows(Data.CONTENT_URI, "mimetype NOT IN ('$PHOTO_ROW', '$GROUP_ROW')", "raw_contact_id, _id", arrayOf("raw_contact_id") + DATA_COLUMNS) { row ->
            byId[row.getLong(0)]?.getJSONArray("data")?.put(row.json(DATA_COLUMNS.asList()))
        }
        return contacts
    }

    private fun photo(id: Long): ByteArray? {
        val contact = ContentUris.withAppendedId(RawContacts.CONTENT_URI, id)
        val large = try {
            provider.openAssetFile(Uri.withAppendedPath(contact, RawContacts.DisplayPhoto.CONTENT_DIRECTORY), "r")?.use { it.createInputStream().readBytes() }
        } catch (_: FileNotFoundException) {
            null
        }
        return large ?: provider.rows(Data.CONTENT_URI, "raw_contact_id=$id AND mimetype='$PHOTO_ROW'", "_id", arrayOf(PHOTO)) { it.getBlob(0) }.firstOrNull()
    }

    private fun insertion(contact: JSONObject): ArrayList<ContentProviderOperation> {
        val all = arrayListOf(ContentProviderOperation.newInsert(RawContacts.CONTENT_URI).withValue("starred", contact.optInt("starred")).build())
        contact.getJSONArray("data").objects.mapTo(all) {
            ContentProviderOperation.newInsert(Data.CONTENT_URI).withValues(it.values()).withValueBackReference(Data.RAW_CONTACT_ID, 0).build()
        }
        return all
    }
}

/** Runs [work] while [op] is allowed to root, which Android otherwise keeps for the app that handles messages. */
private fun <T> Context.allowed(op: String, work: () -> T): T {
    val ops = getSystemService(AppOpsManager::class.java)
    val before = ops.unsafeCheckOpRaw(op, Process.myUid(), packageName)
    fun set(mode: Int) = AppOpsManager::class.java.getMethod("setUidMode", String::class.java, Int::class.java, Int::class.java)
        .invoke(ops, op, Process.myUid(), mode)
    set(AppOpsManager.MODE_ALLOWED)
    try {
        return work()
    } finally {
        set(before)
    }
}

private fun <T> ContentProviderClient.rows(uri: Uri, where: String?, order: String, columns: Array<String>? = null, read: (Cursor) -> T): List<T> {
    val found = query(uri, columns, where, null, order) ?: error("${uri.authority} did not answer")
    return found.use { generateSequence { if (it.moveToNext()) read(it) else null }.toList() }
}

private fun Cursor.json(columns: List<String>): JSONObject {
    val row = JSONObject()
    for (name in columns) {
        val at = getColumnIndex(name)
        if (at < 0 || isNull(at)) continue
        if (getType(at) == Cursor.FIELD_TYPE_BLOB) row.put(name + BYTES, encoded(getBlob(at))) else row.put(name, getString(at))
    }
    return row
}

private fun JSONObject.values(): ContentValues = ContentValues().also { to ->
    keys().forEach { if (it.endsWith(BYTES)) to.put(it.removeSuffix(BYTES), Base64.decode(getString(it), Base64.NO_WRAP)) else to.put(it, getString(it)) }
}

private fun encoded(bytes: ByteArray) = Base64.encodeToString(bytes, Base64.NO_WRAP)

private const val CHUNK = 100
private const val PHOTO = "data15"

/** Ends the name of a column that holds bytes. */
private const val BYTES = ":base64"
private val DATA_COLUMNS = arrayOf("mimetype", "is_primary", "is_super_primary") + (1..15).map { "data$it" }
