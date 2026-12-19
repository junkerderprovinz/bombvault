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

/** What one try of a su binary came to. */
internal sealed interface SuAnswer {
    /** Nothing could be started under that name. */
    data object Missing : SuAnswer

    class Said(val finished: Boolean, val output: String) : SuAnswer
}

/** The outcome of looking for a su that gives root, with the command that did. */
internal class SuFound(val state: RootState, val command: String?)

/**
 * Where the root managers put their su. Some of them, such as KernelSU and
 * APatch, show it only to apps they allowed, so a plain su on the path
 * is tried first and the absolute ones after it.
 */
internal val SU_CANDIDATES = listOf(
    "su",
    "/system/bin/su",
    "/system/xbin/su",
    "/sbin/su",
    "/debug_ramdisk/su",
    "/data/adb/ksu/bin/su",
    "/data/adb/ap/bin/su",
    "/su/bin/su",
)

internal fun suOrder(remembered: String?): List<String> =
    listOfNotNull(remembered) + SU_CANDIDATES.filter { it != remembered }

/**
 * Asks each su in turn until one gives uid 0. A su that refuses outright does
 * not end the search, since another manager may answer on another path, but a
 * prompt nobody answered does, so the person is not made to wait once per path.
 */
internal fun findSu(remembered: String?, ask: (String) -> SuAnswer): SuFound {
    var refused = false
    for (command in suOrder(remembered)) {
        val answer = ask(command)
        if (answer !is SuAnswer.Said) continue
        when (parseRootProbe(answer.finished, answer.output)) {
            RootState.Granted -> return SuFound(RootState.Granted, command)
            else -> {
                refused = true
                if (!answer.finished) break
            }
        }
    }
    return SuFound(if (refused) RootState.Denied else RootState.Absent, null)
}

/**
 * Root for the engine, when the phone has it. The probe makes the root manager
 * ask the person, and some of them show a toast on every grant, so the answer
 * is kept until the person asks again.
 */
object Root {
    private const val PREFS = "engine"
    private const val STATE = "rootState"
    private const val USE = "useRoot"
    private const val SU = "suCommand"

    /** A root manager gives the person ten seconds to answer its first prompt. */
    private const val WAIT_S = 12L

    private fun prefs(context: Context) = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    /** The kept answer, or null while su was never asked. */
    fun known(context: Context): RootState? =
        prefs(context).getString(STATE, null)?.let { name -> RootState.entries.firstOrNull { it.name == name } }

    fun enabled(context: Context): Boolean = prefs(context).getBoolean(USE, false) && known(context) == RootState.Granted

    /** The su that gave root last time, for starting the engine through it. */
    fun command(context: Context): String = prefs(context).getString(SU, null) ?: "su"

    /** Runs su, which blocks while a root manager waits for the person, so never on the main thread. */
    fun probe(context: Context): RootState {
        val found = findSu(prefs(context).getString(SU, null), ::trySu)
        prefs(context).edit().putString(STATE, found.state.name).apply {
            if (found.command != null) putString(SU, found.command)
        }.apply()
        return found.state
    }

    /** Turns root on or off, and asks su first when it is turned on. Returns whether root is on now. */
    fun use(context: Context, on: Boolean): Boolean {
        val granted = on && probe(context) == RootState.Granted
        prefs(context).edit().putBoolean(USE, granted).apply()
        return granted
    }

    private fun trySu(command: String): SuAnswer = try {
        val process = ProcessBuilder(command, "-c", "id").redirectErrorStream(true).start()
        val finished = process.waitFor(WAIT_S, TimeUnit.SECONDS)
        if (!finished) process.destroy()
        SuAnswer.Said(finished, if (finished) process.inputStream.bufferedReader().readText() else "")
    } catch (_: IOException) {
        SuAnswer.Missing
    }
}
