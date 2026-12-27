package bombvault.halleluja.design

import android.app.AppOpsManager
import android.content.ContentProviderClient
import android.content.ContentResolver
import android.content.Context
import android.content.pm.PackageManager
import android.os.Process
import bombvault.halleluja.design.model.PhoneRecord
import java.io.Closeable

/** The way to the records on a phone without root, through the permissions the person gave the app. */
internal class AppRecords(private val context: Context) : RecordAccess, Closeable {
    private val opened = mutableListOf<ContentProviderClient>()

    override fun provider(authority: String): ContentProviderClient {
        val client = context.contentResolver.acquireContentProviderClient(authority) ?: error("the phone has no $authority")
        opened += client
        return client
    }

    /** Android shows an app no accounts but its own, though it does say which kinds of account have a sync for [authority]. */
    override fun synced(authority: String): (String, String) -> Boolean {
        val types = ContentResolver.getSyncAdapterTypes().filter { it.authority == authority }.map { it.accountType }.toSet()
        return { _, type -> type in types }
    }

    override fun <T> writingMessages(work: () -> T): T {
        val ops = context.getSystemService(AppOpsManager::class.java)
        if (ops.unsafeCheckOpNoThrow("android:write_sms", Process.myUid(), context.packageName) == AppOpsManager.MODE_ALLOWED) return work()
        val shell = ShizukuAccess.shell(context) ?: error("Android lets only the SMS app write messages")
        fun set(mode: String) = shell.run(listOf("cmd", "appops", "set", context.packageName, "WRITE_SMS", mode), null)
        val answer = set("allow")
        check(answer.code == 0) { answer.output }
        try {
            return work()
        } finally {
            set("default")
        }
    }

    override fun close() = opened.forEach { it.close() }
}

/** The permissions for [record] that Android has not given the app. */
internal fun Context.missingFor(record: PhoneRecord): List<String> =
    record.permissions.filter { checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
