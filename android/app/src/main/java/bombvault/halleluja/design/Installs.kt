package bombvault.halleluja.design

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.os.SystemClock
import android.provider.Settings
import android.util.Log
import bombvault.halleluja.design.model.AppInstalls
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import java.util.concurrent.atomic.AtomicBoolean

/**
 * APKs the engine restored for an app and left for the system installer, and
 * the permissions it wants granted once the app is there. A request may hold
 * only permissions, for an app that is installed already.
 */
internal class InstallRequest(val packageName: String, val folder: File, val files: List<File>, val grants: List<String> = emptyList())

private val PERMISSION = Regex("[A-Za-z][A-Za-z0-9_.]*")

private const val REQUEST = "request.json"

/**
 * Reads the request the engine left in [folder]. The engine writes it last, so a
 * folder without one is still being written. File names that are not plain
 * APK names are refused, so a request cannot reach outside its folder.
 */
internal fun readInstallRequest(folder: File): InstallRequest? {
    val file = File(folder, REQUEST)
    if (!file.isFile) return null
    return try {
        val json = JSONObject(file.readText())
        val names = json.getJSONArray("files")
        val files = (0 until names.length()).map { names.getString(it) }
        val wanted = json.optJSONArray("grants")
        val grants = if (wanted == null) emptyList() else (0 until wanted.length()).map { wanted.getString(it) }
        if (json.getString("package") != folder.name || (files.isEmpty() && grants.isEmpty())) return null
        if (files.any { it.contains('/') || it.contains('\\') || !it.endsWith(".apk") || !File(folder, it).isFile }) return null
        if (grants.any { !PERMISSION.matches(it) }) return null
        InstallRequest(folder.name, folder, files.map { File(folder, it) }, grants)
    } catch (_: Exception) {
        null
    }
}

/** The requests waiting in [root], by package name. */
internal fun pendingInstalls(root: File): List<InstallRequest> =
    (root.listFiles { f -> f.isDirectory }?.sortedBy { it.name } ?: emptyList()).mapNotNull(::readInstallRequest)

/**
 * The installs the person is asked about, one at a time. A second question would come up while the first covers the app, and Android drops
 * what an app in the background opens.
 */
internal class InstallQuestions {
    private var open: String? = null
    private var inFrontSince = 0L
    private val failed = HashSet<String>()

    /** The install to ask about at [now], or null while another waits for its answer. */
    @Synchronized
    fun next(waiting: List<InstallRequest>, now: Long): InstallRequest? {
        if (open != null) return null
        return waiting.firstOrNull()?.also {
            open = it.packageName
            inFrontSince = now
        }
    }

    /** Whether the open question got lost: it would cover the app, which has been in front for a while. */
    @Synchronized
    fun lost(now: Long): Boolean {
        if (open == null || now - inFrontSince < LOST_MS) return false
        inFrontSince = now
        return true
    }

    @Synchronized
    fun cameBack(now: Long) {
        inFrontSince = now
    }

    @Synchronized
    fun settled(packageName: String, installed: Boolean) {
        if (open == packageName) open = null
        if (installed) failed -= packageName else failed += packageName
    }

    /** Those of [packages] whose last install was cancelled or did not work. */
    @Synchronized
    fun failed(packages: Set<String>): Set<String> = packages intersect failed

    private companion object {
        const val LOST_MS = 20_000L
    }
}

/**
 * Installs what a restore without root left behind. With Shizuku ready the
 * shell user installs it and grants the permissions without asking. Without it
 * Android asks the person to confirm each install, because only the system may
 * install without root.
 */
object ApkInstaller {
    private const val TAG = "BombVault"
    internal const val EXTRA_PACKAGE = "bombvault.halleluja.design.INSTALL_PACKAGE"

    private val inFlight = HashSet<String>()
    private val questions = InstallQuestions()

    /** Android's confirmation of the open question, to show it again when it got lost. */
    @Volatile
    private var confirmation: Intent? = null

    @Volatile
    private var askedForPermission = false

    fun folder(context: Context) = File(Apps.folder(context), "install")

    /** Forget that the settings page was shown, so a person who came back gets it once more. */
    fun resetPrompt() {
        askedForPermission = false
        questions.cameBack(SystemClock.elapsedRealtime())
    }

    /** The installs the app itself still waits for or saw fail. */
    fun installs(context: Context) = object : AppInstalls {
        override suspend fun waiting(packages: Set<String>) =
            withContext(Dispatchers.IO) { pendingInstalls(folder(context)).any { it.packageName in packages } }

        override fun failed(packages: Set<String>) = questions.failed(packages)
    }

    private val shellBusy = AtomicBoolean(false)

    /** Installs what Shizuku can, then asks the person about the rest. */
    fun installPending(context: Context) {
        installWithShizuku(context)
        installWithPrompt(context)
    }

    /** Runs the waiting requests through Shizuku, which needs no one in front of the phone. */
    fun installWithShizuku(context: Context) {
        val shell = ShizukuAccess.shell(context) ?: return
        if (!shellBusy.compareAndSet(false, true)) return
        try {
            for (request in claim(pendingInstalls(folder(context)))) {
                if (request.files.isNotEmpty() && !installThroughShell(shell, request)) {
                    // The prompt takes it from here, with its own claim.
                    release(request.packageName)
                    continue
                }
                val granted = grantThroughShell(shell, request.packageName, request.grants)
                if (granted < request.grants.size) Log.w(TAG, "${request.packageName}: ${request.grants.size - granted} permissions were not granted")
                finish(request.packageName, request.folder, installed = true)
            }
        } finally {
            shellBusy.set(false)
        }
    }

    @Synchronized
    private fun claim(requests: List<InstallRequest>): List<InstallRequest> =
        requests.filter { inFlight.add(it.packageName) }

    @Synchronized
    private fun release(packageName: String) {
        inFlight.remove(packageName)
    }

    @Synchronized
    private fun installWithPrompt(context: Context) {
        val now = SystemClock.elapsedRealtime()
        if (questions.lost(now)) confirmation?.let(context::startActivity)
        val pending = pendingInstalls(folder(context)).filter { it.packageName !in inFlight }
        // Permissions alone cannot be granted without Shizuku, and nothing is left to install.
        pending.filter { it.files.isEmpty() }.forEach { finish(it.packageName, it.folder, installed = true) }
        val waiting = pending.filter { it.files.isNotEmpty() }
        if (waiting.isEmpty()) return
        if (!context.packageManager.canRequestPackageInstalls()) {
            if (!askedForPermission) {
                askedForPermission = true
                context.startActivity(
                    Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:${context.packageName}"))
                        .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                )
            }
            return
        }
        val request = questions.next(waiting, now) ?: return
        inFlight.add(request.packageName)
        confirmation = null
        try {
            commit(context, request)
        } catch (e: Exception) {
            Log.w(TAG, "could not install ${request.packageName}: ${e.javaClass.simpleName}")
            finish(request.packageName, request.folder, installed = false)
        }
    }

    internal fun confirm(context: Context, question: Intent) {
        confirmation = question.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        context.startActivity(question)
    }

    private fun commit(context: Context, request: InstallRequest) {
        val installer = context.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
        params.setAppPackageName(request.packageName)
        val id = installer.createSession(params)
        installer.openSession(id).use { session ->
            for (apk in request.files) {
                apk.inputStream().use { input ->
                    session.openWrite(apk.name, 0, apk.length()).use { out ->
                        input.copyTo(out)
                        session.fsync(out)
                    }
                }
            }
            val result = Intent(context, InstallResultReceiver::class.java).putExtra(EXTRA_PACKAGE, request.packageName)
            // The system adds the status to the intent, so the pending intent has to be mutable.
            val pending = PendingIntent.getBroadcast(context, id, result, PendingIntent.FLAG_MUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            session.commit(pending.intentSender)
        }
    }

    @Synchronized
    internal fun finish(packageName: String, folder: File, installed: Boolean) {
        inFlight.remove(packageName)
        // Whoever sees the request gone looks up how it ended.
        questions.settled(packageName, installed)
        folder.deleteRecursively()
    }
}

/** Takes the installer's answers: opens the confirmation it asks for and clears the request once it is settled. */
class InstallResultReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val packageName = intent.getStringExtra(ApkInstaller.EXTRA_PACKAGE) ?: return
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            @Suppress("DEPRECATION")
            intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)?.let { ApkInstaller.confirm(context, it) }
            return
        }
        ApkInstaller.finish(packageName, File(ApkInstaller.folder(context), packageName), installed = status == PackageInstaller.STATUS_SUCCESS)
    }
}
