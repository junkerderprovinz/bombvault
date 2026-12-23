package bombvault.halleluja.design

import android.content.Context
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.os.Build
import android.os.IBinder
import rikka.shizuku.Shizuku
import java.io.File
import java.lang.reflect.Method
import kotlin.concurrent.thread

/** How far Shizuku is from being usable by this app. */
enum class ShizukuState { Missing, Stopped, NeedsPermission, Ready }

internal fun shizukuState(installed: Boolean, running: Boolean, granted: Boolean): ShizukuState = when {
    running && granted -> ShizukuState.Ready
    running -> ShizukuState.NeedsPermission
    installed -> ShizukuState.Stopped
    else -> ShizukuState.Missing
}

private const val SHARED_NAME = "moe.shizuku.privileged.api"

/**
 * Shizuku and the forks that speak its protocol, in the order the app offers them.
 * [certificate] is the SHA-256 of the key that signs the releases on [page].
 */
enum class ShizukuEdition(val packageName: String, val certificate: String, val page: String) {
    Next(SHARED_NAME, "06360bb800d1a117c3a22c91a58e638bcd37281cb4d644fcfac5d7238c654293", "https://github.com/rushiranpise/Shizuku-Next/releases/latest"),
    SkyBoy(SHARED_NAME, "19c20369132f7798b8938bf712c8bad0a57fbaad01ddc81c4e049717c3a3381e", "https://github.com/HSSkyBoy/Shizuku/releases/latest"),
    Shevery("com.hamondev.shevery", "f1673c7e4ecdbaecc134dae9ffd7f8ce0815d58deb4d590d8770f7ed8cd61670", "https://github.com/HmnDev-Tech/shevery/releases/latest"),

    // Every release so far is a prerelease, which /latest does not find.
    Plus("af.shizuku.plus.api", "317c5ecad91285fc0f3cfd2c91775825d57541a6db253e94b15413264d055b80", "https://github.com/thejaustin/ShizukuPlus/releases"),
    Original(SHARED_NAME, "268b5590e868fb08bae7e0ac413564cd1ff88f5ccff74af9dbd0dc918e30db30", "https://github.com/RikkaApps/Shizuku/releases/latest"),
}

private val PACKAGES = ShizukuEdition.entries.map { it.packageName }.distinct()

/**
 * An app installed under one of the package names. [certificate] is null for a key no edition uses.
 * An app without a page that [opens] is only a helper that a fork keeps under Shizuku's name.
 */
data class ShizukuApp(val packageName: String, val label: String, val certificate: String?, val opens: Boolean) {
    val edition: ShizukuEdition?
        get() {
            if (!opens) return null
            // Without a known key only a package name that belongs to one edition alone can tell.
            return ShizukuEdition.entries.firstOrNull { it.certificate == certificate }
                ?: ShizukuEdition.entries.singleOrNull { it.packageName == packageName }
        }
}

/**
 * What is installed of Shizuku. [current] is the edition that runs, or the only one there is, and
 * [unknown] says that a fork the app cannot name is among them.
 */
data class ShizukuApps(
    val editions: Set<ShizukuEdition> = emptySet(),
    val current: ShizukuEdition? = null,
    val unknown: Boolean = false,
    private val sharedName: ShizukuApp? = null,
) {
    /** Whether the person has to say which one to start. The window has no row for an unknown fork, so that one is started directly. */
    val needsChoice: Boolean get() = editions.size > 1 && !unknown

    /** The app that has to go before [edition] can be installed, because both use the same package name. */
    fun blocking(edition: ShizukuEdition): ShizukuApp? = sharedName.takeIf { edition.packageName == SHARED_NAME && edition !in editions }
}

/** Sums up the [found] apps, of which [running] is the package name of the one that runs, if that is known. */
internal fun shizukuApps(found: List<ShizukuApp>, running: String?): ShizukuApps {
    val managers = found.filter { it.opens }
    return ShizukuApps(
        editions = managers.mapNotNull { it.edition }.toSet(),
        current = (managers.singleOrNull() ?: managers.firstOrNull { it.packageName == running })?.edition,
        unknown = managers.any { it.edition == null },
        sharedName = found.firstOrNull { it.packageName == SHARED_NAME },
    )
}

/** The package an installed APK belongs to, read from its [path]. */
internal fun shizukuPackageAt(path: String): String? = PACKAGES.firstOrNull { "/$it-" in path }

/** What a command run as the shell user printed and how it ended. */
internal class ShellResult(val code: Int, val output: String)

/** Runs a command as the shell user, with the file as its input when given. */
internal fun interface Shell {
    fun run(args: List<String>, input: File?): ShellResult
}

/**
 * Shizuku lets the app run commands as the shell user without root, once the
 * person started Shizuku and allowed this app. It has to be started again after
 * every reboot, so the state is read each time it is asked for.
 */
object ShizukuAccess {
    private const val REQUEST_CODE = 4711

    private val listeners = LinkedHashSet<() -> Unit>()
    private var wired = false

    private val received = Shizuku.OnBinderReceivedListener { tell() }
    private val dead = Shizuku.OnBinderDeadListener { tell() }
    private val answered = Shizuku.OnRequestPermissionResultListener { _, _ -> tell() }

    /** The server that was asked which package it runs from, and its answer once it came. */
    private var asked: IBinder? = null
    private var runsFrom: String? = null

    fun state(context: Context): ShizukuState {
        val running = running()
        return shizukuState(PACKAGES.any { opens(context, it) }, running, running && granted())
    }

    fun apps(context: Context): ShizukuApps {
        val found = installed(context)
        return shizukuApps(found, if (found.count { it.opens } > 1 && ready(context)) runningPackage() else null)
    }

    fun ready(context: Context): Boolean = state(context) == ShizukuState.Ready

    /**
     * Asks Shizuku for the person's permission. The answer arrives through [listen].
     * While Shizuku is stopped its own app opens instead, because only there it can be started.
     */
    fun connect(context: Context) {
        if (running()) {
            if (!granted()) runCatching { Shizuku.requestPermission(REQUEST_CODE) }
            return
        }
        // A fork can hold the original package name with a helper that has no page to open.
        val app = PACKAGES.firstNotNullOfOrNull(context.packageManager::getLaunchIntentForPackage) ?: return
        context.startActivity(app)
    }

    /** Opens the app of [edition], where the person starts it. */
    fun open(context: Context, edition: ShizukuEdition) {
        val app = installed(context).firstOrNull { it.edition == edition } ?: return
        context.packageManager.getLaunchIntentForPackage(app.packageName)?.let(context::startActivity)
    }

    /** The shell to run commands in, or null while Shizuku is not ready. */
    internal fun shell(context: Context): Shell? = if (ready(context)) ShizukuShell else null

    /** Calls [onChange] whenever Shizuku starts, stops or answers the permission question. */
    @Synchronized
    fun listen(onChange: () -> Unit) {
        listeners.add(onChange)
        if (wired) return
        wired = true
        Shizuku.addBinderReceivedListener(received)
        Shizuku.addBinderDeadListener(dead)
        Shizuku.addRequestPermissionResultListener(answered)
    }

    @Synchronized
    fun unlisten(onChange: () -> Unit) {
        listeners.remove(onChange)
        if (listeners.isNotEmpty() || !wired) return
        wired = false
        Shizuku.removeBinderReceivedListener(received)
        Shizuku.removeBinderDeadListener(dead)
        Shizuku.removeRequestPermissionResultListener(answered)
    }

    @Synchronized
    private fun tell() {
        listeners.toList().forEach { it() }
    }

    private fun running(): Boolean = runCatching { Shizuku.pingBinder() && !Shizuku.isPreV11() }.getOrDefault(false)

    private fun granted(): Boolean =
        runCatching { Shizuku.checkSelfPermission() == PackageManager.PERMISSION_GRANTED }.getOrDefault(false)

    /**
     * Shizuku's interface does not say whose server answers. Its commands inherit the server's
     * environment though, where the starter put the path of the app it came from.
     */
    @Synchronized
    private fun runningPackage(): String? {
        val server = Shizuku.getBinder()
        if (server !== asked) {
            asked = server
            runsFrom = null
            thread {
                val found = shizukuPackageAt(ShizukuShell.run(listOf("/system/bin/printenv", "CLASSPATH"), null).output)
                answer(server, found)
            }
        }
        return runsFrom
    }

    @Synchronized
    private fun answer(server: IBinder?, found: String?) {
        if (server !== asked || found == null) return
        runsFrom = found
        tell()
    }

    private fun opens(context: Context, name: String): Boolean = context.packageManager.getLaunchIntentForPackage(name) != null

    private fun installed(context: Context): List<ShizukuApp> = PACKAGES.mapNotNull { name ->
        val packages = context.packageManager
        val app = packageInfo(packages, name)?.applicationInfo ?: return@mapNotNull null
        val key = ShizukuEdition.entries.map { it.certificate }
            .firstOrNull { packages.hasSigningCertificate(name, it.hexToByteArray(), PackageManager.CERT_INPUT_SHA256) }
        ShizukuApp(name, app.loadLabel(packages).toString(), key, opens(context, name))
    }

    private fun packageInfo(packages: PackageManager, name: String): PackageInfo? = try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            packages.getPackageInfo(name, PackageManager.PackageInfoFlags.of(0))
        } else {
            @Suppress("DEPRECATION")
            packages.getPackageInfo(name, 0)
        }
    } catch (_: PackageManager.NameNotFoundException) {
        null
    }
}

/**
 * Shizuku's library keeps its process start private and wants a service of ours
 * inside Shizuku's process instead. One short command at a time does not need
 * that, so the method is called by name. The release build keeps it, see
 * proguard-rules.pro.
 */
private object ShizukuShell : Shell {
    private val newProcess: Method by lazy {
        Shizuku::class.java.getDeclaredMethod(
            "newProcess",
            Array<String>::class.java,
            Array<String>::class.java,
            String::class.java,
        ).apply { isAccessible = true }
    }

    override fun run(args: List<String>, input: File?): ShellResult = try {
        val process = newProcess.invoke(null, args.toTypedArray(), null, null) as Process
        try {
            val out = process.outputStream
            if (input != null) input.inputStream().use { source -> out.use { source.copyTo(it) } } else out.close()
            val printed = process.inputStream.bufferedReader().readText()
            val failed = process.errorStream.bufferedReader().readText()
            ShellResult(process.waitFor(), (printed + failed).trim())
        } finally {
            process.destroy()
        }
    } catch (e: Exception) {
        ShellResult(-1, e.message ?: e.javaClass.simpleName)
    }
}
