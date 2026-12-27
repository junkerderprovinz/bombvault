package bombvault.halleluja.design

import android.annotation.SuppressLint
import android.content.Context
import android.os.Environment
import android.util.Log
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.io.RandomAccessFile
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.ServerSocket
import java.net.URL
import java.util.TimeZone
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit

enum class EngineState { Off, Starting, Running, Failed }

/**
 * Runs BombVault itself on the phone: the same server the container ships,
 * started from the app's native library folder because Android refuses to
 * execute files from anywhere else. With root on, the whole engine runs under
 * su, so the restic, tar and pm it starts are root too.
 */
object Engine {
    private const val TAG = "BombVault"
    private const val PREFS = "engine"
    private const val WANTED = "wanted"
    private const val START_WAIT_S = 90L
    private const val LOG_TAIL_BYTES = 16 * 1024L

    @Volatile
    var state = EngineState.Off
        private set

    @Volatile
    var port = 0
        private set

    @Volatile
    private var process: Process? = null

    @Volatile
    private var onRoot = false

    /** Hands the engine the records of the phone while it runs without root. It holds the application's context alone. */
    @SuppressLint("StaticFieldLeak")
    private var records: RecordServer? = null

    /** The engine that was given up on, whose exit then counts as a failure. */
    @Volatile
    private var gaveUp: Process? = null

    /** Stops that are the app's own doing, so the exit that follows is no crash. */
    private val asked = CopyOnWriteArrayList<Process>()

    private val listeners = CopyOnWriteArrayList<() -> Unit>()

    fun listen(listener: () -> Unit) {
        listeners.add(listener)
    }

    fun unlisten(listener: () -> Unit) {
        listeners.remove(listener)
    }

    private fun changed(next: EngineState) {
        state = next
        listeners.forEach { it() }
    }

    /** Whether the person turned the engine on, which also decides if a reboot starts it. */
    fun wanted(context: Context): Boolean = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean(WANTED, false)

    fun setWanted(context: Context, on: Boolean) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean(WANTED, on).apply()
    }

    fun binary(context: Context) = File(context.applicationInfo.nativeLibraryDir, "libbombvault.so")

    /** False on a build without the engine, such as one for a phone that is not 64-bit ARM. */
    fun supported(context: Context) = binary(context).exists()

    fun home(context: Context): File = File(context.filesDir, "engine").apply { mkdirs() }

    fun dataDir(context: Context): File = File(context.filesDir, "bombvault").apply { mkdirs() }

    fun log(context: Context) = File(home(context), "engine.log")

    /** The output of the start before, which holds the crash once the engine has been started again. */
    fun previousLog(context: Context) = File(home(context), "engine.previous.log")

    /** The last lines of the engine's output, for the card that says why it did not start. */
    fun tail(context: Context, lines: Int = 12): String {
        val file = log(context)
        if (!file.exists()) return ""
        return RandomAccessFile(file, "r").use { f ->
            val from = maxOf(0L, f.length() - LOG_TAIL_BYTES)
            f.seek(from)
            val bytes = ByteArray((f.length() - from).toInt())
            f.readFully(bytes)
            String(bytes).lines().filter { it.isNotBlank() }.takeLast(lines).joinToString("\n")
        }
    }

    private fun note(context: Context, line: String) {
        Log.i(TAG, line)
        try {
            log(context).appendText(line + "\n")
        } catch (_: Exception) {
            // Logcat still has the line.
        }
    }

    /**
     * Starts the engine and waits until it answers, so call it off the main
     * thread. Returns whether it runs now. An engine that is up already, or on
     * its way, is left alone.
     */
    fun start(context: Context): Boolean {
        val launched = synchronized(this) {
            if (process?.isAlive == true) return state == EngineState.Running
            launch(context)
        } ?: return false
        return awaitHealth(context, launched)
    }

    private fun launch(context: Context): Process? {
        changed(EngineState.Starting)
        val binary = binary(context)
        if (!binary.exists()) {
            note(context, "no engine at ${binary.absolutePath}, so this build shipped without one")
            changed(EngineState.Failed)
            return null
        }
        try {
            val root = Root.enabled(context)
            val chosen = freePort()
            records?.close()
            records = if (root) null else openRecords(context)
            // The folder the engine writes into and the app writes apps.json
            // into exist before a root engine can create them as root.
            Apps.folder(context).mkdirs()
            Apps.publish(context)
            Nameservers.follow(context)
            val env = engineEnvironment(
                EngineSetup(
                    packageName = context.packageName,
                    dataDir = dataDir(context),
                    port = chosen,
                    appKey = EngineKey.hex(context),
                    libDir = File(context.applicationInfo.nativeLibraryDir),
                    apk = context.applicationInfo.sourceDir,
                    storage = Environment.getExternalStorageDirectory().absolutePath,
                    root = root,
                    records = records?.let { RecordServer.name(context) },
                    timeZone = TimeZone.getDefault().id,
                    home = home(context),
                    tmp = context.cacheDir,
                    dnsFile = Nameservers.file(context),
                    userCertificates = Certificates.userBundle(context),
                    certificateDirs = CERTIFICATE_DIRS.filter { File(it).isDirectory },
                ),
            )
            val log = log(context)
            if (log.length() > 0) log.renameTo(previousLog(context))
            log.writeText("")
            val builder = if (root) {
                ProcessBuilder(Root.command(context))
            } else {
                ProcessBuilder(binary.absolutePath).directory(dataDir(context)).also { it.environment().putAll(env) }
            }
            builder.redirectErrorStream(true).redirectOutput(ProcessBuilder.Redirect.appendTo(log))
            val started = builder.start()
            if (root) {
                started.outputStream.write(suScript(env, binary.absolutePath, dataDir(context).absolutePath).toByteArray())
                started.outputStream.flush()
            }
            process = started
            port = chosen
            onRoot = root
            watch(context, started)
            return started
        } catch (e: Exception) {
            note(context, "the engine would not start: ${e.javaClass.simpleName}: ${e.message}")
            changed(EngineState.Failed)
            return null
        }
    }

    /** An engine without its records still backs up everything else. */
    private fun openRecords(context: Context): RecordServer? = try {
        RecordServer.open(context.applicationContext)
    } catch (e: IOException) {
        note(context, "the socket for messages, calls, contacts and calendars is taken: ${e.message}")
        null
    }

    private fun watch(context: Context, started: Process) {
        Thread {
            val code = try {
                started.waitFor()
            } catch (_: InterruptedException) {
                return@Thread
            }
            val ours = asked.remove(started)
            if (!ours) note(context, "the engine exited with code $code")
            synchronized(this) {
                if (process !== started) return@Thread
                process = null
                port = 0
                records?.close()
                records = null
                changed(if (ours && gaveUp !== started) EngineState.Off else EngineState.Failed)
            }
        }.apply { isDaemon = true }.start()
    }

    private fun awaitHealth(context: Context, started: Process): Boolean {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(START_WAIT_S)
        while (System.nanoTime() < deadline) {
            if (process !== started || !started.isAlive) return false
            if (health(port) != null) {
                synchronized(this) { if (process === started) changed(EngineState.Running) }
                return process === started
            }
            Thread.sleep(300)
        }
        note(context, "the engine did not answer within $START_WAIT_S seconds")
        gaveUp = started
        stop()
        return false
    }

    /** The engine's health answer, or null while it does not give one. */
    private fun health(port: Int): JSONObject? = try {
        val connection = URL("http://127.0.0.1:$port/api/health").openConnection() as HttpURLConnection
        connection.connectTimeout = 1500
        connection.readTimeout = 1500
        try {
            if (connection.responseCode == 200) JSONObject(connection.inputStream.bufferedReader().readText()) else null
        } finally {
            connection.disconnect()
        }
    } catch (_: Exception) {
        null
    }

    /**
     * Whether a backup or restore is under way: the engine says so in its health
     * answer, and a restic or rclone of the app's own shows in /proc. A root
     * engine's children are hidden from the app, which leaves the answer alone.
     */
    fun busy(): Boolean {
        if (state != EngineState.Running) return false
        val reported = health(port)?.opt("running")
        if (reported == true || (reported is Number && reported.toInt() > 0)) return true
        return toolsRunning(File("/proc"))
    }

    /**
     * Ends the engine. Closing su's input is the polite way for a root engine,
     * and the process is killed if it holds on.
     */
    fun stop() {
        val ending = synchronized(this) {
            val p = process ?: return
            asked.add(p)
            p
        }
        if (onRoot) runCatching { ending.outputStream.close() } else ending.destroy()
        if (!ending.waitFor(10, TimeUnit.SECONDS)) {
            ending.destroyForcibly()
            ending.waitFor()
        }
    }

    private fun freePort(): Int = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1")).use { it.localPort }
}

/** Whether a process under [proc] runs restic or rclone from the app's library folder. */
internal fun toolsRunning(proc: File): Boolean {
    val entries = proc.listFiles { f -> f.name.all(Char::isDigit) } ?: return false
    return entries.any { dir ->
        val line = try {
            File(dir, "cmdline").readText()
        } catch (_: Exception) {
            ""
        }
        isTool(line)
    }
}

internal fun isTool(cmdline: String): Boolean {
    val program = cmdline.substringBefore('\u0000').substringAfterLast('/')
    return program == "librestic.so" || program == "librclone.so"
}
