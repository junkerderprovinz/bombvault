package bombvault.halleluja.design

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
