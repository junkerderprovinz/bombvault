package bombvault.halleluja.design

import android.accounts.AccountManager
import android.annotation.SuppressLint
import android.app.AppOpsManager
import android.content.AttributionSource
import android.content.ContentProviderClient
import android.content.ContentResolver
import android.content.Context
import android.content.ContextWrapper
import android.os.Binder
import android.os.Build
import android.os.IBinder
import android.os.Looper
import android.os.Process
import androidx.annotation.RequiresApi
import java.io.File
import kotlin.system.exitProcess

/**
 * Reads and writes the messages, calls, contacts and calendars of a phone with
 * root. The engine starts it with app_process, so the app itself asks for none
 * of the permissions. The last line it prints is how many records it read or
 * added.
 */
object Records {
    @JvmStatic
    fun main(args: Array<String>) {
        try {
            val (verb, kind, path) = args
            println(moveRecords(RecordRequest(verb, kind, File(path), "accounts" in args), RootContext(systemContext())))
        } catch (e: Throwable) {
            System.err.println(e)
            exitProcess(1)
        }
        // The threads that answer other processes would keep it running.
        exitProcess(0)
    }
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
private class RootContext(base: Context) : ContextWrapper(base), RecordAccess {
    private val resolver = object : ContentResolver(this) {}

    override fun getPackageName() = "root"

    override fun getOpPackageName() = "root"

    @RequiresApi(Build.VERSION_CODES.S)
    override fun getAttributionSource(): AttributionSource = AttributionSource.Builder(Process.myUid()).setPackageName(packageName).build()

    override fun getContentResolver() = resolver

    /** Opens a provider without an app behind the caller, which the public way refuses. */
    @SuppressLint("PrivateApi", "DiscouragedPrivateApi")
    override fun provider(authority: String): ContentProviderClient {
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

    override fun synced(authority: String): (String, String) -> Boolean {
        val accounts = AccountManager.get(this).accounts.map { it.name to it.type }.toSet()
        return { name, type -> (name to type) in accounts }
    }

    override fun <T> writingMessages(work: () -> T): T {
        val op = "android:write_sms"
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
}
