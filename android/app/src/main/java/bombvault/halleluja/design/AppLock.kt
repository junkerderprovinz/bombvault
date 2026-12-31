package bombvault.halleluja.design

import android.app.KeyguardManager
import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit

internal val Context.lookPrefs: SharedPreferences get() = getSharedPreferences("look", Context.MODE_PRIVATE)

/** The lock in the app's settings, off until the person asks for it. */
internal var Context.lockOn: Boolean
    get() = lookPrefs.getBoolean("lock", false)
    set(on) = lookPrefs.edit { putBoolean("lock", on) }

/** Whether the phone has a screen lock to ask for. */
internal val Context.deviceSecure: Boolean get() = getSystemService(KeyguardManager::class.java)?.isDeviceSecure ?: false

/**
 * What the lock screen shows: whether the app is [locked], which of its [closings] this is, and how many [refusals] the phone gave since it was
 * last asked.
 */
data class LockState(val locked: Boolean = false, val closings: Int = 0, val refusals: Int = 0)

/**
 * AppLock decides when the app covers its content and asks for the phone's own
 * screen lock. A cold start locks, and so does a return after the time away the
 * person chose. A rotation or a theme switch in front does not, and
 * neither does a quick glance at another app.
 */
class AppLock {
    var state = LockState()
        private set

    /** Whether the content stays covered until the phone's lock has been given. */
    val locked get() = state.locked

    private var cold = true
    private var leftAt: Long? = null

    /** Called whenever the app comes to the front, with the clock and the time [allowed] away in milliseconds. Returns whether it is locked. */
    fun entered(enabled: Boolean, secure: Boolean, now: Long, allowed: Long = MINUTE_MS): Boolean {
        val away = leftAt
        val locks = enabled && secure && (locked || cold || (away != null && now - away > allowed))
        state = LockState(locks, if (locks && !locked) state.closings + 1 else state.closings)
        cold = false
        leftAt = null
        return locks
    }

    fun left(at: Long) {
        leftAt = at
    }

    /** Notes that the phone turned somebody away, such as for a finger it does not know. */
    fun refused() {
        if (locked) state = state.copy(refusals = state.refusals + 1)
    }

    fun unlocked() {
        state = LockState(closings = state.closings)
    }

    private companion object {
        const val MINUTE_MS = 60_000L
    }
}
