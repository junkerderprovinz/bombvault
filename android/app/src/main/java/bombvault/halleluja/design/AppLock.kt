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
 * AppLock decides when the app covers its content and asks for the phone's own
 * screen lock. A cold start locks, and so does a return after the time away the
 * person chose. A rotation or a theme switch in front does not, and
 * neither does a quick glance at another app.
 */
class AppLock {
    /** Whether the content stays covered until the phone's lock has been given. */
    var locked = false
        private set

    private var cold = true
    private var leftAt: Long? = null

    /** Called whenever the app comes to the front, with the clock and the time [allowed] away in milliseconds. Returns whether it is locked. */
    fun entered(enabled: Boolean, secure: Boolean, now: Long, allowed: Long = MINUTE_MS): Boolean {
        val away = leftAt
        if (!enabled || !secure) {
            locked = false
        } else if (cold || (away != null && now - away > allowed)) {
            locked = true
        }
        cold = false
        leftAt = null
        return locked
    }

    fun left(at: Long) {
        leftAt = at
    }

    fun unlocked() {
        locked = false
    }

    private companion object {
        const val MINUTE_MS = 60_000L
    }
}
