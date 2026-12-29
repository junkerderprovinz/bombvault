package bombvault.halleluja.design

import android.content.ContentProviderClient
import android.content.ContentProviderOperation
import android.content.ContentUris
import android.content.ContentValues
import android.database.Cursor
import android.net.Uri
import android.provider.CallLog
import android.provider.ContactsContract.Data
import android.provider.ContactsContract.RawContacts
import android.provider.Telephony
import android.util.Base64
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileNotFoundException

/** How a process gets at the records: the helper as root, or the app with the permissions a person gave it. */
internal interface RecordAccess {
    /** Opens the provider of [authority]. */
    fun provider(authority: String): ContentProviderClient

    /** Tells which accounts, by name and type, bring back what they hold at [authority] with their next sync. */
    fun synced(authority: String): (String, String) -> Boolean

    /** Runs [work] while this process may write messages, which Android otherwise keeps for the SMS app. */
    fun <T> writingMessages(work: () -> T): T
}

/**
 * Reads the records [asked] for into their file with "export" or adds those in it with "import", and returns those it read or added.
 * Multimedia messages go into a file of their own beside the one of the text messages, which older backups have alone.
 */
internal fun moveRecords(asked: RecordRequest, phone: RecordAccess): List<JSONObject> {
    val records = when (asked.kind) {
        "sms" -> listOf(asked.file to Messages(phone), asked.file.resolveSibling("mms.json") to MultimediaMessages(phone, asked.file.resolveSibling("mms")))
        "calls" -> listOf(asked.file to Calls(phone))
        "contacts" -> listOf(asked.file to Contacts(phone, asked.accounts))
        "calendar" -> listOf(asked.file to Appointments(phone, asked.accounts))
        else -> error("unknown records ${asked.kind}")
    }
    val add = { records.filter { (file) -> file.exists() }.flatMap { (file, source) -> source.add(JSONArray(file.readText()).objects) } }
    return when (asked.verb) {
        "export" -> records.flatMap { (file, source) -> source.read().also { file.writeText(JSONArray(it).toString()) } }
        "import" -> if (asked.kind == "sms") phone.writingMessages(add) else add()
        else -> error("unknown verb ${asked.verb}")
    }
}

internal interface RecordSource {
    fun read(): List<JSONObject>

    /** Adds what is missing and returns it. */
    fun add(saved: List<JSONObject>): List<JSONObject>
}

/** A table whose rows stand on their own. Phones leave out columns, so it takes those of [columns] that are there. */
private open class Table(
    phone: RecordAccess,
    private val uri: Uri,
    private val columns: List<String>,
    private val key: List<String>,
    private val where: String? = null,
) : RecordSource {
    private val provider = phone.provider(uri.authority!!)

    override fun read(): List<JSONObject> = provider.rows(uri, where, "date, _id") { it.json(columns) }

    override fun add(saved: List<JSONObject>): List<JSONObject> {
        val missing = missingRecords(saved, read(), keyOf(key))
        val added = missing.chunked(CHUNK).sumOf { part -> provider.bulkInsert(uri, part.map { it.values() }.toTypedArray()) }
        check(added == missing.size) { "Android took $added of ${missing.size}" }
        return missing
    }
}

/** What came in and went out. Drafts and messages that wait to be sent stay out, so that no phone sends one again. */
private class Messages(phone: RecordAccess) : Table(
    phone, Telephony.Sms.CONTENT_URI,
    listOf(
        "address", "date", "date_sent", "protocol", "read", "status", "type", "reply_path_present", "subject", "body", "service_center",
        "locked", "error_code", "seen",
    ),
    key = listOf("date", "type", "address", "body"),
    where = "type IN (${Telephony.Sms.MESSAGE_TYPE_INBOX}, ${Telephony.Sms.MESSAGE_TYPE_SENT})",
)

private class Calls(phone: RecordAccess) : Table(
    phone, CallLog.Calls.CONTENT_URI,
    listOf("number", "date", "duration", "type", "new", "is_read", "presentation", "countryiso", "name", "features"),
    key = listOf("date", "number", "duration", "type"),
)

/**
 * The contacts that live on the phone alone, and with [accounts] those that an account brings back with its next sync too. All of them
 * come back as contacts of the phone.
 */
private class Contacts(private val phone: RecordAccess, private val accounts: Boolean) : RecordSource {
    private val provider = phone.provider(RawContacts.CONTENT_URI.authority!!)

    override fun read(): List<JSONObject> {
        val synced = phone.synced(RawContacts.CONTENT_URI.authority!!)
        return withData { accounts || onThePhone(it.getString(1), it.getString(2), synced) }.map { (id, contact) ->
            photo(id)?.let { contact.getJSONArray("data").put(JSONObject().put("mimetype", PHOTO_ROW).put(PHOTO + BYTES, encoded(it))) }
            contact
        }
    }

    override fun add(saved: List<JSONObject>): List<JSONObject> {
        val missing = missingRecords(saved, withData { true }.map { it.second }, ::contactKey)
        missing.forEach { provider.applyBatch(insertion(it)) }
        return missing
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

internal fun <T> ContentProviderClient.rows(uri: Uri, where: String?, order: String, columns: Array<String>? = null, read: (Cursor) -> T): List<T> {
    val found = query(uri, columns, where, null, order) ?: error("${uri.authority} did not answer")
    return found.use { generateSequence { if (it.moveToNext()) read(it) else null }.toList() }
}

internal fun Cursor.text(column: String): String? = getString(getColumnIndexOrThrow(column))

internal fun Cursor.id(column: String): Long = getLong(getColumnIndexOrThrow(column))

internal fun Cursor.json(columns: List<String>): JSONObject {
    val row = JSONObject()
    for (name in columns) {
        val at = getColumnIndex(name)
        if (at < 0 || isNull(at)) continue
        if (getType(at) == Cursor.FIELD_TYPE_BLOB) row.put(name + BYTES, encoded(getBlob(at))) else row.put(name, getString(at))
    }
    return row
}

internal fun JSONObject.values(): ContentValues = ContentValues().also { to ->
    keys().forEach { if (it.endsWith(BYTES)) to.put(it.removeSuffix(BYTES), Base64.decode(getString(it), Base64.NO_WRAP)) else to.put(it, getString(it)) }
}

private fun encoded(bytes: ByteArray) = Base64.encodeToString(bytes, Base64.NO_WRAP)

private const val CHUNK = 100
private const val PHOTO = "data15"

/** Ends the name of a column that holds bytes. */
private const val BYTES = ":base64"
private val DATA_COLUMNS = arrayOf("mimetype", "is_primary", "is_super_primary") + (1..15).map { "data$it" }
