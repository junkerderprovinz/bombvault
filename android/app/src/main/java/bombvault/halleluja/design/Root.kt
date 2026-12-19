package bombvault.halleluja.design

import android.content.Context
import java.io.IOException
import java.util.concurrent.TimeUnit

/** What su answered when last asked for root. */
enum class RootState { Granted, Denied, Absent }

/**
 * Reads the answer of `su -c id`. A root manager that nobody answered in time
 * counts as a refusal, and so does any answer without uid 0.
 */
internal fun parseRootProbe(finished: Boolean, output: String): RootState = when {
    !finished -> RootState.Denied
    output.contains("uid=0") -> RootState.Granted
    else -> RootState.Denied
}

/**
 * Root for the engine, when the phone has it. The probe makes the root manager
 * ask the person, and Magisk shows a toast on every grant, so the answer is
 * kept until the person asks again.
 */
object Root {
    private const val PREFS = "engine"
    private const val STATE = "rootState"
    private const val USE = "useRoot"

    /** Magisk gives the person ten seconds to answer its first prompt. */
    private const val WAIT_S = 12L

    /** Where root managers put su beside the folders of PATH. */
    private const val SU_DIRS = "/system/bin:/system/xbin:/sbin:/su/bin:/debug_ramdisk:/product/bin:/vendor/bin"

    private fun prefs(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    /** The kept answer, or null while su was never asked. */
    fun known(context: Context): RootState? =
        prefs(context).getString(STATE, null)?.let { name -> RootState.entries.firstOrNull { it.name == name } }

    /**
     * Whether the switch is worth showing. Looking for the file asks nobody,
     * so the root manager's prompt waits for the person to turn root on.
     */
    fun offered(context: Context): Boolean =
        known(context) != RootState.Absent && suOnPath((System.getenv("PATH") ?: "") + ":" + SU_DIRS)

    fun enabled(context: Context): Boolean = prefs(context).getBoolean(USE, false) && known(context) == RootState.Granted

    /** Runs su, which blocks while a root manager waits for the person, so never on the main thread. */
    fun probe(context: Context): RootState {
        val state = run()
        prefs(context).edit().putString(STATE, state.name).apply()
        return state
    }

    /** Turns root on or off, and asks su first when it is turned on. Returns whether root is on now. */
    fun use(context: Context, on: Boolean): Boolean {
        val granted = on && probe(context) == RootState.Granted
        prefs(context).edit().putBoolean(USE, granted).apply()
        return granted
    }

    private fun run(): RootState = try {
        val process = ProcessBuilder("su", "-c", "id").redirectErrorStream(true).start()
        val finished = process.waitFor(WAIT_S, TimeUnit.SECONDS)
        if (!finished) process.destroy()
        parseRootProbe(finished, if (finished) process.inputStream.bufferedReader().readText() else "")
    } catch (_: IOException) {
        RootState.Absent
    }
}

internal fun suOnPath(path: String): Boolean =
    path.split(':').filter { it.isNotEmpty() }.any { java.io.File(it, "su").canExecute() }
