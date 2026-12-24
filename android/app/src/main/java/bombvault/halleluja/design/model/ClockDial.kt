package bombvault.halleluja.design.model

import kotlin.math.PI
import kotlin.math.atan2
import kotlin.math.hypot
import kotlin.math.roundToInt

/** The two halves of a time, each a face of the clock and a wheel. Points and radii are in parts of the face's radius. */
enum class ClockFace(val last: Int) {
    Hours(23), Minutes(59);

    /** The numbers written on the face: every hour, or every fifth minute. */
    val marks: IntProgression get() = if (this == Hours) 0..23 else 0..55 step 5

    /** This face's half of a time in minutes since midnight. */
    fun of(time: Int): Int = if (this == Hours) time / 60 else time % 60

    /** The [time] with this face's half set to [value]. */
    fun put(time: Int, value: Int): Int = if (this == Hours) value * 60 + time % 60 else time / 60 * 60 + value

    /** The value at a point measured from the centre, y running down. An hour comes from the ring the point is nearer. */
    fun valueAt(x: Float, y: Float): Int {
        val turn = (atan2(x, -y) * 180 / PI + 360) % 360
        if (this == Minutes) return (turn / 6).roundToInt() % 60
        val hour = (turn / 30).roundToInt() % 12
        return if (hypot(x, y) < (OUTER + INNER) / 2) (if (hour == 0) 0 else hour + 12) else (if (hour == 0) 12 else hour)
    }

    /** Where the hand points for a value, in degrees clockwise from the top. */
    fun angleOf(value: Int): Float = if (this == Minutes) value * 6f else value % 12 * 30f

    /** Whether a value stands on the inner ring, as 00 and 13 to 23 do. */
    fun isInner(value: Int): Boolean = this == Hours && (value == 0 || value > 12)

    companion object {
        const val OUTER = 0.8f
        const val INNER = 0.52f
    }
}

/** The turn closest to [from] that points where [to] does, so the hand never spins the long way round. */
fun nearestTurn(from: Float, to: Float): Float = to + 360 * ((from - to) / 360).roundToInt()

/** The row closest to [from] that shows [value], on a wheel that repeats [count] values from 0 on. */
fun nearestRow(from: Int, value: Int, count: Int): Int = from + (value - from + count / 2).mod(count) - count / 2
