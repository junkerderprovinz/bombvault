package bombvault.halleluja.design

import android.content.Context
import android.net.LocalServerSocket
import android.net.LocalSocket
import android.os.Process
import android.system.ErrnoException
import android.system.Os
import android.system.OsConstants
import android.util.Log
import bombvault.halleluja.design.model.PhoneRecord
import org.json.JSONObject
import java.io.Closeable
import java.io.File
import java.io.IOException

/**
 * Hands the messages, calls, contacts and calendars to an engine without root, which has none of the app's permissions. It answers one
 * request per connection and one connection at a time.
 */
internal class RecordServer private constructor(private val context: Context, private val socket: LocalServerSocket) : Closeable {
    private fun serve() {
        while (true) {
            val peer = try {
                socket.accept()
            } catch (_: IOException) {
                return
            }
            try {
                peer.use(::answer)
            } catch (e: IOException) {
                Log.w(TAG, "a request for records broke off: ${e.message}")
            }
        }
    }

    private fun answer(peer: LocalSocket) {
        // Any app can reach a socket of this kind.
        if (peer.peerCredentials.uid != Process.myUid()) return
        peer.soTimeout = REQUEST_MS
        val line = peer.inputStream.bufferedReader().readLine()
        peer.outputStream.write((recordAnswer { move(recordRequest(line)) } + "\n").toByteArray())
    }

    private fun move(request: RecordRequest): List<JSONObject> {
        val missing = PhoneRecord.of(listOf(request.kind)).flatMap(context::missingFor)
        check(missing.isEmpty()) { context.getString(R.string.ui_not_allowed) + " (" + missing.joinToString { it.substringAfterLast('.') } + ")" }
        return AppRecords(context).use { moveRecords(request, it) }
    }

    override fun close() {
        try {
            // Closing alone would leave the thread waiting for the next request.
            Os.shutdown(socket.fileDescriptor, OsConstants.SHUT_RDWR)
        } catch (e: ErrnoException) {
            Log.w(TAG, "the socket for the records would not shut down: ${e.message}")
        }
        socket.close()
    }

    companion object {
        private const val TAG = "BombVault"
        private const val REQUEST_MS = 10_000

        fun name(context: Context) = context.packageName + ".records"

        /** Starts to listen. Throws an [IOException] when the name is taken. */
        fun open(context: Context): RecordServer {
            val server = RecordServer(context, LocalServerSocket(name(context)))
            Thread(server::serve, "records").apply { isDaemon = true }.start()
            return server
        }
    }
}

/** What the engine asks for. With [accounts] an export also reads what the accounts on the phone hold. */
internal class RecordRequest(val verb: String, val kind: String, val file: File, val accounts: Boolean = false)

/** Reads the [line] the engine asks with, and throws when it is none. */
internal fun recordRequest(line: String?): RecordRequest {
    val asked = JSONObject(line ?: throw IOException("the engine asked nothing"))
    return RecordRequest(asked.getString("verb"), asked.getString("kind"), File(asked.getString("file")), asked.optBoolean("accounts"))
}

private fun movedAnswer(moved: List<JSONObject>): JSONObject = JSONObject()
    .put("count", moved.size)
    .put("unread", moved.sumOf { record -> record.optJSONArray("parts")?.objects.orEmpty().count { it.has(UNREAD) } })

/** The line that tells the engine how many records [work] moved and how many of their attachments are missing, or why it did not. */
internal fun recordAnswer(work: () -> List<JSONObject>): String = try {
    movedAnswer(work())
} catch (e: PhoneFull) {
    JSONObject().put("error", e.message).put("missing", e.missing)
} catch (e: Exception) {
    JSONObject().put("error", e.message ?: e.toString())
}.toString()
