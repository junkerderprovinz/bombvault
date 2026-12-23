package bombvault.halleluja.design

import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import rikka.shizuku.Shizuku
import java.io.File
import java.lang.reflect.Method

/** How far Shizuku is from being usable by this app. */
enum class ShizukuState { Missing, Stopped, NeedsPermission, Ready }

internal fun shizukuState(installed: Boolean, running: Boolean, granted: Boolean): ShizukuState = when {
    running && granted -> ShizukuState.Ready
    running -> ShizukuState.NeedsPermission
    installed -> ShizukuState.Stopped
    else -> ShizukuState.Missing
}

/** Shizuku and the forks that speak its protocol under a package name of their own. */
private val MANAGERS = listOf("moe.shizuku.privileged.api", "af.shizuku.plus.api", "com.hamondev.shevery")

internal fun shizukuManager(installed: (String) -> Boolean): String? = MANAGERS.firstOrNull(installed)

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

    fun state(context: Context): ShizukuState {
        val running = running()
        return shizukuState(manager(context) != null, running, running && granted())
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
        val app = MANAGERS.firstNotNullOfOrNull(context.packageManager::getLaunchIntentForPackage) ?: return
        context.startActivity(app)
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

    private fun manager(context: Context): String? = shizukuManager { installed(context, it) }

    private fun installed(context: Context, name: String): Boolean = try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            context.packageManager.getPackageInfo(name, PackageManager.PackageInfoFlags.of(0))
        } else {
            @Suppress("DEPRECATION")
            context.packageManager.getPackageInfo(name, 0)
        }
        true
    } catch (_: PackageManager.NameNotFoundException) {
        false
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
