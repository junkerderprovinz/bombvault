package bombvault.halleluja.design

import android.content.Context
import android.content.pm.ApplicationInfo
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.drawable.Drawable
import android.os.Build
import android.util.Log
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.io.IOException

/** One installed app as the engine's apps.json lists it. */
internal class AppRow(
    val packageName: String,
    val label: String,
    val versionName: String,
    val versionCode: Long,
    val uid: Int,
    val system: Boolean,
    val apks: List<String>,
    val dataDir: String,
    val deviceProtectedDataDir: String,
    val lastUpdateTime: Long,
    val firstInstallTime: Long,
    val minSdk: Int,
    /** The store or app that installed it, empty when Android does not know. */
    val installer: String,
)

private const val ICON_PX = 96

internal fun iconPath(packageName: String) = "icons/$packageName.png"

internal fun appsJson(rows: List<AppRow>): String {
    val out = JSONArray()
    for (row in rows) {
        out.put(
            JSONObject()
                .put("package", row.packageName)
                .put("label", row.label)
                .put("versionName", row.versionName)
                .put("versionCode", row.versionCode)
                .put("uid", row.uid)
                .put("system", row.system)
                .put("apks", JSONArray(row.apks))
                .put("dataDir", row.dataDir)
                .put("deviceProtectedDataDir", row.deviceProtectedDataDir)
                .put("lastUpdateTime", row.lastUpdateTime)
                .put("firstInstallTime", row.firstInstallTime)
                .put("minSdk", row.minSdk)
                .put("installer", row.installer)
                .put("icon", iconPath(row.packageName)),
        )
    }
    return out.toString()
}

/**
 * Writes apps.json into [folder], which is where the engine looks.
 */
internal fun writeApps(folder: File, rows: List<AppRow>) {
    replaceFile(folder, "apps.json", appsJson(rows))
}

/**
 * Writes a file the engine reads. It is renamed into place so the engine never
 * reads half of it, and each write replaces the one before, whoever created it.
 */
internal fun replaceFile(folder: File, name: String, text: String) {
    folder.mkdirs()
    val target = File(folder, name)
    val next = File(folder, "$name.new")
    next.writeText(text)
    if (!next.renameTo(target)) {
        target.delete()
        if (!next.renameTo(target)) throw IOException("could not replace ${target.path}")
    }
}

/** Reads the installed apps and keeps the engine's list and the icons next to it current. */
object Apps {
    private const val TAG = "BombVault"

    fun folder(context: Context) = File(Engine.dataDir(context), "android")

    @Synchronized
    fun publish(context: Context) {
        val manager = context.packageManager
        val packages = installed(manager)
        val icons = File(folder(context), "icons").apply { mkdirs() }
        val rows = packages.mapNotNull { pkg ->
            val info = pkg.applicationInfo ?: return@mapNotNull null
            try {
                icon(icons, pkg, info, manager)
            } catch (e: Exception) {
                Log.w(TAG, "no icon for ${pkg.packageName}: ${e.javaClass.simpleName}")
            }
            AppRow(
                packageName = pkg.packageName,
                label = info.loadLabel(manager).toString(),
                versionName = pkg.versionName ?: "",
                versionCode = pkg.longVersionCode,
                uid = info.uid,
                system = info.flags and ApplicationInfo.FLAG_SYSTEM != 0,
                apks = listOfNotNull(info.sourceDir) + (info.splitSourceDirs?.toList() ?: emptyList()),
                dataDir = info.dataDir ?: "",
                deviceProtectedDataDir = info.deviceProtectedDataDir ?: "",
                lastUpdateTime = pkg.lastUpdateTime,
                firstInstallTime = pkg.firstInstallTime,
                minSdk = info.minSdkVersion,
                installer = installer(manager, pkg.packageName),
            )
        }
        val names = rows.map { it.packageName }.toSet()
        icons.listFiles()?.forEach { if (it.nameWithoutExtension !in names) it.delete() }
        writeApps(folder(context), rows)
    }

    private fun installed(manager: PackageManager): List<PackageInfo> =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            manager.getInstalledPackages(PackageManager.PackageInfoFlags.of(0))
        } else {
            @Suppress("DEPRECATION")
            manager.getInstalledPackages(0)
        }

    private fun installer(manager: PackageManager, packageName: String): String = try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            manager.getInstallSourceInfo(packageName).installingPackageName
        } else {
            @Suppress("DEPRECATION")
            manager.getInstallerPackageName(packageName)
        }
    } catch (_: PackageManager.NameNotFoundException) {
        // Uninstalled since the list was read.
        null
    } ?: ""

    /** Draws the icon again only when the app was updated after the file was made. */
    private fun icon(folder: File, pkg: PackageInfo, info: ApplicationInfo, manager: PackageManager) {
        val file = File(folder, "${pkg.packageName}.png")
        if (file.exists() && file.lastModified() >= pkg.lastUpdateTime) return
        val bitmap = Bitmap.createBitmap(ICON_PX, ICON_PX, Bitmap.Config.ARGB_8888)
        val drawable: Drawable = info.loadIcon(manager)
        drawable.setBounds(0, 0, ICON_PX, ICON_PX)
        drawable.draw(Canvas(bitmap))
        file.outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
        bitmap.recycle()
    }
}
