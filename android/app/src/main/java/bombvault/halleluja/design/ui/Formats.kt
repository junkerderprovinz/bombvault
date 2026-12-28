package bombvault.halleluja.design.ui

import android.icu.text.MeasureFormat
import android.icu.util.Measure
import android.icu.util.MeasureUnit
import android.text.format.DateUtils
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.BackupRun
import bombvault.halleluja.design.model.PhoneRecord
import bombvault.halleluja.design.model.RestoreUi
import bombvault.halleluja.design.model.Rhythm
import bombvault.halleluja.design.model.Span
import bombvault.halleluja.design.model.Timing
import bombvault.halleluja.design.model.sizeText
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.TextStyle
import java.util.Formatter
import java.util.Locale
import kotlinx.coroutines.delay

@Composable
fun appLocale(): Locale = LocalConfiguration.current.locales[0]

@Composable
fun sizeOf(bytes: Long): String = sizeText(bytes, appLocale())

/** How long ago [seconds] was, which moves on with the clock while it is on screen. */
@Composable
fun timeAgo(seconds: Long): String {
    val at = seconds * 1000
    var now by remember(seconds) { mutableLongStateOf(System.currentTimeMillis()) }
    LaunchedEffect(seconds) {
        while (true) {
            delay(nextAgeIn(now - at))
            now = System.currentTimeMillis()
        }
    }
    return DateUtils.getRelativeTimeSpanString(at, now, DateUtils.SECOND_IN_MILLIS).toString()
}

/** The milliseconds until an [age] in milliseconds reads differently, in seconds at first and then in minutes. */
internal fun nextAgeIn(age: Long): Long {
    val step = if (age < DateUtils.MINUTE_IN_MILLIS) DateUtils.SECOND_IN_MILLIS else DateUtils.MINUTE_IN_MILLIS
    return step - age.mod(step)
}

/** [timeAgo] inside a sentence. From a week on it is a date, which keeps its capital. */
@Composable
fun timeAgoInText(seconds: Long): String {
    val text = timeAgo(seconds)
    return if (System.currentTimeMillis() - seconds * 1000 < DateUtils.WEEK_IN_MILLIS) startSmall(text) else text
}

@Composable
private fun startSmall(text: String): String {
    val locale = appLocale()
    return text.replaceFirstChar { it.lowercase(locale) }
}

@Composable
fun clockOf(seconds: Long): String = DateUtils.formatDateTime(LocalContext.current, seconds * 1000, DateUtils.FORMAT_SHOW_TIME)

/** A time of day, in minutes since midnight, the way the phone writes the time. */
@Composable
fun clockOf(minutes: Int): String {
    val at = minutes * DateUtils.MINUTE_IN_MILLIS
    return DateUtils.formatDateRange(LocalContext.current, Formatter(), at, at, DateUtils.FORMAT_SHOW_TIME, "UTC").toString()
}

/** Today, yesterday, or the date with its weekday. */
@Composable
fun dayText(day: LocalDate): String = when (day) {
    LocalDate.now() -> stringResource(R.string.ui_today)
    LocalDate.now().minusDays(1) -> stringResource(R.string.ui_yesterday)
    else -> DateUtils.formatDateTime(
        LocalContext.current,
        day.atStartOfDay(ZoneId.systemDefault()).toEpochSecond() * 1000,
        DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_WEEKDAY or DateUtils.FORMAT_ABBREV_WEEKDAY,
    )
}

@Composable
fun whenText(seconds: Long): String =
    stringResource(R.string.ui_day_time, dayText(Instant.ofEpochSecond(seconds).atZone(ZoneId.systemDefault()).toLocalDate()), clockOf(seconds))

/** [whenText] inside a sentence, where today and yesterday start small. */
@Composable
fun whenInText(seconds: Long): String {
    val day = Instant.ofEpochSecond(seconds).atZone(ZoneId.systemDefault()).toLocalDate()
    val name = dayText(day).let { if (day.isBefore(LocalDate.now().minusDays(1))) it else it.lowercase(appLocale()) }
    return stringResource(R.string.ui_day_time, name, clockOf(seconds))
}

@Composable
fun appsText(count: Int): String = pluralStringResource(R.plurals.ui_apps, count, count)

@Composable
fun filesText(count: Long): String = pluralStringResource(R.plurals.ui_files, count.toInt(), count.toInt())

/** How long something took, to the minute once it took one. */
@Composable
fun durationText(seconds: Long): String {
    val minutes = (seconds + 30) / 60
    val parts = when {
        seconds < 60 -> listOf(Measure(seconds, MeasureUnit.SECOND))
        minutes < 60 -> listOf(Measure(minutes, MeasureUnit.MINUTE))
        else -> listOf(Measure(minutes / 60, MeasureUnit.HOUR), Measure(minutes % 60, MeasureUnit.MINUTE)).filter { it.number.toLong() > 0 }
    }
    return MeasureFormat.getInstance(appLocale(), MeasureFormat.FormatWidth.WIDE).formatMeasures(*parts.toTypedArray())
}

/** What a state of the phone holds, in apps or else folders, and how much room it takes. */
@Composable
fun contentsOf(run: BackupRun): String {
    val what = when {
        run.packages.isNotEmpty() -> appsText(run.packages.size)
        run.folders.isNotEmpty() -> pluralStringResource(R.plurals.ui_folders, run.folders.size, run.folders.size)
        else -> null
    }
    return listOfNotNull(what, sizeOf(run.bytes)).joinToString(" · ")
}

/** The name of what a run was about, where the engine calls a part of the phone by its key. */
@Composable
fun subjectText(subject: String): String =
    if (subject == RestoreUi.WIFI) stringResource(R.string.ui_wifi_name) else PhoneRecord.of(listOf(subject)).firstOrNull()?.let { stringResource(it.label) } ?: subject

/** What a backup put away itself, or the state it left when nothing was noted about it. */
@Composable
fun savedBy(run: BackupRun): String {
    val by = run.by?.takeIf { !it.running } ?: return contentsOf(run)
    val what = listOfNotNull(
        subjectText(by.subject).ifEmpty { if (by.apps > 0) appsText(by.apps) else null },
        if (by.folders > 0) pluralStringResource(R.plurals.ui_folders, by.folders, by.folders) else null,
        run.saved?.let { sizeOf(it) },
    )
    return what.joinToString(" · ")
}

/** How often a plan runs, such as every day at two. */
@Composable
fun timingText(t: Timing): String {
    val locale = appLocale()
    return when (t.rhythm) {
        Rhythm.Daily -> stringResource(R.string.ui_day_time, stringResource(R.string.ui_rep_daily), clockOf(t.minutes))
        Rhythm.Weekdays -> stringResource(R.string.ui_day_time, t.days.sorted().joinToString(", ") { it.getDisplayName(TextStyle.SHORT, locale).trimEnd('.') }, clockOf(t.minutes))
        Rhythm.Every -> pluralStringResource(
            when (t.span) {
                Span.Hours -> R.plurals.ui_every_hours
                Span.Days -> R.plurals.ui_every_days
                Span.Weeks -> R.plurals.ui_every_weeks
            },
            t.count,
            t.count,
        )
    }
}

/** The day and time of a run that comes [at] Unix seconds. */
@Composable
fun nextText(at: Long): String {
    val day = Instant.ofEpochSecond(at).atZone(ZoneId.systemDefault()).toLocalDate()
    val today = LocalDate.now()
    val name = when {
        day <= today -> stringResource(R.string.ui_today)
        day == today.plusDays(1) -> stringResource(R.string.ui_tomorrow)
        day < today.plusDays(7) -> day.dayOfWeek.getDisplayName(TextStyle.FULL, appLocale())
        else -> dayText(day)
    }
    return stringResource(R.string.ui_day_time, name, clockOf(at))
}

/** [nextText] inside a sentence, where today and tomorrow start small. */
@Composable
fun nextInText(at: Long): String {
    val day = Instant.ofEpochSecond(at).atZone(ZoneId.systemDefault()).toLocalDate()
    return if (day <= LocalDate.now().plusDays(1)) startSmall(nextText(at)) else nextText(at)
}

/** [timingText] inside a sentence, where the days of the week keep their capital. */
@Composable
fun timingInText(t: Timing): String = if (t.rhythm == Rhythm.Weekdays) timingText(t) else startSmall(timingText(t))

@Composable
fun conditionsText(c: AppController): String {
    val battery = c.minBattery
    if (battery == 0) return linkText(c.onlyWifi, c.onlyCharging)
    val level = stringResource(R.string.ui_cond_battery, battery)
    return if (c.onlyWifi || c.onlyCharging) linkText(c.onlyWifi, c.onlyCharging) + ", " + level else level
}

@Composable
private fun linkText(wifi: Boolean, charging: Boolean): String = stringResource(
    when {
        wifi && charging -> R.string.ui_cond_wifi_charge
        wifi -> R.string.ui_cond_wifi
        charging -> R.string.ui_cond_charge
        else -> R.string.ui_cond_any
    },
)

@Composable
fun phraseError(e: PhraseError): String = when (e) {
    is PhraseError.WordCount -> stringResource(R.string.ui_pair_err_count, e.count)
    is PhraseError.UnknownWord -> stringResource(R.string.ui_pair_err_word, e.word, e.position)
    PhraseError.Checksum -> stringResource(R.string.ui_pair_err_sum)
}
