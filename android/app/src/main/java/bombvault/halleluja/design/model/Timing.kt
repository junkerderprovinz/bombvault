package bombvault.halleluja.design.model

import java.time.DayOfWeek
import java.time.LocalDateTime

enum class Span { Hours, Days, Weeks }

enum class Rhythm { Every, Daily, Weekdays }

/** When a plan runs: every so many hours, days or weeks, at a time each day, or on some days of the week. */
data class Timing(
    val rhythm: Rhythm = Rhythm.Daily,
    val count: Int = 1,
    val span: Span = Span.Days,
    val days: Set<DayOfWeek> = WORKDAYS,
    val minutes: Int = 120,
) {
    /** The timing in the words the engine's cadences use. */
    val cadence: String get() {
        val clock = "%02d:%02d".format(minutes / 60, minutes % 60)
        return when (rhythm) {
            Rhythm.Daily -> "daily $clock"
            Rhythm.Weekdays -> "weekly ${days.sorted().joinToString(",") { SHORT.getValue(it) }} $clock"
            Rhythm.Every -> when (span) {
                // The engine counts days itself, while hours are steps of a cron line that starts over at midnight.
                Span.Hours -> if (count % HOURS == 0) "everyN ${count / HOURS} $clock" else "${minutes % 60} */${count.coerceIn(1, HOURS - 1)} * * *"
                Span.Days -> "everyN $count $clock"
                Span.Weeks -> "everyN ${count * 7} $clock"
            }
        }
    }

    /** The next time of a plan that names one, or null for a plan that counts from its last run. */
    fun next(now: LocalDateTime): LocalDateTime? {
        if (rhythm == Rhythm.Every) return null
        val today = now.toLocalDate().atStartOfDay().plusMinutes(minutes.toLong())
        return (0L..7L).map { today.plusDays(it) }.firstOrNull { it.isAfter(now) && (rhythm == Rhythm.Daily || it.dayOfWeek in days) }
    }

    /** Takes [day] in or out and keeps at least one. */
    fun toggle(day: DayOfWeek): Timing = when {
        day !in days -> copy(days = days + day)
        days.size > 1 -> copy(days = days - day)
        else -> this
    }

    companion object {
        private const val HOURS = 24
        val WORKDAYS = DayOfWeek.entries.filter { it < DayOfWeek.SATURDAY }.toSet()
        private val SHORT = DayOfWeek.entries.associateWith { it.name.take(3).lowercase().replaceFirstChar(Char::uppercase) }

        /** Reads back a cadence [Timing.cadence] wrote, or null for any other. */
        fun of(cadence: String): Timing? {
            val p = cadence.trim().split(Regex("\\s+"))
            val minutes = p.last().split(":").mapNotNull { it.toIntOrNull() }.takeIf { it.size == 2 }?.let { (h, m) -> h * 60 + m }
            return when {
                p.size == 5 && p[1].startsWith("*/") -> {
                    val hours = p[1].drop(2).toIntOrNull() ?: return null
                    Timing(Rhythm.Every, hours, Span.Hours, minutes = p[0].toIntOrNull() ?: return null)
                }
                minutes == null -> null
                p.size == 2 && p[0] == "daily" -> Timing(minutes = minutes)
                p.size == 3 && p[0] == "everyN" -> {
                    val n = p[1].toIntOrNull() ?: return null
                    if (n % 7 == 0) Timing(Rhythm.Every, n / 7, Span.Weeks, minutes = minutes) else Timing(Rhythm.Every, n, Span.Days, minutes = minutes)
                }
                p.size == 3 && p[0] == "weekly" -> {
                    val days = p[1].split(",").map { d -> SHORT.entries.firstOrNull { it.value == d }?.key ?: return null }
                    Timing(Rhythm.Weekdays, days = days.toSet(), minutes = minutes)
                }
                else -> null
            }
        }
    }
}
