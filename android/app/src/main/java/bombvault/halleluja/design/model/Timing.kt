package bombvault.halleluja.design.model

import java.time.DayOfWeek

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
                Span.Hours -> "hours $count"
                Span.Days -> "everyN $count $clock"
                Span.Weeks -> "everyN ${count * 7} $clock"
            }
        }
    }

    /** The most days that lie between two runs. */
    val restDays: Int get() = when (rhythm) {
        Rhythm.Daily -> 1
        Rhythm.Weekdays -> days.sorted().let { d -> (d + d.first()).zipWithNext { a, b -> (b.value - a.value + 6) % 7 + 1 }.max() }
        Rhythm.Every -> when (span) {
            Span.Hours -> (count + 23) / 24
            Span.Days -> count
            Span.Weeks -> count * 7
        }
    }

    /** Takes [day] in or out and keeps at least one. */
    fun toggle(day: DayOfWeek): Timing = when {
        day !in days -> copy(days = days + day)
        days.size > 1 -> copy(days = days - day)
        else -> this
    }

    companion object {
        val WORKDAYS = DayOfWeek.entries.filter { it < DayOfWeek.SATURDAY }.toSet()
        private val SHORT = DayOfWeek.entries.associateWith { it.name.take(3).lowercase().replaceFirstChar(Char::uppercase) }

        /** Reads a cadence [Timing.cadence] writes or an hourly step of a cron line, and null for any other. */
        fun of(cadence: String): Timing? {
            val p = cadence.trim().split(Regex("\\s+"))
            val minutes = p.last().split(":").mapNotNull { it.toIntOrNull() }.takeIf { it.size == 2 }?.let { (h, m) -> h * 60 + m }
            return when {
                p.size == 5 && p[1].startsWith("*/") -> {
                    val hours = p[1].drop(2).toIntOrNull() ?: return null
                    Timing(Rhythm.Every, hours, Span.Hours, minutes = p[0].toIntOrNull() ?: return null)
                }
                p.size == 2 && p[0] == "hours" -> p[1].toIntOrNull()?.let { Timing(Rhythm.Every, it, Span.Hours) }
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
