package bombvault.halleluja.design

import android.content.ContentUris
import android.net.Uri
import android.os.ParcelFileDescriptor
import android.provider.Telephony.Mms
import android.provider.Telephony.Mms.Addr
import android.provider.Telephony.Mms.Part
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.FileNotFoundException
import java.io.IOException
import java.io.InputStream
import java.nio.file.Files
import java.nio.file.StandardCopyOption
import java.security.MessageDigest

/** Marks an attachment that the phone lists and could not read, so it has no file. */
internal const val UNREAD = "unread"

/** Names the file an attachment lies in. */
private const val FILE = "file"

/**
 * What came in and went out as MMS, which carries pictures, sounds and what is written to a group. Each message comes with the people of its
 * conversation, its addresses and its parts, whose texts stand in the record and whose attachments are files in [folder]. Drafts, messages
 * that wait to be sent and those that wait to be downloaded stay out.
 */
internal class MultimediaMessages(phone: RecordAccess, private val folder: File) : RecordSource {
    private val provider = phone.provider("mms")
    private val conversations = phone.provider("mms-sms")
    private val threads = HashMap<List<String>, Long>()

    override fun read(): List<JSONObject> {
        val attachments = mutableListOf<Pair<Long, JSONObject>>()
        val messages = messages { id, part -> attachments += id to part }
        checkRoom(attachments.sumOf { (id) -> open(id)?.use { it.statSize.coerceAtLeast(0) } ?: 0 }, folder.absoluteFile.parentFile!!.usableSpace)
        for ((id, part) in attachments) {
            val name = open(id)?.let { from -> ParcelFileDescriptor.AutoCloseInputStream(from).use { keepAttachment(it, folder) } }
            if (name == null) part.put(UNREAD, true) else part.put(FILE, name)
        }
        return messages
    }

    private fun open(id: Long): ParcelFileDescriptor? = try {
        provider.openFile(attachment(id), "r")
    } catch (_: FileNotFoundException) {
        null
    }

    override fun add(saved: List<JSONObject>): List<JSONObject> {
        val missing = missingRecords(saved, messages { _, _ -> }, ::mmsKey)
        missing.forEach(::insert)
        return missing
    }

    /** All messages without their attachments, which go to [attached] with the ID and the record of their part. */
    private fun messages(attached: (Long, JSONObject) -> Unit): List<JSONObject> {
        val people = people()
        val messages = provider.rows(Mms.CONTENT_URI, RECEIVED_OR_SENT, "date, _id") { row ->
            row.id("_id") to JSONObject()
                .put("message", row.json(MESSAGE_COLUMNS))
                .put("thread", JSONArray(people[row.id("thread_id")].orEmpty()))
                .put("parts", JSONArray())
        }.toMap()
        for ((id, message) in messages) {
            val addresses = provider.rows(addresses(ContentUris.withAppendedId(Mms.CONTENT_URI, id)), null, "_id") { it.json(ADDRESS_COLUMNS) }
            message.put("addresses", JSONArray(addresses))
        }
        provider.rows(ATTACHMENTS, null, "mid, seq, _id") { row ->
            messages[row.id("mid")]?.let { message ->
                val part = row.json(PART_COLUMNS)
                if (row.text(Part._DATA) != null) attached(row.id("_id"), part)
                message.getJSONArray("parts").put(part)
            }
        }
        return messages.values.toList()
    }

    /** The addresses of the people in each conversation but for the owner of the phone. */
    private fun people(): Map<Long, List<String>> {
        val addresses = conversations.rows(Uri.parse("content://mms-sms/canonical-addresses"), null, "_id") { it.text("_id") to it.text("address") }.toMap()
        return conversations.rows(Uri.parse("content://mms-sms/conversations?simple=true"), null, "_id") { row ->
            row.id("_id") to row.text("recipient_ids").orEmpty().split(' ').mapNotNull(addresses::get)
        }.toMap()
    }

    private fun insert(record: JSONObject) {
        val people = record.getJSONArray("thread").let { all -> List(all.length(), all::getString) }
        val message = record.getJSONObject("message").values().apply { put("thread_id", threads.getOrPut(people) { thread(people) }) }
        val made = provider.insert(Mms.CONTENT_URI, message) ?: error("Android took no MMS")
        // What Android tells an app that may not write.
        check(ContentUris.parseId(made) != 0L) { "Android lets only the SMS app write messages" }
        try {
            record.getJSONArray("addresses").objects.forEach { provider.insert(addresses(made), it.values()) }
            record.getJSONArray("parts").objects.filterNot { it.has(UNREAD) }.forEach { insertPart(made, it) }
        } catch (e: Exception) {
            // The next attempt would take half a message for a whole one.
            provider.delete(made, null, null)
            throw e
        }
    }

    private fun insertPart(message: Uri, part: JSONObject) {
        val made = provider.insert(Uri.withAppendedPath(message, "part"), part.values().apply { remove(FILE) }) ?: error("Android took no part of an MMS")
        if (!part.has(FILE)) return
        val to = provider.openFile(attachment(ContentUris.parseId(made)), "w") ?: error("Android took no attachment of an MMS")
        ParcelFileDescriptor.AutoCloseOutputStream(to).use { out -> File(folder, part.getString(FILE)).inputStream().use { it.copyTo(out) } }
    }

    /** Asks for the conversation with [people] the way Telephony.Threads.getOrCreateThreadId does, which needs the context of an app. */
    private fun thread(people: List<String>): Long {
        val uri = Uri.parse("content://mms-sms/threadID").buildUpon()
        people.ifEmpty { listOf(NOBODY) }.forEach { uri.appendQueryParameter("recipient", it) }
        return conversations.rows(uri.build(), null, "_id", arrayOf("_id")) { it.getLong(0) }.first()
    }

    private fun addresses(message: Uri): Uri = Uri.withAppendedPath(message, "addr")

    private fun attachment(id: Long): Uri = ContentUris.withAppendedId(ATTACHMENTS, id)

    private companion object {
        val ATTACHMENTS: Uri = Uri.parse("content://mms/part")

        /** The types of a message that was sent and of one that was downloaded. */
        const val RECEIVED_OR_SENT = "msg_box IN (${Mms.MESSAGE_BOX_INBOX}, ${Mms.MESSAGE_BOX_SENT}) AND m_type IN (128, 132)"

        /** How the messaging app of Android names a sender that nobody told it. */
        const val NOBODY = "\u02BCUNKNOWN_SENDER!\u02BC"

        /** What would make an app send a report or fetch the message again is not among them. */
        val MESSAGE_COLUMNS = listOf(
            Mms.DATE, Mms.DATE_SENT, Mms.MESSAGE_BOX, Mms.READ, Mms.SEEN, Mms.LOCKED, Mms.MESSAGE_ID, Mms.SUBJECT, Mms.SUBJECT_CHARSET, Mms.CONTENT_TYPE,
            Mms.MESSAGE_CLASS, Mms.MESSAGE_TYPE, Mms.MMS_VERSION, Mms.MESSAGE_SIZE, Mms.PRIORITY, Mms.TRANSACTION_ID, Mms.RESPONSE_STATUS,
            Mms.RETRIEVE_STATUS, Mms.TEXT_ONLY,
        )
        val ADDRESS_COLUMNS = listOf(Addr.ADDRESS, Addr.TYPE, Addr.CHARSET)
        val PART_COLUMNS = listOf(
            Part.SEQ, Part.CONTENT_TYPE, Part.NAME, Part.CHARSET, Part.CONTENT_DISPOSITION, Part.FILENAME, Part.CONTENT_ID, Part.CONTENT_LOCATION,
            Part.CT_START, Part.CT_TYPE, Part.TEXT,
        )
    }
}

/** The phone has [missing] bytes too few to lay down the attachments of its messages for the backup. */
internal class PhoneFull(val missing: Long) : Exception("the phone has no room for the attachments of the messages")

/** Stays free, because Android and the backup go on writing while the attachments lie there. */
internal const val RESERVE = 50L shl 20

/** Throws [PhoneFull] when attachments of [needed] bytes do not fit into the [free] ones. */
internal fun checkRoom(needed: Long, free: Long) {
    val missing = needed + RESERVE - free
    if (needed > 0 && missing > 0) throw PhoneFull(missing)
}

/**
 * Copies [from] into [folder] and returns the name of the file, or null when [from] breaks off. The name is the checksum of the content, so a
 * picture sent twice is there once and has the same name in every backup.
 */
internal fun keepAttachment(from: InputStream, folder: File): String? {
    folder.mkdirs()
    val copy = File.createTempFile("part", null, folder)
    val checksum = MessageDigest.getInstance("SHA-256")
    val whole = copy.outputStream().use { to ->
        val buffer = ByteArray(DEFAULT_BUFFER_SIZE)
        // Only the reading may fail. A full disk has to end the backup.
        fun next(): Int? = try {
            from.read(buffer)
        } catch (_: IOException) {
            null
        }
        var read = next()
        while (read != null && read >= 0) {
            checksum.update(buffer, 0, read)
            to.write(buffer, 0, read)
            read = next()
        }
        read != null
    }
    if (!whole) {
        copy.delete()
        return null
    }
    val name = checksum.digest().joinToString("") { "%02x".format(it) }
    Files.move(copy.toPath(), File(folder, name).toPath(), StandardCopyOption.REPLACE_EXISTING)
    return name
}
