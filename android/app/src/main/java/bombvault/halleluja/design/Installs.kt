package bombvault.halleluja.design

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.net.Uri
import android.provider.Settings
import android.util.Log
import org.json.JSONObject
import java.io.File

/** APKs the engine restored for an app and left for the system installer. */
internal class InstallRequest(val packageName: String, val folder: File, val files: List<File>)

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
        if (json.getString("package") != folder.name || files.isEmpty()) return null
        if (files.any { it.contains('/') || it.contains('\\') || !it.endsWith(".apk") || !File(folder, it).isFile }) return null
        InstallRequest(folder.name, folder, files.map { File(folder, it) })
    } catch (_: Exception) {
        null
    }
}

/** The requests waiting in [root], by package name. */
internal fun pendingInstalls(root: File): List<InstallRequest> =
    (root.listFiles { f -> f.isDirectory }?.sortedBy { it.name } ?: emptyList()).mapNotNull(::readInstallRequest)

/**
 * Installs what a restore without root left behind. Android asks the person to
 * confirm each install, because only the system may install without root.
 */
object ApkInstaller {
    private const val TAG = "BombVault"
    internal const val EXTRA_PACKAGE = "bombvault.halleluja.design.INSTALL_PACKAGE"

    private val inFlight = HashSet<String>()

    @Volatile
    private var askedForPermission = false

    fun folder(context: Context) = File(Apps.folder(context), "install")

    /** Forget that the settings page was shown, so a person who came back gets it once more. */
    fun resetPrompt() {
        askedForPermission = false
    }

    @Synchronized
    fun installPending(context: Context) {
        val waiting = pendingInstalls(folder(context)).filter { it.packageName !in inFlight }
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
        for (request in waiting) {
            inFlight.add(request.packageName)
            try {
                commit(context, request)
            } catch (e: Exception) {
                Log.w(TAG, "could not install ${request.packageName}: ${e.javaClass.simpleName}")
                finish(request.packageName, request.folder)
            }
        }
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
    internal fun finish(packageName: String, folder: File) {
        inFlight.remove(packageName)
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
            val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
            confirm?.let { context.startActivity(it.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
            return
        }
        ApkInstaller.finish(packageName, File(ApkInstaller.folder(context), packageName))
    }
}
